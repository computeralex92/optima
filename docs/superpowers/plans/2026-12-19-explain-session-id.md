# OpenCode Go Session Header Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Send an opt-in `x-opencode-session` header on generic explain requests so OpenCode Go accepts them.

**Architecture:** Thread an optional string from `OPTIMIZER_LLM_SESSION_ID` through `settings.Settings` and `explain.Resolve` into `explain.Config`; `Client.Complete` sets the header only when non-empty on the generic dialect.

**Tech Stack:** Go standard library, existing `httptest` tests.

**Spec:** `docs/superpowers/specs/2026-12-19-explain-session-id-design.md`

## Global Constraints

- Default behavior sends no session header.
- No new dependencies.
- Azure request shape unchanged.

## Review Focus

- Empty setting must leave the header absent, not empty-valued.
- Azure requests must never include the header even when configured.
- Generic requests must preserve existing auth and body fields.
- Setting must survive env loading verbatim (no trimming/generation).
- All `Resolve` call sites and tests must compile with the new argument.

---

### Task 1: Add optional session ID and header

**Files:**
- Modify: `internal/settings/settings.go`
- Modify: `internal/settings/settings_test.go`
- Modify: `internal/explain/config.go`
- Modify: `internal/explain/config_test.go`
- Modify: `internal/explain/client.go`
- Modify: `internal/explain/client_test.go`
- Modify: `internal/api/server.go`
- Modify: `README.md`
- Modify: `docs/compatibility.md`

**Interfaces:**
- Consumes: existing `settings.Load`, `explain.Resolve`, `explain.NewClient`.
- Produces:
  - `settings.Settings.LLMSessionID string`
  - `explain.Config.SessionID string`
  - `explain.Resolve(genericBaseURL, genericAPIKey, genericModel, genericSessionID, azureEndpoint, azureAPIKey, azureDeployment string) Config`

- [ ] **Step 1: Write failing tests**

In `internal/settings/settings_test.go`, add `OPTIMIZER_LLM_SESSION_ID` to
`optimizerEnv`, set it in `TestLoadLLMConfig` to `ses_test_123`, and assert
`s.LLMSessionID == "ses_test_123"`.

In `internal/explain/config_test.go`, update `Resolve` calls to pass the new
session argument (empty except the generic test). In `TestResolveGeneric`, pass
`"ses_test"` and assert `c.SessionID == "ses_test"`. Add an assertion in
`TestResolveAzureFallback` that `c.SessionID == ""`.

In `internal/explain/client_test.go`, add:
- `TestCompleteGenericSessionHeader`: server asserts
  `r.Header.Get("x-opencode-session") == "ses_test"`; client uses
  `Config{BaseURL: srv.URL, Model: "m", SessionID: "ses_test"}`.
- `TestCompleteGenericNoSessionHeader`: server asserts
  `r.Header.Get("x-opencode-session") == ""`; client uses empty `SessionID`.
- `TestCompleteAzureNoSessionHeader`: server asserts
  `r.Header.Get("x-opencode-session") == ""`; client uses Azure config with
  `SessionID: "ses_test"`.

- [ ] **Step 2: Run tests to verify failure**

Run: `go test ./internal/settings ./internal/explain ./internal/api`
Expected: fail to compile on missing field/argument.

- [ ] **Step 3: Implement**

In `internal/settings/settings.go`:
- Add `LLMSessionID string // optional OpenCode Go session header` to `Settings`.
- In `Load`, set `s.LLMSessionID = os.Getenv("OPTIMIZER_LLM_SESSION_ID")`.

In `internal/explain/config.go`:
- Add `SessionID string` to `Config`.
- Add `genericSessionID` parameter to `Resolve` after `genericModel`.
- Generic return: include `SessionID: genericSessionID`. Azure return unchanged.

In `internal/explain/client.go`, after auth header setup:
```go
if !c.cfg.Azure && c.cfg.SessionID != "" {
    req.Header.Set("x-opencode-session", c.cfg.SessionID)
}
```

In `internal/api/server.go`, pass `s.LLMSessionID` after `s.LLMModel`.

Update `README.md` explain paragraph to document
`OPTIMIZER_LLM_SESSION_ID` as optional: when set, sends
`x-opencode-session` on generic provider requests (for OpenCode Go); unset
sends nothing. Update `docs/compatibility.md` additions table with A2 and
mention it in the follow-up line.

- [ ] **Step 4: Run tests and vet**

Run: `go test ./... && go vet ./...`
Expected: PASS.

- [ ] **Step 5: Commit**

Stage only the files above plus spec and plan; commit as
`feat(explain): add opt-in OpenCode Go session header`.
