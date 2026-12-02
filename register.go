//go:build !wasm

package webmcp

import "webtyp.com/agenttools"

// registration is empty outside the browser: there is no document.modelContext to register in.
type registration struct{}

// register does nothing outside the browser, where WebMCP does not exist; the tools of the open screen stay
// readable through Available and Run.
func (t *Tools) register([]agenttools.Tool) { t.registration = registration{} }
