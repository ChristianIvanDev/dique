# Dique

Limita cuántas peticiones puede hacer cada cliente de una API, aunque la API corra en varios servidores. Está hecho en Go, se usa por gRPC y lleva la cuenta en Redis.

**[Ver la demostración](https://christianivandev.github.io/dique/)**: abre la llave, agrega servidores y apaga Redis. Las decisiones las toma este mismo código, compilado para el navegador.

![La presa se llena y las peticiones que no caben rebotan](docs/demo.png)

## El problema

Si cada servidor cuenta por su lado, un límite de 10 por segundo se vuelve de 50 con cinco servidores. Si la cuenta vuelve a cero en cada segundo, caben 20 peticiones en dos décimas: diez al final de un segundo y diez al inicio del siguiente. Y si Redis se cae, un límite mal hecho tumba la API que debía cuidar.

## Cómo lo resuelve

| Situación | Qué hace Dique |
|---|---|
| Varios servidores preguntan a la vez | La cuenta corre dentro de Redis en un solo paso |
| Cambia el segundo | Nada: usa GCRA, que no trabaja por ventanas |
| Un cliente insiste sin parar | Cada servidor recuerda hasta cuándo está rechazado y contesta sin preguntar a Redis |
| Redis se cae o se congela | Tras tres fallas seguidas deja de esperarlo y aplica lo que diga la regla: contar aparte, permitir o negar |
| Alguien inventa clientes para llenar la memoria | Las tablas tienen tope |

El porqué de cada decisión, con lo que se descartó, está en [docs/DECISIONES.md](docs/DECISIONES.md).

## Usarlo

Hace falta Go 1.27 y un Redis 5 o posterior.

```sh
DIQUE_REDIS=127.0.0.1:6379 go run ./cmd/dique
```

Las reglas van en `reglas.json`:

```json
{ "nombre": "inicio-de-sesion", "limite": 5, "periodo": "1m", "si_falla": "negar" }
```

Para proteger una API de Go:

```go
conexion, err := grpc.NewClient("127.0.0.1:7070", grpc.WithTransportCredentials(insecure.NewCredentials()))
dique := diquev1.NewDiqueClient(conexion)
http.Handle("/", cliente.Proteger(dique, "api", quienEs, miAPI))
```

Quien se pasa recibe un `429` con `Retry-After`. Desde otro lenguaje se usa el contrato [`dique.proto`](proto/dique/v1/dique.proto).

| Variable | Para qué | Si falta |
|---|---|---|
| `DIQUE_DIRECCION` | Dónde atiende | `127.0.0.1:7070` |
| `DIQUE_METRICAS` | Métricas para Prometheus; no llevan clave, no las abras a la red | `127.0.0.1:7071` |
| `DIQUE_REGLAS` | Archivo de reglas | `reglas.json` |
| `DIQUE_REDIS`, `DIQUE_REDIS_USUARIO`, `DIQUE_REDIS_CLAVE`, `DIQUE_REDIS_TLS=si` | Conexión a Redis | `127.0.0.1:6379` |
| `DIQUE_CLAVE`, `DIQUE_TLS_CERT`, `DIQUE_TLS_LLAVE` | Clave y cifrado | Solo atiende en la misma máquina |

Fuera de la misma máquina, Dique no arranca sin clave y sin TLS.

## Cómo se probó

```sh
go test ./...                                  # con un Redis simulado en memoria
DIQUE_REDIS=127.0.0.1:6379 go test ./...       # con uno de verdad
```

- 1,600 peticiones a la vez desde cuatro conexiones distintas dejan pasar exactamente las 100 que caben.
- La cuenta está escrita en Go y en Lua; 3,600 decisiones al azar comprueban que coinciden.
- Redis se tira y se levanta con tráfico en marcha.
- Trece daños hechos a propósito en el código: las pruebas detectan los trece.

En GitHub las pruebas corren contra Redis 7.2 y con el detector de choques entre hilos.

## Medición

Tres servidores, 64 peticiones a la vez durante 10 segundos, el 22 de diciembre de 2026:

| Caso | Por segundo | p50 | p99 | Resultado |
|---|---|---|---|---|
| Un cliente que insiste | 52,502 | 1.0 ms | 3.8 ms | Pasaron 1,199 de 1,200 posibles; el 92 % se contestó sin preguntar a Redis |
| 5,000 clientes dentro de su límite | 22,512 | 2.7 ms | 6.7 ms | Pasaron todas; cada una se consultó en Redis |

Los servidores, Redis y el medidor compartían una máquina de GitHub con 4 procesadores, así que compiten entre sí y no hay red de por medio. Cambia de una corrida a otra. Se repite en [cada ejecución](https://github.com/ChristianIvanDev/dique/actions) y puedes hacerla con `go run ./cmd/carga`.

## Lo que no hace

- Sin Redis y con `si_falla: local`, entre todos los servidores puede pasar el límite multiplicado por el número de servidores.
- Si Redis pierde sus datos, las cuentas empiezan de nuevo.
- Limita a cada cliente, no al total. No detiene un ataque repartido entre muchos clientes.
- No se ha usado en producción.

## Licencia

MIT. Se ofrece tal cual, sin garantía.
