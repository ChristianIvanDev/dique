package main

import (
	"encoding/json"
	"syscall/js"
)

func enJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func main() {
	m, _ := nuevoMundo(3, "local")
	js.Global().Set("dique", map[string]any{
		"reiniciar": js.FuncOf(func(_ js.Value, a []js.Value) any {
			apagada := m.redis.apagada
			nuevo, err := nuevoMundo(a[0].Int(), a[1].String())
			if err != nil {
				return err.Error()
			}
			nuevo.redis.apagada = apagada
			m = nuevo
			return ""
		}),
		"redis": js.FuncOf(func(_ js.Value, a []js.Value) any { m.redis.apagada = !a[0].Bool(); return nil }),
		"avanzar": js.FuncOf(func(_ js.Value, a []js.Value) any {
			return enJSON(m.avanzar(int64(a[0].Int()), a[1].Float(), a[2].Int()))
		}),
		"orilla": js.FuncOf(func(js.Value, []js.Value) any { return enJSON(orilla()) }),
	})
	select {}
}
