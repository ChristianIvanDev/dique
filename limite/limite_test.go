package limite

import (
	"math/rand/v2"
	"testing"
	"time"
)

func regla(t testing.TB, cantidad int64, periodo time.Duration, rafaga int64) Regla {
	t.Helper()
	r, err := Nueva("prueba", cantidad, periodo, rafaga, "")
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestRafagaYLuegoGotaAGota(t *testing.T) {
	r := regla(t, 10, time.Second, 5)
	var vacia int64
	var resp Respuesta
	for i := range int64(5) {
		vacia, resp = r.Decidir(vacia, 0, 1)
		if !resp.Permitido || resp.Restantes != 4-i {
			t.Fatalf("petición %d: %+v", i+1, resp)
		}
	}
	igual, resp := r.Decidir(vacia, 0, 1)
	if resp.Permitido || resp.Reintentar != 100*time.Millisecond || igual != vacia {
		t.Fatalf("la sexta debía esperar 100 ms sin cambiar el estado: %+v", resp)
	}
	if _, resp = r.Decidir(vacia, 99_999, 1); resp.Permitido {
		t.Fatal("pasó un microsegundo antes de tiempo")
	}
	if _, resp = r.Decidir(vacia, 100_000, 1); !resp.Permitido {
		t.Fatal("no pasó justo a tiempo")
	}
}

// En cualquier tramo de tiempo pasa, como mucho, la ráfaga más lo que sale en ese tramo.
// Una ventana fija no lo cumple: deja pasar el doble en el cambio de ventana.
func TestNingunTramoRebasaElLimite(t *testing.T) {
	azar := rand.New(rand.NewPCG(1, 2))
	for caso := range 300 {
		r := regla(t, 1+azar.Int64N(50), time.Duration(1+azar.Int64N(2000))*time.Millisecond, 1+azar.Int64N(30))
		type paso struct{ cuando, costo int64 }
		var pasaron []paso
		var vacia, ahora int64
		for range 400 {
			ahora += azar.Int64N(r.intervalo)
			costo := 1 + azar.Int64N(min(3, r.rafaga))
			var resp Respuesta
			nueva, resp := r.Decidir(vacia, ahora, costo)
			if resp.Permitido {
				pasaron = append(pasaron, paso{ahora, costo})
			} else {
				if _, otra := r.Decidir(vacia, ahora+resp.Reintentar.Microseconds(), costo); !otra.Permitido {
					t.Fatalf("caso %d: volvió cuando se le dijo y se rechazó", caso)
				}
				if _, otra := r.Decidir(vacia, ahora+resp.Reintentar.Microseconds()-1, costo); otra.Permitido {
					t.Fatalf("caso %d: se le hizo esperar de más", caso)
				}
			}
			vacia = nueva
		}
		for i := range pasaron {
			var suma int64
			for _, p := range pasaron[i:] {
				suma += p.costo
				if tope := r.rafaga + (p.cuando-pasaron[i].cuando)/r.intervalo; suma > tope {
					t.Fatalf("caso %d: pasaron %d y el tope era %d", caso, suma, tope)
				}
			}
		}
	}
}

// Tres por segundo no da un número entero de microsegundos: el sobrante no puede volverse una petición de más.
func TestElRedondeoNuncaRegala(t *testing.T) {
	for _, cantidad := range []int64{3, 7, 300_007} {
		if r := regla(t, cantidad, time.Second, 1); r.Intervalo()*cantidad < time.Second.Microseconds() {
			t.Errorf("%d por segundo: una cada %d µs deja pasar de más", cantidad, r.Intervalo())
		}
	}
}

func TestReglasImposibles(t *testing.T) {
	for nombre, c := range map[string]struct {
		cantidad int64
		periodo  time.Duration
		rafaga   int64
		falla    SiFalla
	}{
		"cero": {0, time.Second, 0, ""}, "ráfaga negativa": {1, time.Second, -1, ""},
		"sin periodo": {1, 0, 0, ""}, "periodo eterno": {1, 32 * 24 * time.Hour, 0, ""},
		"más de una por microsegundo": {2000, time.Millisecond, 1, ""},
		"tardaría años":               {1, 24 * time.Hour, 1000, ""},
		"modo desconocido":            {1, time.Second, 1, "quizá"},
	} {
		if _, err := Nueva("x", c.cantidad, c.periodo, c.rafaga, c.falla); err == nil {
			t.Errorf("%s: debía rechazarse", nombre)
		}
	}
}

func FuzzDecidir(f *testing.F) {
	f.Add(int64(100), int64(1000), int64(20), int64(5_000_000), int64(5_100_000), int64(3))
	f.Fuzz(func(t *testing.T, cantidad, ms, rafaga, vacia, ahora, costo int64) {
		r, err := Nueva("x", cantidad, time.Duration(ms%4_000_000_000)*time.Millisecond, rafaga, "")
		if err != nil || ahora < 0 || ahora > 1<<52 || vacia < 0 || costo < 1 || costo > r.rafaga {
			return
		}
		vacia = min(vacia, ahora+r.rafaga*r.intervalo) // el estado nunca pasa del borde
		nueva, resp := r.Decidir(vacia, ahora, costo)
		if resp.Restantes < 0 || resp.Restantes > r.rafaga || nueva > ahora+r.rafaga*r.intervalo {
			t.Fatalf("fuera de rango: %+v", resp)
		}
		if resp.Permitido == (resp.Reintentar > 0) {
			t.Fatalf("contradicción: %+v", resp)
		}
	})
}

func BenchmarkDecidir(b *testing.B) {
	r := regla(b, 1000, time.Second, 100)
	var vacia, ahora int64
	for b.Loop() {
		ahora += 500
		vacia, _ = r.Decidir(vacia, ahora, 1)
	}
}
