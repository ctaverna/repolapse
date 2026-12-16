//go:build js && wasm

// Command repolapse-web is the program of the web player, compiled to
// WebAssembly. It puts one object, repolapse, in the page; the work is done
// by internal/webapi.
package main

import (
	"syscall/js"

	"github.com/ctaverna/repolapse/internal/webapi"
)

// version is set by the build (scripts/build-web.sh).
var version = "dev"

var player *webapi.Player

func fail(err error) any { return map[string]any{"error": err.Error()} }

func errMsg(s string) any { return map[string]any{"error": s} }

func fn(f func(args []js.Value) any) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) (out any) {
		defer func() {
			if v := recover(); v != nil {
				out = errMsg("internal error")
			}
		}()
		return f(args)
	})
}

func main() {
	api := map[string]any{
		// load(bytes, {duration, fps}) -> {name, url, commits, authors, files, anonymized, steps, frames, fps}
		"load": fn(func(a []js.Value) any {
			if len(a) < 1 || a[0].Type() != js.TypeObject {
				return errMsg("load needs the bytes of the file")
			}
			data := make([]byte, a[0].Get("length").Int())
			js.CopyBytesToGo(data, a[0])
			var duration float64
			var fps int
			if len(a) > 1 && a[1].Type() == js.TypeObject {
				if v := a[1].Get("duration"); v.Type() == js.TypeNumber {
					duration = v.Float()
				}
				if v := a[1].Get("fps"); v.Type() == js.TypeNumber {
					fps = v.Int()
				}
			}
			p, info, err := webapi.Load(data, duration, fps)
			if err != nil {
				return fail(err)
			}
			player = p
			return map[string]any{
				"name": info.Name, "url": info.URL, "commits": info.Commits, "authors": info.Authors,
				"files": info.Files, "anonymized": info.Anonymized, "steps": info.Steps,
				"frames": info.Frames, "fps": info.FPS,
			}
		}),
		// setSize(cols, rows) -> {} or {error}
		"setSize": fn(func(a []js.Value) any {
			if player == nil || len(a) < 2 {
				return errMsg("no history is loaded")
			}
			if err := player.SetSize(a[0].Int(), a[1].Int()); err != nil {
				return fail(err)
			}
			return map[string]any{}
		}),
		// render(step, runes, fg, bg) -> {cols, rows} or {error}; the three
		// arguments are Uint8Arrays of the sizes webapi.CellBytes gives.
		"render": fn(func(a []js.Value) any {
			if player == nil || len(a) < 4 {
				return errMsg("no history is loaded")
			}
			nr, nc := player.CellBytes()
			runes, fg, bg := make([]byte, nr), make([]byte, nc), make([]byte, nc)
			cols, rows, err := player.Render(a[0].Int(), runes, fg, bg)
			if err != nil {
				return fail(err)
			}
			js.CopyBytesToJS(a[1], runes)
			js.CopyBytesToJS(a[2], fg)
			js.CopyBytesToJS(a[3], bg)
			return map[string]any{"cols": cols, "rows": rows}
		}),
		// summary() -> the line for the text alternative
		"summary": fn(func(_ []js.Value) any {
			if player == nil {
				return ""
			}
			return player.Summary()
		}),
	}
	obj := js.Global().Get("Object").New()
	for k, v := range api {
		obj.Set(k, v)
	}
	obj.Set("version", version)
	js.Global().Set("repolapse", obj)
	select {}
}
