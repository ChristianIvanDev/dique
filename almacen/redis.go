// Package almacen guarda la cuenta de cada cliente donde todos los servidores la ven.
package almacen

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"time"

	"github.com/ChristianIvanDev/dique/limite"
	"github.com/redis/go-redis/v9"
)

//go:embed decidir.lua
var codigo string

var decidir = redis.NewScript(codigo)

// Redis decide con un script, que Redis corre completo antes de atender a nadie más.
type Redis struct{ cliente redis.UniversalClient }

func NuevoRedis(cliente redis.UniversalClient) *Redis { return &Redis{cliente} }

func (r *Redis) Decidir(ctx context.Context, regla limite.Regla, cliente string, costo int64) (limite.Respuesta, error) {
	return r.decidir(ctx, regla, cliente, regla.Intervalo(), regla.Rafaga(), costo)
}

func (r *Redis) decidir(ctx context.Context, regla limite.Regla, cliente string, args ...any) (limite.Respuesta, error) {
	v, err := decidir.Run(ctx, r.cliente, []string{llave(regla.Nombre, cliente)}, args...).Int64Slice()
	if err != nil {
		return limite.Respuesta{}, err
	}
	if len(v) != 3 {
		return limite.Respuesta{}, errors.New("respuesta inesperada de Redis")
	}
	return limite.Respuesta{Permitido: v[0] == 1, Restantes: v[1], Reintentar: time.Duration(v[2]) * time.Microsecond}, nil
}

// llave no guarda al cliente tal cual, porque puede ser una clave de API, un correo o una IP. Además mide siempre lo mismo.
func llave(regla, cliente string) string {
	h := sha256.Sum256([]byte(cliente))
	return "dique:" + regla + ":" + base64.RawURLEncoding.EncodeToString(h[:16])
}
