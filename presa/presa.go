// Package presa junta las piezas: pregunta al almacén, recuerda a los rechazados y sabe qué hacer si el almacén no contesta.
package presa

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/ChristianIvanDev/dique/limite"
)

// Almacen lleva la cuenta compartida.
type Almacen interface {
	Decidir(ctx context.Context, regla limite.Regla, cliente string, costo int64) (limite.Respuesta, error)
}

// Origen dice quién decidió.
type Origen int

const (
	Compartido Origen = iota + 1
	Recordado
	SinRedis
)

var (
	ErrRegla   = errors.New("la regla no existe")
	ErrCliente = errors.New("el cliente debe medir de 1 a 256 bytes")
	ErrCosto   = errors.New("el costo es mayor que la ráfaga de la regla: nunca cabría")
)

// Opciones con valores razonables si se dejan en cero.
type Opciones struct {
	Espera    time.Duration    // cuánto se espera a Redis; 50 ms
	Pausa     time.Duration    // tras una falla, cuánto pasa antes de volver a preguntarle; 1 s
	Recuerdos int              // clientes que recuerda cada servidor, como máximo; 100 000
	Ahora     func() time.Time // el reloj; solo cambia en las pruebas y en la demostración
}

type Presa struct {
	reglas  map[string]limite.Regla
	almacen Almacen
	op      Opciones
	inicio  time.Time

	rechazados *tabla[rechazo]
	locales    *tabla[int64]
	corte      cortacorriente
}

// rechazo: el cliente no cabe con este costo, ni con uno mayor, hasta cierto momento.
type rechazo struct{ hasta, costo int64 }

func Nueva(reglas []limite.Regla, almacen Almacen, op Opciones) (*Presa, error) {
	if op.Espera == 0 {
		op.Espera = 50 * time.Millisecond
	}
	if op.Pausa == 0 {
		op.Pausa = time.Second
	}
	if op.Recuerdos == 0 {
		op.Recuerdos = 100_000
	}
	if op.Ahora == nil {
		op.Ahora = time.Now
	}
	p := &Presa{
		reglas: make(map[string]limite.Regla, len(reglas)), almacen: almacen, op: op, inicio: op.Ahora(),
		rechazados: nuevaTabla[rechazo](op.Recuerdos), locales: nuevaTabla[int64](op.Recuerdos),
	}
	for _, r := range reglas {
		if _, ya := p.reglas[r.Nombre]; ya {
			return nil, fmt.Errorf("la regla %q está repetida", r.Nombre)
		}
		p.reglas[r.Nombre] = r
	}
	if len(p.reglas) == 0 {
		return nil, errors.New("no hay reglas")
	}
	return p, nil
}

// micros es tiempo desde el arranque. Usa el reloj monótono: no salta si alguien cambia la hora del equipo.
func (p *Presa) micros() int64 { return p.op.Ahora().Sub(p.inicio).Microseconds() }

func (p *Presa) Revisar(ctx context.Context, nombre, cliente string, costo int64) (limite.Respuesta, Origen, error) {
	regla, ok := p.reglas[nombre]
	costo = max(costo, 1)
	switch {
	case !ok:
		return limite.Respuesta{}, 0, ErrRegla
	case cliente == "" || len(cliente) > 256:
		return limite.Respuesta{}, 0, ErrCliente
	case costo > regla.Rafaga():
		return limite.Respuesta{}, 0, ErrCosto
	}
	llave := nombre + "\x00" + cliente

	// Un rechazo es definitivo hasta su hora, porque la cuenta solo puede bajar con el tiempo.
	// Así, quien más insiste es quien menos trabajo le da a Redis.
	antes := p.micros()
	if r, ok := p.rechazados.leer(llave); ok && antes < r.hasta && costo >= r.costo {
		falta := r.hasta - antes
		return limite.Respuesta{
			Restantes:  (r.costo*regla.Intervalo() - falta) / regla.Intervalo(),
			Reintentar: time.Duration(falta+(costo-r.costo)*regla.Intervalo()) * time.Microsecond,
		}, Recordado, nil
	}

	if !p.corte.pasa(antes) {
		return p.sinRedis(regla, llave, antes, costo), SinRedis, nil
	}
	// La espera es la nuestra y no la de quien pregunta: si no, un cliente con prisa haría pasar a Redis por caído,
	// o al revés, taparía que lo está.
	limitado, cancelar := context.WithTimeout(context.WithoutCancel(ctx), p.op.Espera)
	defer cancelar()
	resp, err := p.almacen.Decidir(limitado, regla, cliente, costo)
	if err != nil {
		ahora := p.micros()
		p.corte.fallo(ahora + p.op.Pausa.Microseconds())
		return p.sinRedis(regla, llave, ahora, costo), SinRedis, nil
	}
	p.corte.bien()
	if !resp.Permitido {
		// Se cuenta desde antes de preguntar: ante la duda se vuelve a preguntar, nunca se rechaza de más.
		p.rechazados.guardar(llave, rechazo{hasta: antes + resp.Reintentar.Microseconds(), costo: costo}, antes,
			func(r rechazo) int64 { return r.hasta })
	}
	return resp, Compartido, nil
}

func (p *Presa) sinRedis(regla limite.Regla, llave string, ahora, costo int64) (resp limite.Respuesta) {
	switch regla.SiFalla {
	case limite.Permitir:
		return limite.Respuesta{Permitido: true}
	case limite.Negar:
		return limite.Respuesta{Reintentar: p.op.Pausa}
	}
	p.locales.cambiar(llave, ahora, func(vacia int64) int64 {
		vacia, resp = regla.Decidir(vacia, ahora, costo)
		return vacia
	}, func(vacia int64) int64 { return vacia })
	return resp
}

// SinRedis dice si en este momento se está trabajando sin Redis.
func (p *Presa) SinRedis() bool { return p.corte.abierto() }

// fallasSeguidas que hacen falta para dar a Redis por caído: una demora suelta no basta.
const fallasSeguidas = 3

// cortacorriente evita que, con Redis caído, cada petición pague la espera completa: tras varias fallas se deja de
// preguntar un rato y después una sola petición va a ver si ya volvió.
type cortacorriente struct {
	mu       sync.Mutex
	fallas   int
	hasta    int64
	probando bool
}

func (c *cortacorriente) pasa(ahora int64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.fallas < fallasSeguidas {
		return true
	}
	if ahora < c.hasta || c.probando {
		return false
	}
	c.probando = true
	return true
}

func (c *cortacorriente) fallo(hasta int64) {
	c.mu.Lock()
	c.fallas++
	c.hasta, c.probando = hasta, false
	c.mu.Unlock()
}

func (c *cortacorriente) bien() {
	c.mu.Lock()
	c.fallas, c.probando = 0, false
	c.mu.Unlock()
}

func (c *cortacorriente) abierto() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.fallas >= fallasSeguidas
}
