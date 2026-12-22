// Package frontend offers the open screen's tools to a browser agent through the browser's WebMCP
// (document.modelContext), loading the pinned polyfill when the browser has none. The app's browser main passes it to
// webmcp.New.
package frontend

import (
	"webtyp.com/js"

	"webtyp.com/agenttools"
	"webtyp.com/await"
	"webtyp.com/fmt"
	"webtyp.com/router"
	"webtyp.com/webmcp"
)

const (
	errNotSecure      = "webmcp: no tool is offered to an AI agent because the page is not on https or localhost."
	errPolyfillLoad   = "webmcp: loading the WebMCP polyfill failed, so no tool is offered to an AI agent. Reason:"
	errNoModelContext = "webmcp: after the polyfill the browser still has no place to offer tools to an AI agent."
	errRegisterFailed = "webmcp: the browser refused to offer this tool to the AI agent:"
	errScreensWork    = "The screens work as usual."
)

// ModelContext is the browser's WebMCP (document.modelContext) as a webmcp.Offerer: it holds what this page registered
// for the open screen. Aborting the controller withdraws every tool at once (the WebMCP way), and the Go functions
// behind them are released.
//
//	agentTools, err := webmcp.New(b.Caller, config.App, &frontend.ModelContext{})
type ModelContext struct {
	abort js.Value
	funcs []js.Func
}

var _ webmcp.Offerer = (*ModelContext)(nil)

func (r *ModelContext) withdraw() {
	if r.abort.Truthy() {
		r.abort.Call("abort")
	}
	for _, f := range r.funcs {
		f.Release()
	}
	*r = ModelContext{}
}

// Offer withdraws the tools of the screen before and offers tools, each run through caller. It returns at once: the
// registration runs in its own goroutine because loading the polyfill and registerTool are promises.
func (m *ModelContext) Offer(tools []agenttools.Tool, caller router.Caller) {
	m.withdraw()
	if len(tools) == 0 {
		return
	}
	ctrl := js.Global().Get("AbortController").New()
	m.abort = ctrl
	signal := ctrl.Get("signal")
	var calls []js.Value
	for _, tool := range tools {
		exec := executeFunc(tool, caller)
		m.funcs = append(m.funcs, exec)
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

// executeFunc is the tool's execute: it answers a promise that the tool's result resolves, so the browser's event
// loop never waits on Go. A refusal («which one?», «no permission») resolves too, as a result marked isError: a
// rejected promise reaches the agent as a bare OperationError and the agent would never read why.
func executeFunc(tool agenttools.Tool, caller router.Caller) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		input := "{}"
		if len(args) > 0 && args[0].Truthy() {
			input = js.Global().Get("JSON").Call("stringify", args[0]).String()
		}
		var start js.Func
		start = js.FuncOf(func(_ js.Value, settle []js.Value) any {
			resolve := settle[0]
			start.Release()
			go tool.Run(input, caller, func(reply string, err error) { resolve.Invoke(toolResult(reply, err)) })
			return nil
		})
		return js.Global().Get("Promise").New(start)
	})
}

// toolResult is the result an agent reads, in MCP's shape (CallToolResult), which WebMCP agents also expect:
// {content: [{type: "text", text}], isError}.
func toolResult(reply string, err error) js.Value {
	text := reply
	if err != nil {
		text = err.Error()
	}
	part := js.Global().Get("Object").New()
	part.Set("type", "text")
	part.Set("text", text)
	content := js.Global().Get("Array").New()
	content.Call("push", part)
	result := js.Global().Get("Object").New()
	result.Set("content", content)
	result.Set("isError", err != nil)
	return result
}

// modelContext is document.modelContext, loading the pinned polyfill (webmcp.PolyfillPath) first when the browser has none.
func modelContext() (js.Value, error) {
	doc := js.Global().Get("document")
	if !doc.Get("modelContext").Truthy() {
		if !js.Global().Get("isSecureContext").Bool() {
			return js.Value{}, fmt.Err(errNotSecure, errScreensWork)
		}
		if err := loadPolyfill(); err != nil {
			return js.Value{}, fmt.Err(errPolyfillLoad, err.Error(), errScreensWork)
		}
	}
	context := doc.Get("modelContext")
	if !context.Truthy() {
		return js.Value{}, fmt.Err(errNoModelContext, errScreensWork)
	}
	return context, nil
}

// trustedPolicyName is the Trusted Types policy webmcp creates to load its polyfill: the app's Content-Security-Policy
// requires Trusted Types for scripts and forbids eval, so the polyfill arrives as a <script type="module"> whose URL
// this policy vouches for, and the policy vouches for that one URL only.
const trustedPolicyName = "webmcp"

// polyfillLoaded is the promise of the polyfill's <script>: the page loads it once, whatever screens come after.
var polyfillLoaded js.Value

// loadPolyfill adds <script type="module" src="/webmcp-polyfill.js"> to the page and waits until it ran.
func loadPolyfill() error {
	if !polyfillLoaded.Truthy() {
		doc := js.Global().Get("document")
		script := doc.Call("createElement", "script")
		script.Set("type", "module")
		script.Set("src", trustedPolyfillURL())
		var start js.Func
		start = js.FuncOf(func(_ js.Value, settle []js.Value) any {
			start.Release()
			script.Set("onload", settle[0])
			script.Set("onerror", js.FuncOf(func(js.Value, []js.Value) any {
				settle[1].Invoke(js.Global().Get("Error").New(webmcp.PolyfillPath))
				return nil
			}))
			return nil
		})
		polyfillLoaded = js.Global().Get("Promise").New(start)
		doc.Get("head").Call("appendChild", script)
	}
	_, err := await.Promise(polyfillLoaded)
	return err
}

// trustedPolyfillURL is webmcp.PolyfillPath as a TrustedScriptURL where the browser has Trusted Types, else plain text.
func trustedPolyfillURL() any {
	tt := js.Global().Get("trustedTypes")
	if !tt.Truthy() || !tt.Get("createPolicy").Truthy() {
		return webmcp.PolyfillPath
	}
	opts := js.Global().Get("Object").New()
	opts.Set("createScriptURL", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) == 0 || args[0].String() != webmcp.PolyfillPath {
			panic(js.Global().Get("TypeError").New(webmcp.PolyfillPath))
		}
		return webmcp.PolyfillPath
	}))
	return tt.Call("createPolicy", trustedPolicyName, opts).Call("createScriptURL", webmcp.PolyfillPath)
}

func warn(err error) {
	js.Global().Get("console").Call("warn", err.Error())
}
