//go:build js && wasm

// Command wasm exposes the Voxelry engine to the browser as a global
// `voxelry` object with two functions: meta() and run(id, inputsJSON).
// It runs inside a Web Worker so long reconstructions never block the page.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"syscall/js"

	"github.com/reihooneh/voxelry/engine/core"
	_ "github.com/reihooneh/voxelry/engine/tools"
)

func reply(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"ok":false,"error":"internal encoding error"}`
	}
	return string(b)
}

func run(id string, raw string) (out string) {
	defer func() {
		if r := recover(); r != nil {
			out = reply(map[string]any{"ok": false, "error": fmt.Sprint("internal error: ", r)})
		}
	}()
	t, ok := core.Get(id)
	if !ok {
		return reply(map[string]any{"ok": false, "error": "unknown tool"})
	}
	if len(raw) > 16384 {
		return reply(map[string]any{"ok": false, "error": "inputs too large"})
	}
	in := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		return reply(map[string]any{"ok": false, "error": "inputs must be an object of strings"})
	}
	res, err := t.Execute(in, core.Limits{Browser: true}, true)
	if err != nil {
		msg := "could not run this tool"
		if errors.Is(err, core.ErrInput) {
			msg = err.Error()
		}
		return reply(map[string]any{"ok": false, "error": msg})
	}
	return reply(map[string]any{"ok": true, "result": res})
}

func main() {
	api := js.Global().Get("Object").New()
	api.Set("meta", js.FuncOf(func(this js.Value, args []js.Value) any {
		return reply(map[string]any{"categories": core.Categories, "tools": core.All()})
	}))
	api.Set("run", js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) != 2 || args[0].Type() != js.TypeString || args[1].Type() != js.TypeString {
			return reply(map[string]any{"ok": false, "error": "run(id, json) expects two strings"})
		}
		return run(args[0].String(), args[1].String())
	}))
	js.Global().Set("voxelry", api)
	select {}
}
