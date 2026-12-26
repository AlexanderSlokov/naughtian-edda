# Changelog

All notable changes to this project are in this file.
The format is [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Fixed

- Updated the `tla2tools.jar` `v1.8.0` SHA-256 pin in `scripts/tla2tools.txt` to match the stable TLA+ `v1.8.0` release published on `2026-12-24` (which replaced the earlier prerelease asset).
- Enforced LF line endings for `*.sh`, `*.tla`, and `*.cfg` files in `.gitattributes` so `scripts/fetch-tla2tools.sh` and golden tests work on Windows and WSL.

## [0.1.1] - 2026-12-26

### Added

- Command `edda version` to show the release version or git commit of the binary.
- Booleans (`true`, `false`), equality (`==`, `!=`), and logical operators (`&&`, `||`, `!`) in the vocabulary (issue #3). Edda adds parentheses only where TLA+ operator precedence differs from HCL.
- Multi-node vocabulary: `const` blocks, `set(...)`, maps (`{ for n in S : n => e }`, `{ k = v }`), map lookup (`m[k]`), indexed `after` updates (`m[k] = e`), `for_each`/`each` in `step` blocks, and `all([for n in S : e])` / `any([for n in S : e])` quantifiers (issue #4).
- `WARNING:` output in `edda check` when a `step` occurs 0 times across all examined states, from TLC `-coverage` action statistics (issue #5).
- Multi-node golden and TLC integration tests (`testdata/canary.hcl`).

### Fixed

- `edda check` no longer passes `-workers auto` to TLC. TLC now uses its default of one worker thread (`ADR-0001`), which gives deterministic checks and the shortest counterexample trace.
- Invariant sentences that start with a digit now get the prefix `Invariant_` in TLA+ instead of a TLA+ identifier error (issue #5).

## [0.1.0] - 2026-11-25

### Added

- Operators `<` and `>=` in the vocabulary. A specification can now use `count < 2` instead of `2 > count`. README.md now lists the version 0 vocabulary.
- An error for an operator that is not in the vocabulary now names the operator, for example `"==" is not in the approved vocabulary`.
- `Makefile`. `make install` installs Edda and TLC with one command. `make build` and `make test` build and test Edda.
- MVP translator in Go. `edda emit spec.hcl` writes `spec.tla` and `spec.cfg`. `edda check spec.hcl` runs TLC and shows a failure as steps of the HCL specification, with line references. The operator thus does not have to read TLA+.
- Static checks before TLC: unknown variables, `after` for a variable that does not exist, words that are not in the approved vocabulary, invariant names that are not sentences, and names that the TLA+ output uses two times. Edda shows each error at its HCL line.
- Tests: a golden test for the PROPOSAL.md section 6 specification, one test for each word of the version 0 vocabulary, one test for each static check, and a TLC test for the three steps of PROPOSAL.md section 9.
- `scripts/fetch-tla2tools.sh` downloads `tla2tools.jar` into `~/.cache/edda/` and prints its path. The script compares the SHA-256 of the file with the pin in `scripts/tla2tools.txt`. TLC thus has the same version on all computers. Homebrew has no TLA+ formula for Linux, so Edda needs this script.
- The pin is TLA+ `v1.8.0`. Version `v1.7.4` does not have the TLC option `-dumpTrace json`, which Edda uses to read traces.

[Unreleased]: https://github.com/AlexanderSlokov/naughtian-edda/compare/v0.1.1...HEAD
[0.1.1]: https://github.com/AlexanderSlokov/naughtian-edda/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/AlexanderSlokov/naughtian-edda/releases/tag/v0.1.0
