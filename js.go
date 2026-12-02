//go:build !wasm

package webmcp

import (
	_ "embed"

	"webtyp.com/js"
)

// polyfillJS is @w3c/webmcp-polyfill 0.2.1 (dist/polyfill.js, Apache-2.0, assets/webmcp-polyfill.LICENSE), copied
// unchanged: npm sha512 CDgJroPd…aahog== verified; sha256 of the file 522f28e9…5a870.
//
//go:embed assets/webmcp-polyfill.js
var polyfillJS string

// RenderJS is the sitec producer (zero-value safe on &Tools{}): it emits the pinned polyfill as its own file
// (polyfillPath), never bundled into /script.js; the page loads it only when the browser has no WebMCP.
func (*Tools) RenderJS() []*js.Script {
	return []*js.Script{{Name: polyfillFile, Content: polyfillJS, Module: true}}
}
