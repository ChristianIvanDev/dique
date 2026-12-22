package main

import "testing"

func TestNoSeAbreALaRedSinProteccion(t *testing.T) {
	for _, c := range []struct {
		direccion, clave string
		bien             bool
	}{
		{"127.0.0.1:7070", "", true}, {"[::1]:7070", "", true}, {"localhost:7070", "", true},
		{":7070", "", false}, {"0.0.0.0:7070", "", false},
		{"0.0.0.0:7070", "una-clave-larga-pero-sin-tls", false}, {"sin puerto", "", false},
	} {
		if _, err := opciones(c.direccion, c.clave, "", ""); (err == nil) != c.bien {
			t.Errorf("%q con clave %q: %v", c.direccion, c.clave, err)
		}
	}
}
