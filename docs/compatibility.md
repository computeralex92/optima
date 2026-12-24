# Upstream compatibility policy

`optima` is a drop-in replacement for the upstream
[`evcc-io/optimizer`](https://github.com/evcc-io/optimizer) service. This document
is the contract: what must match upstream, how upstream changes are absorbed, and
which deliberate divergences exist.

## The compatibility contract

Frozen 1:1 with upstream:

- Paths and methods: `POST /optimize/charge-schedule`, `GET /optimize/health`,
  `POST /optimize/explain`, `POST /optimize/explain/feedback`.
- Request/response JSON shape, field names and defaults.
- The optional `uncertainty` block (`ft_dev`, `gt_dev`, `budget`) and the 100 MWh
  per-step maximum on `gt`/`ft`.
- The optional `circuits` list: each entry caps the summed charge power of the
  batteries it indexes. Discharging is not counted and entries are independent.
- The optional per-step `s_cap`: lowers `s_max` for that step as a soft bound, so
  a state already above it stays solvable. Used to hold charge back for late
  charging.
- The optional per-battery `c_max_imp`: caps only the grid share of charging;
  surplus solar charges on top, and `c_min` must not exceed it.
- The optional per-battery `c_imp_fixed`: on/off grid charging at `c_max_imp`
  (or `c_max`) for the first 12 hours, with the filling step allowed to charge
  less and surplus still charging at any power.
- The optional per-battery `eta_c` / `eta_d`: overrides the request efficiencies
  for that battery.
- The explain request, response, 400, 502, and 503 shapes.
- The `status` enum: `Optimal, Feasible, Infeasible, Unbounded, Undefined, Not Solved`.
- The error response shape.
- Network port `7050`.
- `OPTIMIZER_*` environment variable names.

**Conflict rule.** Upstream wins on shape and semantics; we win on which schedule is
returned among equal-or-better ones.

**Acceptance.** A response is conformant iff `status` matches upstream's,
`objective_value` is at-least upstream's, and the model invariants (energy balance,
SOC bounds, `c_min` gating) hold. Schedule arrays are deliberately not compared.
This is enforced by `internal/optimizer/conformance_test.go` (`TestConformance`) and
is the only acceptance gate for absorbing upstream changes.

## evcc UI constraint (evcc ≥ 0.319.0)

evcc renders its "Explain plan" card only when its optimizer URI is the hosted
service (`optimizer.evcc.io`). For any self-hosted optimizer the card is hidden,
even when `/optimize/explain` works — the endpoint and its JSON are unchanged.
Call it directly, through evcc's ungated `POST /api/optimizer/explain`, or from
the bundled `/debug` page. evcc ≥ 0.319.0 also stops sending its sponsor token to
self-hosted optimizers, so `OPTIMIZER_LOG_SUBJECT` stays empty for
evcc-originated solves.

## Absorbing upstream changes

`openapi.yaml` and `test_cases/` are vendored from upstream at the revision recorded
in `upstream.lock`. The `.github/workflows/upstream-drift.yml` job checks upstream
`main` weekly and opens one issue labelled `upstream-drift` when a file is added,
changed or removed.

Triage an opened drift issue:

1. On a branch, run `make vendor-upstream REV=<sha>` (the SHA is in the issue).
2. Run `go test ./...`.
3. Green and the change is additive (a new optional field, a new enum value, a new
   case) — review the diff, commit, close the issue.
4. A golden case fails — decide whether it is our regression (fix the solver) or an
   upstream semantic change (absorb it; if it collides with one of our divergences,
   record or retire that divergence here). Never loosen the acceptance rule to make
   a case pass.

## Divergence registry

Each row is an intentional deviation from upstream. All are permitted by the conflict
rule and pinned by a test.

| id | surface | what differs | why | pinned by | upstream-compat impact |
|---|---|---|---|---|---|
| D1 | validation | `p_N`, `p_E`, `p_a` may be negative | day-ahead prices and export tariffs go negative; `gt` and `ft` still require `>= 0` | `internal/optimizer/validate_test.go` | accepts a superset of the schema; cannot reject a valid request |
| D3 | validation | empty series rejected; every `time_series` array must match `gt`'s length | an empty horizon cannot be solved | `TestValidateRejectsEmptySeries`, `TestValidateSeriesLengthMismatch` | rejects empty or mismatched series only; every vendored case passes |
| D4 | validation | `eta_c`/`eta_d` (request and per battery) must be in `(0, 1]`; `c_min` must not exceed `c_max` or, with grid charging, `c_max_imp` | a zero or above-one efficiency is not physical; charging limits must be consistent | `TestValidateRejectsZeroEta`, `TestValidateCollectsEveryFailure`, `TestValidateRejectsBadBatteryLimits` | rejects `eta` outside the physical range and impossible limits; upstream defaults to 0.95 |
| D5 | schedule | peak-profile smoothing: a flatter profile at equal-or-better objective | upstream pins only the horizon maximum, so a plateau and a jagged profile score alike | `TestSolve024PeakFlat`, `TestPeakStagePinsActivePeak` | schedule choice only; objective never worse than upstream |
| D6 | schedule | proven-optimal tie-breaks (the preference stage runs at zero MIP gap) | upstream stops at an approximate LP floor | `TestSolve024CostObjective`, `TestContinuityKeepsPreferenceValue` | schedule choice only; objective never worse than upstream |
| D7 | schedule | continuity is a real objective under hard cost, peak and preference bounds | never trades money or preference value for a nicer schedule | `TestContinuityReducesChargeStarts`, `TestContinuitySpendsNoMoney`, `TestContinuityKeepsPreferenceValue` | schedule choice only; objective never worse than upstream |
| D8 | endpoints | `/optimize/explain/feedback` does not store votes | feedback storage is not implemented; the route always returns 503 | `TestExplainFeedbackUnconfigured` | explanations are served; feedback stays unavailable until a store is added |

D2 (`dt > 0`) was retired when upstream's `openapi.yaml` gained
`exclusiveMinimum: true` on `dt`. The validator is unchanged and now matches the
schema; `TestValidateRejectsNonPositiveStep` pins the behavior and the
per-element `time_series.dt.<i>` detail key.

Every schedule divergence (D5–D7) is additionally bound by `TestConformance`'s
match-or-beat acceptance: the schedule we return may differ from upstream's, but its
objective value may never be worse.

## Our additions

Anything we add must be optional with an upstream-safe default and must never change
the shape of an existing response.

| id | addition | default | pinned by |
|---|---|---|---|
| A1 | `OPTIMIZER_LLM_BASE_URL`, `OPTIMIZER_LLM_API_KEY`, `OPTIMIZER_LLM_MODEL` select any OpenAI-compatible chat-completions provider for `/optimize/explain` | unset, then `OPTIMIZER_AZURE_OPENAI_*`, otherwise 503 | `internal/explain/config_test.go`, `internal/api/explain_test.go` |
| A2 | `OPTIMIZER_LLM_SESSION_ID` sends `x-opencode-session` on generic `/optimize/explain` provider requests, for OpenCode Go | unset: no session header; never sent to Azure | `internal/explain/client_test.go`, `internal/settings/settings_test.go` |

The generic variables take precedence over the Azure fallback. They never change the
charge-schedule response or the explain response shape.
