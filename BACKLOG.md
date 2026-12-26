# Backlog

Phase 1 in `ROADMAP.md` is the next release work. Start the Phase 2 items below only when a real specification needs them (refer to [PROPOSAL.md](docs/explanation/PROPOSAL.md) section 4.5).

## Translator (`internal/edda`)

- **Nondeterministic selection `one_of(S)` in `after` blocks**
  - Files: `internal/edda/spec.go`, `internal/edda/emit.go`, `internal/edda/edda_test.go`, `README.md`
  - Dependencies: none
  - Goal: `after = { leader = one_of(nodes) }` translates to `/\ leader' \in nodes`, rejects `one_of` outside `after` (such as in `when` or `invariant`), and passes golden and TLC tests.

- **Multiple key updates on the same map in one `after` block** (https://github.com/AlexanderSlokov/naughtian-edda/issues/4)
  - Files: `internal/edda/spec.go`, `internal/edda/edda_test.go`, `README.md`
  - Dependencies: none
  - Goal: One `after` block can set two distinct keys of the same map (for example, `m[k1] = v1` and `m[k2] = v2`) without sequence dependence when `k1 = k2` (refer to [PROPOSAL.md](docs/explanation/PROPOSAL.md) section 4.8 and the `shortcut:` comment in `internal/edda/spec.go`).

## CLI and TLC runner (`cmd/edda`, `internal/edda`)

- **Option `--strict` for steps that occur 0 times** (https://github.com/AlexanderSlokov/naughtian-edda/issues/5)
  - Files: `cmd/edda/main.go`, `internal/edda/tlc.go`, `internal/edda/edda_test.go`, `README.md`
  - Dependencies: none
  - Goal: `edda check --strict spec.hcl` exits with status `1` when any `step` occurs 0 times across all examined states, while default `edda check spec.hcl` keeps TLC pass/fail behavior (`ADR-0001`).
