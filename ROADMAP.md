# Roadmap

## Phase 0: MVP (v0.1.0)

- Translator for language version 0. Source: [PROPOSAL.md](docs/explanation/PROPOSAL.md) sections 6 to 9.
  Edda gives the commands `edda check` and `edda emit`. Each word in the vocabulary has a golden test.
  Goal: Edda completes the three steps in PROPOSAL.md section 9.

## Phase 0.1: Multi-node vocabulary and diagnostics (v0.1.1)

Real specifications for Helvilette Othela (`HIP-0001`) gave the need for these additions.

- Add booleans (`true`, `false`), equality (`==`, `!=`), and logical operators (`&&`, `||`, `!`) to the vocabulary (issue #3).
- Add `const`, `set(...)`, maps, `for_each`, `each`, `all(...)`, and `any(...)` for multi-node protocols (issue #4).
- Warn when a `step` occurs 0 times across all examined states, and add the prefix `Invariant_` when an invariant sentence starts with a digit (issue #5).
- Add the command `edda version`.
  Goal: `edda check` verifies a multi-node specification without duplicated node steps, warns on steps that occur 0 times, and accepts invariant sentences that start with a digit.

## Phase 1: Distribution (v0.2.0)

Start this phase after Phase 0 is complete.

- Homebrew formula in the Naughtian tap. One `brew install` must install Edda and TLC.
  - The formula builds the `edda` binary from the source.
  - The formula installs `tla2tools.jar` as a resource. Use the version and SHA-256 in `scripts/tla2tools.txt`.
  - The formula depends on `openjdk`, because TLC needs Java.
  - Edda must find the jar from the formula without the variable `EDDA_TLA2TOOLS`.
  Goal: On a clean macOS and on a clean Linux, `brew install` followed by `edda check` on the PROPOSAL.md section 6 specification gives the correct result.

## Phase 2: Extended vocabulary and strict diagnostics (v0.3.0)

Start each item only when a real specification needs it. Refer to [PROPOSAL.md](docs/explanation/PROPOSAL.md) section 4.5.

- Nondeterministic selection `one_of(S)` in `after` blocks ([PROPOSAL.md](docs/explanation/PROPOSAL.md) section 6.2).
- Multiple key updates on the same map in one `after` block without sequence order ([PROPOSAL.md](docs/explanation/PROPOSAL.md) section 4.8).
- Option `--strict` on `edda check` to fail when a `step` occurs 0 times (issue #5).
  Goal: Specifications that need nondeterministic choice, simultaneous two-key map updates, or CI checks against steps that occur 0 times have explicit support with golden and TLC tests.
