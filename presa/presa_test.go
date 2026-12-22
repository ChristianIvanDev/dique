package presa

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ChristianIvanDev/dique/limite"
)

// memoria hace de Redis: una sola cuenta, que se puede tirar o congelar.
type memoria struct {
	mu        sync.Mutex
	inicio    time.Time
	vacia     map[string]int64
	preguntas atomic.Int64
	caida     atomic.Bool
	congelada atomic.Bool
}

func nuevaMemoria() *memoria { return &memoria{inicio: time.Now(), vacia: map[string]int64{}} }

func (m *memoria) Decidir(ctx context.Context, r limite.Regla, cliente string, costo int64) (limite.Respuesta, error) {
	m.preguntas.Add(1)
	if m.congelada.Load() {
		<-ctx.Done()
		return limite.Respuesta{}, ctx.Err()
	}
	if ctx.Err() != nil {
		return limite.Respuesta{}, ctx.Err()
	}
	if m.caida.Load() {
		return limite.Respuesta{}, errors.New("conexión rechazada")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	nueva, resp := r.Decidir(m.vacia[cliente], time.Since(m.inicio).Microseconds(), costo)
	m.vacia[cliente] = nueva
	return resp, nil
}

func nueva(t testing.TB, m Almacen, falla limite.SiFalla, op Opciones) *Presa {
	t.Helper()
	r, err := limite.Nueva("api", 10, time.Second, 5, falla)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Nueva([]limite.Regla{r}, m, op)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func pedir(t *testing.T, p *Presa, costo int64) (limite.Respuesta, Origen) {
	t.Helper()
	resp, origen, err := p.Revisar(t.Context(), "api", "ana", costo)
	if err != nil {
		t.Fatal(err)
	}
	return resp, origen
}

func TestElRechazadoNoVuelveAPreguntarARedis(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := nuevaMemoria()
		p := nueva(t, m, "", Opciones{})
		pedir(t, p, 5)
		pedir(t, p, 1)
		antes := m.preguntas.Load()
		for range 1000 {
			resp, origen := pedir(t, p, 1)
			if resp.Permitido || origen != Recordado || resp.Reintentar != 100*time.Millisecond {
				t.Fatalf("%+v %v", resp, origen)
			}
		}
		if m.preguntas.Load() != antes {
			t.Fatal("siguió preguntando a Redis")
		}
		time.Sleep(100 * time.Millisecond)
		if resp, origen := pedir(t, p, 1); !resp.Permitido || origen != Compartido {
			t.Fatalf("a la hora prometida debía pasar: %+v %v", resp, origen)
		}
	})
}

// Lo recordado tiene que ser idéntico a lo que habría dicho Redis, también para otros costos y otros momentos.
func TestLoRecordadoCoincideConRedis(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := nuevaMemoria()
		p := nueva(t, m, "", Opciones{})
		pedir(t, p, 5)
		pedir(t, p, 3) // rechazada: falta que salgan tres
		for ms := range 40 {
			for costo := int64(1); costo <= 5; costo++ {
				resp, origen, _ := p.Revisar(t.Context(), "api", "ana", costo)
				if resp.Permitido {
					return
				}
				real, _ := m.Decidir(t.Context(), p.reglas["api"], "ana", costo)
				if resp != real {
					t.Fatalf("a los %d ms, costo %d, origen %v: %+v y Redis dice %+v", ms*7, costo, origen, resp, real)
				}
			}
			time.Sleep(7 * time.Millisecond)
		}
	})
}

func TestRedisCaidoSegunLaRegla(t *testing.T) {
	for falla, pasan := range map[limite.SiFalla]int{limite.Local: 5, limite.Permitir: 20, limite.Negar: 0} {
		t.Run(string(falla), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				m := nuevaMemoria()
				m.caida.Store(true)
				p := nueva(t, m, falla, Opciones{})
				n := 0
				for range 20 {
					resp, origen := pedir(t, p, 1)
					if origen != SinRedis {
						t.Fatalf("origen %v", origen)
					}
					if resp.Permitido {
						n++
					}
				}
				if n != pasan {
					t.Fatalf("pasaron %d, no %d", n, pasan)
				}
				if m.preguntas.Load() != fallasSeguidas {
					t.Fatalf("preguntó %d veces a un Redis caído", m.preguntas.Load())
				}
			})
		})
	}
}

