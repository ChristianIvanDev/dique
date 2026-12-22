package presa

import (
	"hash/maphash"
	"sync"
)

const partes = 64

// tabla es un mapa con tope de tamaño, partido en trozos para que los hilos casi nunca se esperen.
// El tope importa: sin él, bastaría inventar clientes para acabarse la memoria.
type tabla[V any] struct {
	semilla maphash.Seed
	tope    int
	trozos  [partes]trozo[V]
}

type trozo[V any] struct {
	mu sync.Mutex
	m  map[string]V
}

func nuevaTabla[V any](tope int) *tabla[V] {
	t := &tabla[V]{semilla: maphash.MakeSeed(), tope: max(tope/partes, 1)}
	for i := range t.trozos {
		t.trozos[i].m = make(map[string]V)
	}
	return t
}

func (t *tabla[V]) leer(llave string) (V, bool) {
	z := &t.trozos[maphash.String(t.semilla, llave)%partes]
	z.mu.Lock()
	defer z.mu.Unlock()
	v, ok := z.m[llave]
	return v, ok
}

func (t *tabla[V]) guardar(llave string, v V, ahora int64, vence func(V) int64) {
	t.cambiar(llave, ahora, func(V) V { return v }, vence)
}

// cambiar aplica f al valor guardado, o al valor cero si no hay, sin que nadie más lo toque mientras tanto.
func (t *tabla[V]) cambiar(llave string, ahora int64, f func(V) V, vence func(V) int64) {
	z := &t.trozos[maphash.String(t.semilla, llave)%partes]
	z.mu.Lock()
	defer z.mu.Unlock()
	v, ya := z.m[llave]
	if !ya && len(z.m) >= t.tope {
		z.hacerLugar(ahora, vence)
	}
	z.m[llave] = f(v)
}

// hacerLugar borra lo vencido y, si no basta, un valor cualquiera. Mira pocos: el costo por petición es fijo.
func (z *trozo[V]) hacerLugar(ahora int64, vence func(V) int64) {
	vistos, borrado := 0, false
	var ultimo string
	for k, v := range z.m {
		ultimo = k
		if vence(v) <= ahora {
			delete(z.m, k)
			borrado = true
		}
		if vistos++; vistos == 16 {
			break
		}
	}
	if !borrado {
		delete(z.m, ultimo)
	}
}
