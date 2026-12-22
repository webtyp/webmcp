//go:build wasm

package tests

import (
	"testing"
	"time"
	"webtyp.com/js"

	"webtyp.com/await"
	"webtyp.com/webmcp"
	"webtyp.com/webmcp/frontend"
)

// fakeModelContext is the browser's WebMCP at the edge: it keeps each registered tool and drops it when its signal aborts.
const fakeModelContext = `(() => {
  const tools = [];
  document.modelContext = {
    tools,
    registerTool(tool, options) {
      tools.push(tool);
      options.signal.addEventListener("abort", () => { tools.splice(tools.indexOf(tool), 1); });
      return Promise.resolve();
    },
  };
})()`

func registered() js.Value { return js.Global().Get("document").Get("modelContext").Get("tools") }

func waitForTools(t *testing.T, n int) js.Value {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for registered().Length() != n {
		if time.Now().After(deadline) {
			t.Fatalf("want %d tools registered, got %d", n, registered().Length())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return registered()
}

func TestScreenShown_RegistersInModelContextAndWithdraws(t *testing.T) {
	js.Global().Call("eval", fakeModelContext)
	caller := &fakeCaller{replies: `[{"id":"s1","name":"Pediatría"}]`}
	tools, err := webmcp.New(caller, app(), &frontend.ModelContext{})
	if err != nil {
		t.Fatal(err)
	}
	tools.ScreenShown(screenOf(&specialty))
	list := waitForTools(t, 4)

	var read, del js.Value
	for i := 0; i < list.Length(); i++ {
		switch list.Index(i).Get("name").String() {
		case "service_catalog.specialty.read":
			read = list.Index(i)
		case "service_catalog.specialty.delete":
			del = list.Index(i)
		}
	}
	if !read.Get("annotations").Get("readOnlyHint").Bool() || !del.Get("annotations").Get("consequentialHint").Bool() {
		t.Fatal("read must be read-only and delete must ask first")
	}
	if read.Get("inputSchema").Get("type").String() != "object" {
		t.Fatal("the input schema must be a JSON object, not text")
	}
	input := js.Global().Get("JSON").Call("parse", `{"search":"pedia"}`)
	reply, err := await.Promise(read.Call("execute", input))
	if err != nil {
		t.Fatal(err)
	}
	if text := reply.Get("content").Index(0).Get("text").String(); text != `[{"name":"Pediatría"}]` || reply.Get("isError").Bool() {
		t.Fatalf("unexpected result %s", js.Global().Get("JSON").Call("stringify", reply).String())
	}
	refused, err := await.Promise(del.Call("execute", js.Global().Get("JSON").Call("parse", `{}`)))
	if err != nil {
		t.Fatal("a refusal must resolve, so the agent reads why: ", err)
	}
	if !refused.Get("isError").Bool() || refused.Get("content").Index(0).Get("text").String() == "" {
		t.Fatalf("a delete that names no record must answer why, as isError; got %s", js.Global().Get("JSON").Call("stringify", refused).String())
	}

	tools.ScreenShown(screenOf(&service))
	waitForTools(t, 0)
}