func TestRedisCongeladoNoFrenaATodosYLuegoVuelve(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := nuevaMemoria()
		m.congelada.Store(true)
		p := nueva(t, m, limite.Permitir, Opciones{Espera: 50 * time.Millisecond, Pausa: time.Second})
		inicio := time.Now()
		for range 500 {
			pedir(t, p, 1)
		}
		if tardo := time.Since(inicio); tardo != 150*time.Millisecond {
			t.Fatalf("500 peticiones tardaron %v; solo las tres primeras debían esperar", tardo)
		}
		if !p.SinRedis() {
			t.Fatal("no se dio cuenta de la caída")
		}
		m.congelada.Store(false)
		time.Sleep(time.Second)
		if _, origen := pedir(t, p, 1); origen != Compartido || p.SinRedis() {
			t.Fatalf("no volvió a la cuenta compartida: %v", origen)
		}
	})
}

func TestSoloUnaPeticionVaAVerSiVolvio(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := nuevaMemoria()
		m.congelada.Store(true)
		p := nueva(t, m, limite.Permitir, Opciones{})
		for range fallasSeguidas {
			pedir(t, p, 1)
		}
		time.Sleep(time.Second)
		antes := m.preguntas.Load()
		var wg sync.WaitGroup
		for range 200 {
			wg.Go(func() { p.Revisar(t.Context(), "api", "ana", 1) })
		}
		wg.Wait()
		if n := m.preguntas.Load() - antes; n != 1 {
			t.Fatalf("fueron %d a preguntar", n)
		}
	})
}

// Un cliente que cuelga antes de tiempo no puede hacer pasar a Redis por caído.
func TestClientesConPrisaNoTiranLaCuentaCompartida(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		m := nuevaMemoria()
		p := nueva(t, m, "", Opciones{})
		ido, colgar := context.WithCancel(t.Context())
		colgar()
		for range 10 {
			p.Revisar(ido, "api", "otro", 1)
		}
		if p.SinRedis() {
			t.Fatal("lo dio por caído")
		}
	})
}

func TestPeticionesMalHechas(t *testing.T) {
	m := nuevaMemoria()
	p := nueva(t, m, "", Opciones{})
	largo := string(make([]byte, 257))
	for _, c := range []struct {
		regla, cliente string
		costo          int64
		err            error
	}{{"otra", "ana", 1, ErrRegla}, {"api", "", 1, ErrCliente}, {"api", largo, 1, ErrCliente}, {"api", "ana", 6, ErrCosto}} {
		if _, _, err := p.Revisar(t.Context(), c.regla, c.cliente, c.costo); !errors.Is(err, c.err) {
			t.Errorf("%+v: %v", c, err)
		}
	}
	if m.preguntas.Load() != 0 {
		t.Error("llegaron a Redis")
	}
}

// Inventar clientes no puede acabarse la memoria, ni con Redis arriba ni caído.
func TestLaMemoriaTieneTope(t *testing.T) {
	m := nuevaMemoria()
	m.caida.Store(true)
	p := nueva(t, m, limite.Local, Opciones{Recuerdos: 640})
	for i := range 20_000 {
		p.Revisar(t.Context(), "api", fmt.Sprint("inventado", i), 1)
	}
	total := 0
	for i := range p.locales.trozos {
		total += len(p.locales.trozos[i].m)
	}
	if total > 640 {
		t.Fatalf("recuerda %d clientes y el tope era 640", total)
	}
}

func BenchmarkRechazadoRecordado(b *testing.B) {
	m := nuevaMemoria()
	r, _ := limite.Nueva("api", 1, time.Hour, 1, "")
	p, _ := Nueva([]limite.Regla{r}, m, Opciones{})
	for range 2 {
		p.Revisar(b.Context(), "api", "ana", 1)
	}
	b.ReportAllocs()
	b.SetParallelism(4 * runtime.GOMAXPROCS(0))
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			p.Revisar(context.Background(), "api", "ana", 1)
		}
	})
}
