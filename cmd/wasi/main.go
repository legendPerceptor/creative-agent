// Command wasi is a one-request policy bridge for WASI Preview 1 hosts.
package main

import (
	rt "creative-runtime/runtime"
	"encoding/json"
	"io"
	"os"
)

func main() {
	b, e := io.ReadAll(io.LimitReader(os.Stdin, 65537))
	var result any
	if e == nil {
		result, e = rt.DecideJSON(b)
	}
	if e != nil {
		result = map[string]string{"error": e.Error()}
	}
	if err := json.NewEncoder(os.Stdout).Encode(result); err != nil {
		os.Exit(1)
	}
}
