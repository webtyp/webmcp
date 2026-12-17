package webmcp

// PolyfillFile is the name sitec gives the pinned WebMCP polyfill (buildassets.RenderJS); PolyfillPath is where the
// page loads it from (frontend.ModelContext) when the browser has no WebMCP of its own.
const (
	PolyfillFile = "webmcp-polyfill.js"
	PolyfillPath = "/" + PolyfillFile
)
