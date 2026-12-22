package almacen

import (
	"context"
	"math/rand/v2"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChristianIvanDev/dique/limite"
	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

// conectar usa el Redis de DIQUE_REDIS si está definido (así corre en GitHub) y, si no, uno simulado en memoria.
func conectar(t *testing.T) *redis.Client {
	t.Helper()
	dir := os.Getenv("DIQUE_REDIS")
	if dir == "" {
		dir = miniredis.RunT(t).Addr()
	}
	c := Conectar(Conexion{Direccion: dir})
	t.Cleanup(func() { c.Close() })
	if err := c.Ping(t.Context()).Err(); err != nil {
		t.Fatal(err)
	}
	return c
}

func regla(t *testing.T, cantidad int64, periodo time.Duration, rafaga int64) limite.Regla {
	t.Helper()
	r, err := limite.Nueva("p"+t.Name(), cantidad, periodo, rafaga, "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// La cuenta está escrita dos veces, en Go y en Lua. Esta prueba no deja que se separen.
func TestLuaYGoDecidenIgual(t *testing.T) {
	r := NuevoRedis(conectar(t))
	azar := rand.New(rand.NewPCG(3, 4))
	inicio := time.Now().UnixMicro()
	for caso := range 60 {
		// Cada petición tarda un segundo o más en salir: Redis borra la llave con su reloj, no con el de la prueba.
		regla := regla(t, 1+azar.Int64N(100), time.Duration(100_000+azar.Int64N(5_000_000))*time.Millisecond, 1+azar.Int64N(50))
		cliente := t.Name() + time.Now().String()
		ahora, vacia := inicio, int64(0)
		for paso := range 60 {
			ahora += azar.Int64N(regla.Intervalo() * 2)
			costo := 1 + azar.Int64N(regla.Rafaga())
			lua, err := r.decidir(t.Context(), regla, cliente, regla.Intervalo(), regla.Rafaga(), costo, ahora)
			if err != nil {
				t.Fatal(err)
			}
			var enGo limite.Respuesta
			vacia, enGo = regla.Decidir(vacia, ahora, costo)
			if lua != enGo {
				t.Fatalf("caso %d paso %d: Lua %+v, Go %+v", caso, paso, lua, enGo)
			}
		}
	}
}

// Varios servidores a la vez, cada uno con su conexión, y pasan exactamente las que caben.
func TestVariosServidoresUnaSolaCuenta(t *testing.T) {
	uno := conectar(t)
	const servidores, hilos, porHilo, caben = 4, 16, 25, 100
	regla := regla(t, 1, time.Hour, caben)
	var pasaron atomic.Int64
	var wg sync.WaitGroup
	for range servidores {
		c := redis.NewClient(uno.Options())
		defer c.Close()
		r := NuevoRedis(c)
		for range hilos {
			wg.Go(func() {
				for range porHilo {
					resp, err := r.Decidir(context.Background(), regla, "el mismo", 1)
					if err != nil {
						t.Error(err)
						return
					}
					if resp.Permitido {
						pasaron.Add(1)
					}
				}
			})
		}
	}
	wg.Wait()
	if pasaron.Load() != caben {
		t.Fatalf("de %d pasaron %d y cabían %d", servidores*hilos*porHilo, pasaron.Load(), caben)
	}
}

func TestLaLlaveVenceYNoRevelaAlCliente(t *testing.T) {
	c := conectar(t)
	regla := regla(t, 10, time.Second, 10)
	if _, err := NuevoRedis(c).Decidir(t.Context(), regla, "ana@ejemplo.com", 5); err != nil {
		t.Fatal(err)
	}
	k := llave(regla.Nombre, "ana@ejemplo.com")
	if strings.Contains(k, "ana") {
		t.Fatal("la llave muestra al cliente")
	}
	if ttl := c.PTTL(t.Context(), k).Val(); ttl <= 0 || ttl > 500*time.Millisecond {
		t.Fatalf("la llave debía vencer en medio segundo o menos: %v", ttl)
	}
}
