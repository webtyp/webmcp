// Package buildassets is the build-time side of webmcp: the pinned polyfill sitec serves beside the page. Nothing of
// it ships in the page.
package buildassets

import (
	_ "embed"

	"webtyp.com/js"
	"webtyp.com/webmcp"
)

// polyfillJS is @w3c/webmcp-polyfill 0.2.1 (dist/polyfill.js, Apache-2.0, webmcp-polyfill.LICENSE), copied
// unchanged: npm sha512 CDgJroPd…aahog== verified; sha256 of the file 522f28e9…5a870.
//
//go:embed webmcp-polyfill.js
var polyfillJS string

// RenderJS emits the pinned polyfill as its own file (webmcp.PolyfillPath), never bundled into /script.js; the page
// loads it only when the browser has no WebMCP.
func RenderJS() []*js.Script {
	return []*js.Script{{Name: webmcp.PolyfillFile, Content: polyfillJS, Module: true}}
}
