package limite

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"
)

// Leer entiende el archivo de reglas. Un campo mal escrito es un error, no algo que se ignora en silencio.
func Leer(r io.Reader) ([]Regla, error) {
	var archivo struct {
		Reglas []struct {
			Nombre  string  `json:"nombre"`
			Limite  int64   `json:"limite"`
			Periodo string  `json:"periodo"`
			Rafaga  int64   `json:"rafaga"`
			SiFalla SiFalla `json:"si_falla"`
		} `json:"reglas"`
	}
	d := json.NewDecoder(r)
	d.DisallowUnknownFields()
	if err := d.Decode(&archivo); err != nil {
		return nil, fmt.Errorf("el archivo de reglas no se entiende: %w", err)
	}
	if len(archivo.Reglas) == 0 {
		return nil, errors.New("el archivo no tiene reglas")
	}
	var reglas []Regla
	for _, a := range archivo.Reglas {
		periodo, err := time.ParseDuration(a.Periodo)
		if err != nil {
			return nil, fmt.Errorf("regla %q: periodo %q; se escribe como 1s, 1m o 24h", a.Nombre, a.Periodo)
		}
		regla, err := Nueva(a.Nombre, a.Limite, periodo, a.Rafaga, a.SiFalla)
		if err != nil {
			return nil, err
		}
		reglas = append(reglas, regla)
	}
	return reglas, nil
}
