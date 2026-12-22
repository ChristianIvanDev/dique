// Dique: cuántas peticiones puede hacer cada cliente, aunque haya varios servidores.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ChristianIvanDev/dique/almacen"
	"github.com/ChristianIvanDev/dique/limite"
	"github.com/ChristianIvanDev/dique/presa"
	diquev1 "github.com/ChristianIvanDev/dique/proto/dique/v1"
	"github.com/ChristianIvanDev/dique/servidor"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
	"google.golang.org/grpc/keepalive"
)

func main() {
	if err := correr(); err != nil {
		slog.Error("no se pudo", "error", err)
		os.Exit(1)
	}
}

func valor(nombre, siNo string) string {
	if v := os.Getenv(nombre); v != "" {
		return v
	}
	return siNo
}

// opciones revisa que no quede abierto a la red sin clave y sin cifrar.
func opciones(direccion, clave, cert, llave string) ([]grpc.ServerOption, error) {
	op := []grpc.ServerOption{
		grpc.MaxRecvMsgSize(4 << 10), // una pregunta nunca mide más
		grpc.MaxConcurrentStreams(1000),
		grpc.ConnectionTimeout(5 * time.Second),
		grpc.KeepaliveParams(keepalive.ServerParameters{MaxConnectionAge: 10 * time.Minute, MaxConnectionAgeGrace: 10 * time.Second}),
	}
	casa, _, err := net.SplitHostPort(direccion)
	if err != nil {
		return nil, fmt.Errorf("DIQUE_DIRECCION: %w", err)
	}
	ip := net.ParseIP(casa)
	local := casa == "localhost" || ip != nil && ip.IsLoopback()
	if !local && (len(clave) < 24 || cert == "") {
		return nil, errors.New("para atender fuera de esta máquina hacen falta DIQUE_CLAVE, de 24 letras o más, y DIQUE_TLS_CERT con DIQUE_TLS_LLAVE")
	}
	if cert != "" {
		c, err := credentials.NewServerTLSFromFile(cert, llave)
		if err != nil {
			return nil, err
		}
		op = append(op, grpc.Creds(c))
	}
	if clave != "" {
		op = append(op, grpc.UnaryInterceptor(servidor.ConClave(clave)))
	}
	return op, nil
}

func correr() error {
	ctx, parar := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer parar()

	archivo, err := os.Open(valor("DIQUE_REGLAS", "reglas.json"))
	if err != nil {
		return err
	}
	reglas, err := limite.Leer(archivo)
	archivo.Close()
	if err != nil {
		return err
	}
	redis := almacen.Conectar(almacen.Conexion{
		Direccion: valor("DIQUE_REDIS", "127.0.0.1:6379"), Usuario: os.Getenv("DIQUE_REDIS_USUARIO"),
		Clave: os.Getenv("DIQUE_REDIS_CLAVE"), TLS: os.Getenv("DIQUE_REDIS_TLS") == "si",
	})
	defer redis.Close()
	p, err := presa.Nueva(reglas, almacen.NuevoRedis(redis), presa.Opciones{})
	if err != nil {
		return err
	}

	direccion := valor("DIQUE_DIRECCION", "127.0.0.1:7070")
	op, err := opciones(direccion, os.Getenv("DIQUE_CLAVE"), os.Getenv("DIQUE_TLS_CERT"), os.Getenv("DIQUE_TLS_LLAVE"))
	if err != nil {
		return err
	}
	registro := prometheus.NewRegistry()
	g := grpc.NewServer(op...)
	diquev1.RegisterDiqueServer(g, servidor.Nuevo(p, registro))
	salud := health.NewServer()
	grpc_health_v1.RegisterHealthServer(g, salud)

	oido, err := net.Listen("tcp", direccion)
	if err != nil {
		return err
	}
	metricas := &http.Server{
		Addr: valor("DIQUE_METRICAS", "127.0.0.1:7071"), ReadHeaderTimeout: 5 * time.Second,
		Handler: promhttp.HandlerFor(registro, promhttp.HandlerOpts{}),
	}
	fallo := make(chan error, 2)
	go func() { fallo <- g.Serve(oido) }()
	go func() { fallo <- metricas.ListenAndServe() }()
	slog.Info("Dique atiende", "direccion", direccion, "metricas", metricas.Addr, "reglas", len(reglas))

	select {
	case err := <-fallo:
		return err
	case <-ctx.Done():
	}
	// Se despide en orden: avisa que ya no reciba más, termina lo pendiente y cierra.
	salud.Shutdown()
	listo := make(chan struct{})
	go func() { g.GracefulStop(); close(listo) }()
	select {
	case <-listo:
	case <-time.After(10 * time.Second):
		g.Stop()
	}
	return metricas.Close()
}
