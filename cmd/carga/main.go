// carga aprieta uno o varios servidores de Dique y mide dos cosas: cuánto tardan y si la cuenta sale exacta.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	diquev1 "github.com/ChristianIvanDev/dique/proto/dique/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type cuenta struct {
	tardanzas []time.Duration
	pasaron   int
	errores   int
	origen    map[diquev1.Origen]int
}

func main() {
	servidores := flag.String("servidores", "127.0.0.1:7070", "direcciones separadas por comas")
	regla := flag.String("regla", "api", "regla que se prueba")
	clientes := flag.Int("clientes", 1000, "clientes distintos; con 1 se mide si la cuenta es exacta")
	hilos := flag.Int("hilos", 64, "peticiones a la vez")
	dura := flag.Duration("dura", 10*time.Second, "duración")
	limite := flag.Float64("limite", 0, "peticiones por segundo de la regla, para revisar que no pasen de más")
	rafaga := flag.Float64("rafaga", 0, "ráfaga de la regla")
	flag.Parse()

	var d []diquev1.DiqueClient
	for dir := range strings.SplitSeq(*servidores, ",") {
		c, err := grpc.NewClient(dir, grpc.WithTransportCredentials(insecure.NewCredentials()))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		defer c.Close()
		d = append(d, diquev1.NewDiqueClient(c))
	}

	inicio := time.Now()
	ctx, cancelar := context.WithDeadline(context.Background(), inicio.Add(*dura))
	defer cancelar()
	cuentas := make([]cuenta, *hilos)
	var wg sync.WaitGroup
	for h := range *hilos {
		wg.Go(func() {
			c := cuenta{origen: map[diquev1.Origen]int{}}
			for i := h; time.Since(inicio) < *dura; i += *hilos {
				antes := time.Now()
				resp, err := d[i%len(d)].Revisar(ctx, &diquev1.RevisarRequest{
					Regla: *regla, Cliente: fmt.Sprintf("carga-%d-%d", inicio.UnixNano(), i%*clientes),
				})
				if err != nil {
					if ctx.Err() == nil {
						c.errores++
					}
					continue
				}
				c.tardanzas = append(c.tardanzas, time.Since(antes))
				c.origen[resp.GetOrigen()]++
				if resp.GetPermitido() {
					c.pasaron++
				}
			}
			cuentas[h] = c
		})
	}
	wg.Wait()
	paso := time.Since(inicio)

	total := cuenta{origen: map[diquev1.Origen]int{}}
	for _, c := range cuentas {
		total.tardanzas = append(total.tardanzas, c.tardanzas...)
		total.pasaron += c.pasaron
		total.errores += c.errores
		for o, n := range c.origen {
			total.origen[o] += n
		}
	}
	n := len(total.tardanzas)
	if n == 0 {
		fmt.Fprintln(os.Stderr, "nadie contestó")
		os.Exit(1)
	}
	slices.Sort(total.tardanzas)
	p := func(q float64) time.Duration { return total.tardanzas[int(q*float64(n-1))].Round(time.Microsecond) }
	fmt.Printf("%d servidores, %d clientes, %d a la vez, %v\n", len(d), *clientes, *hilos, paso.Round(time.Millisecond))
	fmt.Printf("  %.0f por segundo; p50 %v, p95 %v, p99 %v, máximo %v; errores %d\n", float64(n)/paso.Seconds(), p(.5), p(.95), p(.99), p(1), total.errores)
	fmt.Printf("  pasaron %d de %d; decidió Redis %d, de memoria %d, sin Redis %d\n", total.pasaron, n,
		total.origen[diquev1.Origen_ORIGEN_COMPARTIDO], total.origen[diquev1.Origen_ORIGEN_RECORDADO], total.origen[diquev1.Origen_ORIGEN_SIN_REDIS])
	mal := total.errores > 0
	if *limite > 0 {
		tope := (*rafaga + *limite*paso.Seconds()) * float64(*clientes)
		fmt.Printf("  tope teórico %.0f: se usó el %.1f %%\n", tope, 100*float64(total.pasaron)/tope)
		mal = mal || float64(total.pasaron) > tope
	}
	if mal {
		os.Exit(1)
	}
}
