package servidor

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ChristianIvanDev/dique/almacen"
	"github.com/ChristianIvanDev/dique/cliente"
	"github.com/ChristianIvanDev/dique/limite"
	"github.com/ChristianIvanDev/dique/presa"
	diquev1 "github.com/ChristianIvanDev/dique/proto/dique/v1"
	"github.com/alicebob/miniredis/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

const reglas = `{"reglas":[
	{"nombre":"exacta","limite":1,"periodo":"1h","rafaga":50},
	{"nombre":"cerrada","limite":5,"periodo":"1m","si_falla":"negar"}]}`

type nodo struct {
	diquev1.DiqueClient
	registro *prometheus.Registry
}

// levantar pone un Dique completo, con su red y su propia conexión a Redis.
func levantar(t *testing.T, redis string) nodo { return conClave(t, redis, "clave-de-prueba") }

func conClave(t *testing.T, redis, clave string) nodo {
	t.Helper()
	r, err := limite.Leer(strings.NewReader(reglas))
	if err != nil {
		t.Fatal(err)
	}
	con := almacen.Conectar(almacen.Conexion{Direccion: redis})
	// La espera es larga para que una computadora ocupada no parezca un Redis caído.
	p, err := presa.Nueva(r, almacen.NuevoRedis(con), presa.Opciones{Espera: 2 * time.Second, Pausa: 200 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	oido, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	registro := prometheus.NewRegistry()
	g := grpc.NewServer(grpc.UnaryInterceptor(ConClave("clave-de-prueba")))
	diquev1.RegisterDiqueServer(g, Nuevo(p, registro))
	go g.Serve(oido)
	c, err := grpc.NewClient(oido.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithPerRPCCredentials(cliente.Clave{Valor: clave, SinTLS: true}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close(); g.Stop(); con.Close() })
	return nodo{diquev1.NewDiqueClient(c), registro}
}

func redisDePrueba(t *testing.T) string {
	if dir := os.Getenv("DIQUE_REDIS"); dir != "" {
		return dir
	}
	return miniredis.RunT(t).Addr()
}

func unico(t *testing.T) string { return t.Name() + time.Now().String() }

func TestTresServidoresPorRedDejanPasarLasExactas(t *testing.T) {
	redis := redisDePrueba(t)
	nodos := []nodo{levantar(t, redis), levantar(t, redis), levantar(t, redis)}
	quien := unico(t)
	var pasaron atomic.Int64
	var wg sync.WaitGroup
	for h := range 48 {
		wg.Go(func() {
			for range 20 {
				resp, err := nodos[h%3].Revisar(t.Context(), &diquev1.RevisarRequest{Regla: "exacta", Cliente: quien})
				if err != nil {
					t.Error(err)
					return
				}
				if resp.Permitido {
					pasaron.Add(1)
				} else if resp.ReintentarEn.AsDuration() <= 0 {
					t.Error("rechazó sin decir cuándo volver")
				}
			}
		})
	}
	wg.Wait()
	if pasaron.Load() != 50 {
		t.Fatalf("pasaron %d y cabían 50", pasaron.Load())
	}
}

func TestRedisSeCaeYVuelveEnPlenoTrafico(t *testing.T) {
	m := miniredis.RunT(t) // siempre simulado: aquí hay que tirarlo
	n := levantar(t, m.Addr())
	pedir := func(regla, quien string) *diquev1.RevisarResponse {
		t.Helper()
		resp, err := n.Revisar(t.Context(), &diquev1.RevisarRequest{Regla: regla, Cliente: quien})
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	if r := pedir("exacta", "ana"); r.Origen != diquev1.Origen_ORIGEN_COMPARTIDO {
		t.Fatal(r)
	}
	m.Close()
	pasaron := 0
	for range 200 {
		r := pedir("exacta", "beto")
		if r.Origen != diquev1.Origen_ORIGEN_SIN_REDIS {
			t.Fatal(r)
		}
		if r.Permitido {
			pasaron++
		}
	}
	if pasaron != 50 {
		t.Fatalf("sin Redis pasaron %d y la regla deja 50 por servidor", pasaron)
	}
	if r := pedir("cerrada", "ana"); r.Permitido {
		t.Fatal("la regla pide negar cuando no hay Redis")
	}
	if err := testutil.GatherAndCompare(n.registro, strings.NewReader("# HELP dique_sin_redis 1 mientras se decide sin Redis.\n# TYPE dique_sin_redis gauge\ndique_sin_redis 1\n"), "dique_sin_redis"); err != nil {
		t.Error(err)
	}
	if err := m.Restart(); err != nil {
		t.Fatal(err)
	}
	for fin := time.Now().Add(5 * time.Second); ; time.Sleep(50 * time.Millisecond) {
		if pedir("exacta", "carla").Origen == diquev1.Origen_ORIGEN_COMPARTIDO {
			return
		}
		if time.Now().After(fin) {
			t.Fatal("no volvió a usar Redis")
		}
	}
}

func TestSinLaClaveNoContesta(t *testing.T) {
	for _, clave := range []string{"", "otra", "clave-de-prueb"} {
		_, err := conClave(t, redisDePrueba(t), clave).Revisar(t.Context(), &diquev1.RevisarRequest{Regla: "exacta", Cliente: "ana"})
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("con la clave %q: %v", clave, err)
		}
	}
}

func TestErroresConSuCodigo(t *testing.T) {
	n := levantar(t, redisDePrueba(t))
	for _, c := range []struct {
		p   *diquev1.RevisarRequest
		cod codes.Code
	}{
		{&diquev1.RevisarRequest{Regla: "no hay", Cliente: "a"}, codes.NotFound},
		{&diquev1.RevisarRequest{Regla: "exacta"}, codes.InvalidArgument},
		{&diquev1.RevisarRequest{Regla: "exacta", Cliente: "a", Costo: 51}, codes.InvalidArgument},
	} {
		if _, err := n.Revisar(t.Context(), c.p); status.Code(err) != c.cod {
			t.Errorf("%v: %v", c.p, err)
		}
	}
}

func TestLaAPIProtegidaResponde429(t *testing.T) {
	n := levantar(t, redisDePrueba(t))
	quien := unico(t)
	api := cliente.Proteger(n, "cerrada", func(*http.Request) string { return quien },
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	for i := range 7 {
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		if i < 5 && w.Code != 204 {
			t.Fatalf("petición %d: %d", i+1, w.Code)
		}
		if i >= 5 && (w.Code != 429 || w.Header().Get("Retry-After") != "12") {
			t.Fatalf("petición %d: %d, Retry-After %q", i+1, w.Code, w.Header().Get("Retry-After"))
		}
	}
}

type caido struct{ diquev1.DiqueClient }

func (caido) Revisar(ctx context.Context, _ *diquev1.RevisarRequest, _ ...grpc.CallOption) (*diquev1.RevisarResponse, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestSiDiqueNoContestaLaAPISigue(t *testing.T) {
	api := cliente.Proteger(caido{}, "cerrada", func(*http.Request) string { return "ana" },
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	w := httptest.NewRecorder()
	inicio := time.Now()
	api.ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != 204 || time.Since(inicio) > 2*time.Second {
		t.Fatalf("%d en %v", w.Code, time.Since(inicio))
	}
}
