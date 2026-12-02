# Tests

| Test | Rule |
|---|---|
| [TestScreenShown_OffersOnlyTheToolsOfTheOpenScreen](../tests/webmcp_test.go) | a screen offers the tools of the opened entity it shows (its Permission); another screen, or one with no permission, offers nothing |
| [TestRun_RunsOnlyToolsOfTheOpenScreen](../tests/webmcp_test.go) | Run runs a tool of the open screen through the session's caller; a tool of no open screen is refused |
| [TestNew_RefusesWhatCannotWork](../tests/webmcp_test.go) | no caller, or an opened entity no module holds, fails at New |
| [TestScreenShown_RegistersInModelContextAndWithdraws](../tests/register_wasm_test.go) | in the browser the open screen's tools are registered in document.modelContext (JSON schema, read-only and asks-first hints; execute answers through the caller in MCP's result shape, a refusal as isError with its reason) and withdrawn when the screen changes |
