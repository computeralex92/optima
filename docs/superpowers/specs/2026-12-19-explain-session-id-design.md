# Optional OpenCode Go session header for explain

## Intent

OpenCode Go rejects chat requests without `x-opencode-session`
(`400 MissingSessionID`). Optima's explain client currently sends no session
header. Add an opt-in setting so operators using OpenCode Go can supply a
stable session ID; all existing configurations stay unchanged.

## Design

- New environment variable `OPTIMIZER_LLM_SESSION_ID` (string, default empty).
- `settings.Settings` gains `LLMSessionID`, loaded from that variable.
- `explain.Config` gains `SessionID`; `Resolve` receives the generic session ID
  as an additional argument and stores it only on the generic config.
- On generic (non-Azure) chat-completions requests, `Client.Complete` sends
  `x-opencode-session: <SessionID>` only when `SessionID` is non-empty.
- When unset/empty the header is not sent at all; no ID is generated.
- Azure requests never carry the header.
- Update README and `docs/compatibility.md` (addition A2).

## Non-goals

- Dynamic session ID generation or per-request IDs.
- Provider-specific auto-detection by hostname.
- Header-name configuration.
