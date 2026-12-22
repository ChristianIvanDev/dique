# Decisiones

## GCRA en lugar de ventanas
Una ventana fija deja pasar el doble en su orilla. Guardar la hora de cada petición es exacto, pero ocupa memoria por cada una. GCRA es exacto y guarda un solo número por cliente: el momento en que su cuenta quedaría vacía. `TestNingunTramoRebasaElLimite` lo revisa en cualquier tramo de tiempo.

El intervalo entre peticiones se redondea hacia arriba. Con 3 por segundo salen 333,334 µs: se pierde menos de una millonésima y nunca pasa una de más.

## La cuenta dentro de Redis
Leer, calcular y escribir desde Go serían tres pasos, y dos servidores podrían leer lo mismo. Un script de Lua lo hace en uno. El costo es tener la fórmula escrita dos veces; `TestLuaYGoDecidenIgual` vigila que no se separen.

La hora es la de Redis. Así no importa que los relojes de los servidores difieran.

Los números de Lua son exactos hasta 2^53, así que una regla no puede tardar más de un año en recuperarse. Con ese tope la suma queda muy lejos del borde.

## No reintentar contra Redis
La librería reintenta sola. Aquí sería un error: si la cuenta se hizo y se perdió la respuesta, el reintento la haría dos veces.

## Recordar a los rechazados
Un rechazo es definitivo hasta su hora, porque la cuenta solo baja con el tiempo. Cada servidor lo guarda y contesta solo. El plazo se cuenta desde antes de preguntar: ante la duda se vuelve a preguntar, nunca se rechaza de más.

Si alguien borra la llave en Redis para perdonar a un cliente, los servidores que lo recuerdan lo seguirán rechazando hasta esa hora.

## Qué hacer sin Redis lo decide cada regla
- `local`: cada servidor aplica el límite por su cuenta. Es lo que se usa si no se dice nada.
- `permitir`: para lo que vale más que siga funcionando.
- `negar`: para el inicio de sesión, donde un hueco deja probar contraseñas.

Hacen falta tres fallas seguidas para dar a Redis por caído, porque una demora suelta no lo es. Después, cada servidor manda una sola petición por segundo a comprobar si volvió.

La espera de 50 ms no depende de quien pregunta. Si dependiera, un cliente que cuelga rápido haría parecer caído a Redis.

## Los clientes no se guardan tal cual
Pueden ser correos, direcciones IP o claves de API. En Redis va una huella SHA-256 recortada a 128 bits. No los vuelve anónimos: quien tenga acceso a Redis puede comprobar un valor que ya sospecha. Las métricas se separan por regla y nunca por cliente.

## La API sigue si Dique no contesta
`cliente.Proteger` espera 100 ms y deja pasar. Es distinto de `si_falla`, que habla de Redis: aquí el que no responde es Dique, y un límite no debe tirar lo que cuida. Para una regla que deba negar siempre, llama a `Revisar` y trata el error como un rechazo.
