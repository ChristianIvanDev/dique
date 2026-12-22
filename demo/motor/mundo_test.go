package main

import "testing"

func correr(t *testing.T, m *mundo, segundos int, ritmo float64) (total tramo) {
	t.Helper()
	for range segundos * 10 {
		x := m.avanzar(100, ritmo, 0)
		total.Pasaron += x.Pasaron
		total.Rechazadas += x.Rechazadas
		total.Aparte += x.Aparte
		total.Redis += x.Redis
		total.Memoria += x.Memoria
		total.SinRedis += x.SinRedis
	}
	return total
}

// Lo que la página afirma: la cuenta compartida no depende de cuántos servidores haya y la separada sí.
func TestMasServidoresNoDanMasPermiso(t *testing.T) {
	for n := 1; n <= 5; n++ {
		m, err := nuevoMundo(n, "local")
		if err != nil {
			t.Fatal(err)
		}
		r := correr(t, m, 10, 200)
		if r.Pasaron < 119 || r.Pasaron > 120 {
			t.Errorf("%d servidores: pasaron %d y caben 120", n, r.Pasaron)
		}
		if r.Aparte < 119*n || r.Aparte > 120*n {
			t.Errorf("%d servidores contando aparte: %d", n, r.Aparte)
		}
		if r.Memoria == 0 {
			t.Error("ningún rechazo salió de la memoria")
		}
	}
}

func TestApagarRedis(t *testing.T) {
	m, _ := nuevoMundo(3, "local")
	correr(t, m, 1, 60)
	m.redis.apagada = true
	if r := correr(t, m, 5, 60); r.SinRedis == 0 || r.Pasaron <= 70 {
		t.Errorf("%+v", r)
	}
	m.redis.apagada = false
	correr(t, m, 2, 60)
	if r := correr(t, m, 2, 60); r.SinRedis != 0 || r.Pasaron > 21 {
		t.Errorf("no volvió a la cuenta compartida: %+v", r)
	}
}

func TestLaOrillaDeLaVentana(t *testing.T) {
	v, d := 0, 0
	for _, p := range orilla() {
		if p.Ventana {
			v++
		}
		if p.Dique {
			d++
		}
	}
	if v != 20 || d != 11 {
		t.Errorf("ventana %d, Dique %d", v, d)
	}
}
