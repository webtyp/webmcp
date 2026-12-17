package tests

import (
	"strings"
	"testing"

	"webtyp.com/agenttools"
	"webtyp.com/appkit"
	"webtyp.com/json"
	"webtyp.com/model"
	"webtyp.com/router"
	"webtyp.com/view"
	"webtyp.com/webmcp"
)

// searchText is a text kind a person types to find a record, as input.Text is.
type searchText struct{ model.Kind }

func (searchText) SearchableText() {}

var specialty = model.Definition{
	Name:            "specialty",
	Allow:           model.AllActions,
	Rules:           model.Rules{Create: model.HaveNoBusinessRule, Read: model.HaveNoBusinessRule, Update: model.HaveNoBusinessRule, Delete: model.HaveNoBusinessRule},
	OfferedToAgents: model.AllActions,
	AgentAsksFirst:  model.Delete,
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}, ServerOnly: true},
		{Name: "name", Type: searchText{model.Text()}, Label: "Name", NotNull: true},
	},
}

var service = model.Definition{
	Name:  "service",
	Allow: model.Read,
	Rules: model.Rules{Read: model.HaveNoBusinessRule},
	Fields: model.Fields{
		{Name: "id", Type: model.Text(), DB: &model.FieldDB{PK: true}},
	},
}

func app() appkit.App {
	return appkit.App{
		Modules:      []model.ModuleDefinition{{Name: "service_catalog", Entities: []model.Definition{specialty, service}}},
		OpenToAgents: []*model.Definition{&specialty},
	}
}

func screenOf(def *model.Definition) view.Screen {
	return view.Screen{ID: "service_catalog." + def.Name, Permission: model.ResourceOf(def)}
}

// fakeCaller is the transport edge: it records each operation and answers reads with replies.
type fakeCaller struct {
	ops     []string
	replies string
}

func (c *fakeCaller) Call(op router.Operation, args model.Encodable, into model.Decodable, done func(error)) {
	c.ops = append(c.ops, op.String())
	if into != nil {
		reply := c.replies
		if reply == "" {
			reply = "[]"
		}
		if err := json.Decode(reply, into); err != nil {
			done(err)
			return
		}
	}
	done(nil)
}
func (c *fakeCaller) Dispatch(router.Operation, model.Encodable) {}

// offered is the browser agent's side at the edge: it keeps what the last Offer gave it.
type offered struct{ names []string }

func (o *offered) Offer(tools []agenttools.Tool, _ router.Caller) {
	o.names = nil
	for _, tool := range tools {
		o.names = append(o.names, tool.Name)
	}
}

func names(t *webmcp.Tools) string {
	var out []string
	for _, tool := range t.Available() {
		out = append(out, tool.Name)
	}
	return strings.Join(out, ",")
}

func TestScreenShown_OffersOnlyTheToolsOfTheOpenScreen(t *testing.T) {
	agent := &offered{}
	tools, err := webmcp.New(&fakeCaller{}, app(), agent)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(tools); got != "" {
		t.Fatalf("before any screen nothing is offered, got %s", got)
	}
	tools.ScreenShown(screenOf(&specialty))
	want := "service_catalog.specialty.create,service_catalog.specialty.read,service_catalog.specialty.update,service_catalog.specialty.delete"
	if got := names(tools); got != want {
		t.Fatalf("on the specialty screen want %s, got %s", want, got)
	}
	if got := strings.Join(agent.names, ","); got != want {
		t.Fatalf("the browser agent is offered %s, want %s", got, want)
	}
	tools.ScreenShown(screenOf(&service))
	if got := names(tools); got != "" || len(agent.names) != 0 {
		t.Fatalf("a screen whose entity is not opened offers nothing, got %s (agent %v)", got, agent.names)
	}
	tools.ScreenShown(view.Screen{ID: "devtools.api"})
	if got := names(tools); got != "" {
		t.Fatalf("a screen with no permission offers nothing, got %s", got)
	}
}

func TestRun_RunsOnlyToolsOfTheOpenScreen(t *testing.T) {
	caller := &fakeCaller{replies: `[{"id":"s1","name":"Pediatría"}]`}
	tools, err := webmcp.New(caller, app(), &offered{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tools.Run(nil, "service_catalog.specialty.read", `{}`); err == nil {
		t.Fatal("with no screen open the tool is not available")
	}
	tools.ScreenShown(screenOf(&specialty))
	reply, err := tools.Run(nil, "service_catalog.specialty.read", `{"search":"pedia"}`)
	if err != nil {
		t.Fatal(err)
	}
	if reply != `[{"name":"Pediatría"}]` || len(caller.ops) != 1 || caller.ops[0] != "service_catalog.specialty.read" {
		t.Fatalf("unexpected run: reply %s, ops %v", reply, caller.ops)
	}
}

func TestNew_RefusesWhatCannotWork(t *testing.T) {
	if _, err := webmcp.New(nil, app(), &offered{}); err == nil {
		t.Error("no caller must be refused")
	}
	if _, err := webmcp.New(&fakeCaller{}, app(), nil); err == nil {
		t.Error("nowhere to offer the tools must be refused")
	}
	broken := app()
	broken.Modules = nil
	if _, err := webmcp.New(&fakeCaller{}, broken, &offered{}); err == nil {
		t.Error("an opened entity no module holds must be refused")
	}
}
