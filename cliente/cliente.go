// Package cliente protege una API de Go con Dique en unas líneas.
package cliente

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	diquev1 "github.com/ChristianIvanDev/dique/proto/dique/v1"
	"google.golang.org/grpc/credentials"
)

// Clave viaja en cada llamada. Sin TLS solo sirve en la misma máquina o en una red en la que se confía.
type Clave struct {
	Valor  string
	SinTLS bool
}

var _ credentials.PerRPCCredentials = Clave{}

func (c Clave) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	return map[string]string{"authorization": "Bearer " + c.Valor}, nil
}
func (c Clave) RequireTransportSecurity() bool { return !c.SinTLS }

// Proteger responde 429 cuando el cliente se pasó. Si Dique no contesta a tiempo la petición pasa:
// un límite de tráfico no debe tirar la API que cuida.
func Proteger(d diquev1.DiqueClient, regla string, quien func(*http.Request) string, sigue http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancelar := context.WithTimeout(r.Context(), 100*time.Millisecond)
		resp, err := d.Revisar(ctx, &diquev1.RevisarRequest{Regla: regla, Cliente: quien(r)})
		cancelar()
		if err == nil && !resp.GetPermitido() {
			// Se redondea hacia arriba: volver antes sería otro rechazo.
			segundos := math.Ceil(resp.GetReintentarEn().AsDuration().Seconds())
			w.Header().Set("Retry-After", strconv.Itoa(max(int(segundos), 1)))
			http.Error(w, "demasiadas peticiones", http.StatusTooManyRequests)
			return
		}
		sigue.ServeHTTP(w, r)
	})
}
