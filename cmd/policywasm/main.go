//go:build js && wasm

// Run using the same Go distribution's wasm_exec.js. No filesystem calls.
package main

import (
	rt "creative-runtime/runtime"
	"encoding/json"
	"syscall/js"
)

func main() {
	fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 1 || args[0].Type() != js.TypeString {
			return `{"error":"expected JSON string"}`
		}
		v, err := rt.DecideJSON([]byte(args[0].String()))
		if err != nil {
			v = map[string]string{"error": err.Error()}
		}
		b, _ := json.Marshal(v)
		return string(b)
	})
	js.Global().Set("creativeDecide", fn)
	select {}
}
