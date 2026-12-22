// Package limite decide si una petición cabe. Es aritmética pura: no conoce la red, ni Redis, ni el reloj.
//
// El algoritmo es GCRA. Piensa en una presa: cada petición sube el nivel una cantidad fija, el agua sale a ritmo
// constante y lo que rebasaría el borde se rechaza. Todo el estado es un número: el momento en que la presa quedaría vacía.
package limite

import (
	"errors"
	"fmt"
	"time"
)

// SiFalla dice qué hacer cuando Redis no contesta.
type SiFalla string

const (
	Local    SiFalla = "local"    // cada servidor aplica el límite por su cuenta
	Permitir SiFalla = "permitir" // todo pasa
	Negar    SiFalla = "negar"    // nada pasa
)

// Regla es un límite: tantas peticiones por periodo, con una ráfaga máxima.
type Regla struct {
	Nombre  string
	SiFalla SiFalla

	intervalo int64 // microsegundos que tarda en salir una petición
	rafaga    int64
}

const (
	maximoPeriodo = 31 * 24 * time.Hour
	maximaRafaga  = 1_000_000
	// Redis hace la cuenta con números de coma flotante, exactos solo hasta 2^53. Con este tope nunca se acercan.
	maximoVaciado = 366 * 24 * time.Hour
)

// Nueva revisa los números de una regla. Una ráfaga de cero significa la misma cantidad que el límite.
func Nueva(nombre string, cantidad int64, periodo time.Duration, rafaga int64, siFalla SiFalla) (Regla, error) {
	if rafaga == 0 {
		rafaga = cantidad
	}
	if siFalla == "" {
		siFalla = Local
	}
	switch {
	case nombre == "":
		return Regla{}, errors.New("la regla no tiene nombre")
	case cantidad < 1 || rafaga < 1 || rafaga > maximaRafaga:
		return Regla{}, fmt.Errorf("regla %q: el límite y la ráfaga van de 1 a %d", nombre, maximaRafaga)
	case periodo < time.Millisecond || periodo > maximoPeriodo:
		return Regla{}, fmt.Errorf("regla %q: el periodo va de 1 ms a 31 días", nombre)
	case cantidad > periodo.Microseconds():
		return Regla{}, fmt.Errorf("regla %q: más de una petición por microsegundo", nombre)
	case siFalla != Local && siFalla != Permitir && siFalla != Negar:
		return Regla{}, fmt.Errorf("regla %q: si_falla debe ser local, permitir o negar", nombre)
	}
	// Se redondea hacia arriba: el error de redondeo nunca deja pasar de más.
	intervalo := (periodo.Microseconds() + cantidad - 1) / cantidad
	if intervalo > maximoVaciado.Microseconds()/rafaga {
		return Regla{}, fmt.Errorf("regla %q: la ráfaga tardaría más de un año en recuperarse", nombre)
	}
	return Regla{Nombre: nombre, SiFalla: siFalla, intervalo: intervalo, rafaga: rafaga}, nil
}

// Intervalo son los microsegundos que tarda en salir una petición.
func (r Regla) Intervalo() int64 { return r.intervalo }

// Rafaga es lo más que puede pasar de golpe.
func (r Regla) Rafaga() int64 { return r.rafaga }

// Respuesta de una decisión.
type Respuesta struct {
	Permitido  bool
	Restantes  int64
	Reintentar time.Duration // solo si se rechazó
}

// Decidir recibe el momento en que la presa quedaría vacía y devuelve el nuevo. Los tiempos son microsegundos.
// Si rechaza, el estado no cambia: insistir no alarga el castigo.
func (r Regla) Decidir(vacia, ahora, costo int64) (int64, Respuesta) {
	base := max(vacia, ahora)
	nueva := base + costo*r.intervalo
	borde := ahora + r.rafaga*r.intervalo
	if nueva > borde {
		return vacia, Respuesta{Restantes: (borde - base) / r.intervalo, Reintentar: time.Duration(nueva-borde) * time.Microsecond}
	}
	return nueva, Respuesta{Permitido: true, Restantes: (borde - nueva) / r.intervalo}
}
