//go:build wasm

package webmcp

import (
	"syscall/js"

	"webtyp.com/agenttools"
	"webtyp.com/await"
	"webtyp.com/fmt"
)

const (
	errNotSecure      = "webmcp: no tool is offered to an AI agent because the page is not on https or localhost."
	errPolyfillLoad   = "webmcp: loading the WebMCP polyfill failed, so no tool is offered to an AI agent. Reason:"
	errNoModelContext = "webmcp: after the polyfill the browser still has no place to offer tools to an AI agent."
	errRegisterFailed = "webmcp: the browser refused to offer this tool to the AI agent:"
	errScreensWork    = "The screens work as usual."
)

// registration is what this page registered in document.modelContext for the open screen: aborting the controller
// withdraws every tool at once (the WebMCP way), and the Go functions behind them are released.
type registration struct {
	abort js.Value
	funcs []js.Func
}

func (r *registration) withdraw() {
	if r.abort.Truthy() {
		r.abort.Call("abort")
	}
	for _, f := range r.funcs {
		f.Release()
	}
	*r = registration{}
}

// register withdraws the tools of the screen before and offers tools. It returns at once: the registration runs in
// its own goroutine because loading the polyfill and registerTool are promises.
func (t *Tools) register(tools []agenttools.Tool) {
	t.registration.withdraw()
	if len(tools) == 0 {
		return
	}
	ctrl := js.Global().Get("AbortController").New()
	t.registration.abort = ctrl
	signal := ctrl.Get("signal")
	var calls []js.Value
	for _, tool := range tools {
		exec := t.executeFunc(tool)
		t.registration.funcs = append(t.registration.funcs, exec)
		calls = append(calls, toolObject(tool, exec))
	}
	go func() {
		context, err := modelContext()
		if err != nil {
			warn(err)
			return
		}
		options := js.Global().Get("Object").New()
		options.Set("signal", signal)
		for _, call := range calls {
			if signal.Get("aborted").Bool() {
				return
			}
			if _, err := await.Promise(context.Call("registerTool", call, options)); err != nil && !signal.Get("aborted").Bool() {
				warn(fmt.Err(errRegisterFailed, call.Get("name").String(), err.Error(), errScreensWork))
			}
		}
	}()
}

// toolObject is the WebMCP tool dictionary: name, description, input schema and annotations, and execute.
func toolObject(tool agenttools.Tool, exec js.Func) js.Value {
	o := js.Global().Get("Object").New()
	o.Set("name", tool.Name)
	o.Set("description", tool.Description)
	o.Set("inputSchema", js.Global().Get("JSON").Call("parse", tool.InputSchema))
	a := js.Global().Get("Object").New()
	a.Set("readOnlyHint", tool.ReadOnly)
	a.Set("consequentialHint", tool.AsksFirst)
	o.Set("annotations", a)
	o.Set("execute", exec)
	return o
}

// executeFunc is the tool's execute: it answers a promise that the tool's reply resolves, so the browser's event
// loop never waits on Go.
func (t *Tools) executeFunc(tool agenttools.Tool) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		input := "{}"
		if len(args) > 0 && args[0].Truthy() {
			input = js.Global().Get("JSON").Call("stringify", args[0]).String()
		}
		var start js.Func
		start = js.FuncOf(func(_ js.Value, settle []js.Value) any {
			resolve, reject := settle[0], settle[1]
			start.Release()
			go tool.Run(input, t.caller, func(reply string, err error) {
				if err != nil {
					reject.Invoke(js.Global().Get("Error").New(err.Error()))
					return
				}
				resolve.Invoke(reply)
			})
			return nil
		})
		return js.Global().Get("Promise").New(start)
	})
}

// modelContext is document.modelContext, loading the pinned polyfill (polyfillPath) first when the browser has none.
func modelContext() (js.Value, error) {
	doc := js.Global().Get("document")
	if !doc.Get("modelContext").Truthy() {
		if !js.Global().Get("isSecureContext").Bool() {
			return js.Value{}, fmt.Err(errNotSecure, errScreensWork)
		}
		load := js.Global().Get("Function").New("u", "return import(u)")
		if _, err := await.Promise(load.Invoke(polyfillPath)); err != nil {
			return js.Value{}, fmt.Err(errPolyfillLoad, err.Error(), errScreensWork)
		}
	}
	context := doc.Get("modelContext")
	if !context.Truthy() {
		return js.Value{}, fmt.Err(errNoModelContext, errScreensWork)
	}
	return context, nil
}

func warn(err error) {
	js.Global().Get("console").Call("warn", err.Error())
}
