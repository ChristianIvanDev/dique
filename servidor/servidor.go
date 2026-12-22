// Package servidor ofrece la presa por gRPC.
package servidor

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"strings"
	"time"

	"github.com/ChristianIvanDev/dique/presa"
	diquev1 "github.com/ChristianIvanDev/dique/proto/dique/v1"
	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/durationpb"
)

type Servidor struct {
	diquev1.UnimplementedDiqueServer
	presa      *presa.Presa
	decisiones *prometheus.CounterVec
	tardanza   prometheus.Histogram
}

func Nuevo(p *presa.Presa, registro prometheus.Registerer) *Servidor {
	s := &Servidor{
		presa: p,
		// Se cuenta por regla y nunca por cliente: serían métricas sin fin y con datos de personas.
		decisiones: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "dique_decisiones_total", Help: "Peticiones revisadas.",
		}, []string{"regla", "resultado", "origen"}),
		tardanza: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name: "dique_decision_segundos", Help: "Cuánto tarda una decisión.",
			Buckets: []float64{.00001, .00005, .0001, .00025, .0005, .001, .0025, .005, .01, .025, .05, .1},
		}),
	}
	registro.MustRegister(s.decisiones, s.tardanza, prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Name: "dique_sin_redis", Help: "1 mientras se decide sin Redis.",
	}, func() float64 {
		if p.SinRedis() {
			return 1
		}
		return 0
	}))
	return s
}

var origenes = map[presa.Origen]struct {
	enRed  diquev1.Origen
	nombre string
}{
	presa.Compartido: {diquev1.Origen_ORIGEN_COMPARTIDO, "compartido"},
	presa.Recordado:  {diquev1.Origen_ORIGEN_RECORDADO, "recordado"},
	presa.SinRedis:   {diquev1.Origen_ORIGEN_SIN_REDIS, "sin_redis"},
}

func (s *Servidor) Revisar(ctx context.Context, p *diquev1.RevisarRequest) (*diquev1.RevisarResponse, error) {
	inicio := time.Now()
	resp, origen, err := s.presa.Revisar(ctx, p.GetRegla(), p.GetCliente(), int64(p.GetCosto()))
	switch {
	case errors.Is(err, presa.ErrRegla):
		return nil, status.Error(codes.NotFound, err.Error())
	case err != nil:
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	s.tardanza.Observe(time.Since(inicio).Seconds())
	resultado := "permitida"
	if !resp.Permitido {
		resultado = "rechazada"
	}
	o := origenes[origen]
	s.decisiones.WithLabelValues(p.GetRegla(), resultado, o.nombre).Inc()
	r := &diquev1.RevisarResponse{Permitido: resp.Permitido, Restantes: uint32(resp.Restantes), Origen: o.enRed}
	if !resp.Permitido {
		r.ReintentarEn = durationpb.New(resp.Reintentar)
	}
	return r, nil
}

// ConClave exige «authorization: Bearer …» en las llamadas de Dique. La revisión de salud queda abierta.
func ConClave(clave string) grpc.UnaryServerInterceptor {
	buena := sha256.Sum256([]byte("Bearer " + clave))
	return func(ctx context.Context, p any, info *grpc.UnaryServerInfo, sigue grpc.UnaryHandler) (any, error) {
		if strings.HasPrefix(info.FullMethod, "/dique.") {
			md, _ := metadata.FromIncomingContext(ctx)
			dada := sha256.Sum256([]byte(strings.Join(md.Get("authorization"), "")))
			// En tiempo constante: lo que tarda no dice cuántas letras se acertaron.
			if subtle.ConstantTimeCompare(buena[:], dada[:]) != 1 {
				return nil, status.Error(codes.Unauthenticated, "falta la clave o no es la correcta")
			}
		}
		return sigue(ctx, p)
	}
}
