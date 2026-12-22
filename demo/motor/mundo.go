// Package main es la demostración: varios servidores con el código real de Dique y un reloj que avanza a mano.
// Lo único simulado es el almacén, que hace de Redis dentro de la página.
package main

import (
	"context"
	"errors"
	"time"

	"github.com/ChristianIvanDev/dique/limite"
	"github.com/ChristianIvanDev/dique/presa"
)

type memoria struct {
	m       *mundo
	vacia   int64
	apagada bool
}

func (a *memoria) Decidir(_ context.Context, r limite.Regla, _ string, costo int64) (limite.Respuesta, error) {
	if a.apagada {
		return limite.Respuesta{}, errors.New("apagado")
	}
	nueva, resp := r.Decidir(a.vacia, a.m.us, costo)
	a.vacia = nueva
	return resp, nil
}

type mundo struct {
	us         int64
	regla      limite.Regla
	redis      *memoria
	servidores []*presa.Presa
	aparte     []int64 // la misma cuenta, si cada servidor la llevara por su lado
	niveles    []int64 // cuándo quedaría vacía la presa local de cada servidor
	turno      int
	pendiente  float64
}

type nodo struct {
	Pasaron    int     `json:"pasaron"`
	Rechazadas int     `json:"rechazadas"`
	Nivel      float64 `json:"nivel"`
}

type tramo struct {
	Pasaron    int     `json:"pasaron"`
	Rechazadas int     `json:"rechazadas"`
	Aparte     int     `json:"aparte"`
	Redis      int     `json:"redis"`
	Memoria    int     `json:"memoria"`
	SinRedis   int     `json:"sinRedis"`
	Nivel      float64 `json:"nivel"`
	EsperaMs   int64   `json:"esperaMs"`
	Nodos      []nodo  `json:"nodos"`
}

func nuevoMundo(servidores int, falla string) (*mundo, error) {
	if servidores < 1 || servidores > 5 {
		return nil, errors.New("de uno a cinco servidores")
	}
	r, err := limite.Nueva("api", 10, time.Second, 20, limite.SiFalla(falla))
	if err != nil {
		return nil, err
	}
	m := &mundo{regla: r, aparte: make([]int64, servidores), niveles: make([]int64, servidores)}
	m.redis = &memoria{m: m}
	for range servidores {
		p, err := presa.Nueva([]limite.Regla{r}, m.redis, presa.Opciones{
			Ahora: func() time.Time { return time.UnixMicro(m.us) },
		})
		if err != nil {
			return nil, err
		}
		m.servidores = append(m.servidores, p)
	}
	return m, nil
}

func (m *mundo) lleno(vacia int64) float64 {
	return float64(max(vacia-m.us, 0)) / float64(m.regla.Rafaga()*m.regla.Intervalo())
}

// avanzar mueve el reloj y reparte las peticiones, por turnos, entre los servidores.
func (m *mundo) avanzar(ms int64, porSegundo float64, deGolpe int) tramo {
	t := tramo{Nodos: make([]nodo, len(m.servidores))}
	pedir := func() {
		i := m.turno % len(m.servidores)
		m.turno++
		resp, origen, _ := m.servidores[i].Revisar(context.Background(), "api", "cliente", 1)
		switch origen {
		case presa.Compartido:
			t.Redis++
		case presa.Recordado:
			t.Memoria++
		case presa.SinRedis:
			t.SinRedis++
			m.niveles[i] = m.us + (m.regla.Rafaga()-resp.Restantes)*m.regla.Intervalo()
		}
		if resp.Permitido {
			t.Pasaron++
			t.Nodos[i].Pasaron++
		} else {
			t.Rechazadas++
			t.Nodos[i].Rechazadas++
			t.EsperaMs = resp.Reintentar.Milliseconds()
		}
		nueva, solo := m.regla.Decidir(m.aparte[i], m.us, 1)
		m.aparte[i] = nueva
		if solo.Permitido {
			t.Aparte++
		}
	}
	for range deGolpe {
		pedir()
	}
	for range ms {
		m.us += 1000
		m.pendiente += porSegundo / 1000
		for ; m.pendiente >= 1; m.pendiente-- {
			pedir()
		}
	}
	t.Nivel = m.lleno(m.redis.vacia)
	for i := range t.Nodos {
		t.Nodos[i].Nivel = m.lleno(m.niveles[i])
	}
	return t
}

type peticion struct {
	Ms      int64 `json:"ms"`
	Ventana bool  `json:"ventana"`
	Dique   bool  `json:"dique"`
}

// orilla manda diez peticiones justo antes y diez justo después de que cambia el segundo.
// La ventana fija empieza de cero en cada segundo; Dique no tiene orillas.
func orilla() []peticion {
	r, _ := limite.Nueva("orilla", 10, time.Second, 10, "")
	var lista []peticion
	var vacia int64
	cuenta := map[int64]int{}
	for i := range int64(20) {
		ms := 900 + i*10
		cuenta[ms/1000]++
		nueva, resp := r.Decidir(vacia, ms*1000, 1)
		vacia = nueva
		lista = append(lista, peticion{Ms: ms, Ventana: cuenta[ms/1000] <= 10, Dique: resp.Permitido})
	}
	return lista
}
