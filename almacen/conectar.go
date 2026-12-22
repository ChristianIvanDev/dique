package almacen

import (
	"crypto/tls"
	"time"

	"github.com/redis/go-redis/v9"
)

type Conexion struct {
	Direccion, Usuario, Clave string
	TLS                       bool
}

// Conectar ajusta dos cosas que por omisión harían daño aquí.
func Conectar(c Conexion) *redis.Client {
	op := &redis.Options{
		Addr: c.Direccion, Username: c.Usuario, Password: c.Clave,
		// Sin reintentos: si la respuesta se perdió pero la cuenta sí se hizo, reintentar la haría dos veces.
		MaxRetries: -1,
		// Que respete el tiempo de espera de cada petición y no solo el general.
		ContextTimeoutEnabled: true,
		DialTimeout:           time.Second,
	}
	if c.TLS {
		op.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	}
	return redis.NewClient(op)
}
