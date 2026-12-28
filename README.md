# naughtian-edda

Edda translates a specification in HCL into TLA+, and checks it with TLC.
You do not have to read TLA+. Edda shows each failure as steps of your HCL file.

Refer to [PROPOSAL.md](docs/explanation/PROPOSAL.md) for the design.

## Install

You must have Go and Java.

```sh
make install
```

This command installs `edda` into `$(go env GOPATH)/bin` and TLC into `~/.cache/edda/`.
Make sure that `$(go env GOPATH)/bin` is in your `PATH`.

## Use

Write a specification, for example `counter.hcl`. The file name must be a TLA+ name: use letters, digits and `_` only.

```hcl
state {
  count = 0
}

step "Increment" {
  when  = count < 2
  after = { count = count + 1 }
}

step "Reset" {
  when  = count > 1
  after = { count = 0 }
}

invariant "the count is not more than 2" {
  check = count <= 2
}
```

| Command | Function |
|---|---|
| `edda check counter.hcl` | Do the static checks, run TLC, and show the result. |
| `edda emit counter.hcl` | Write `counter.tla` and `counter.cfg` next to `counter.hcl`. |
| `edda version` | Show the Edda version. |

If TLC finds a failure, Edda shows the steps to the failure:

```
Step 1 — Write       (log_bug.hcl:7):  buffer [] → ["msg"]
Step 2 — Acknowledge (log_bug.hcl:18): acked 0 → 1
FAILURE: "an acknowledged record is durable" (log_bug.hcl:27): acked = 1, log = []
```

`edda check` runs TLC with its default of one worker thread. Refer to [ADR-0001](docs/explanation/adr/0001-edda-keeps-tlc-behavior.md). One worker examines states in breadth-first order, so TLC always gives the same output and the shortest trace to a failure. With multiple workers (`-workers auto`), TLC does not synchronize breadth-first levels across threads. Thus, TLC can show a longer trace that changes from run to run. Trade-off: one worker uses one CPU core only. For a very large state space, run `edda emit` and start TLC directly with `-workers auto`.

### Container image

Edda provides a distroless OCI image built with Nix. The image contains `edda`, a Java 21 runtime, and the pinned `tla2tools.jar`. It has no `/bin/sh` and runs as non-root user `65532:65532`. Refer to [EIP-0001](docs/explanation/eip/0001-distroless-oci-image.md) for the design.

Build and load the image locally with Nix:

```sh
make image-load
```

Run `edda check`, `edda emit`, or `edda version` with Docker (replace `<tag>` with the loaded tag, for example `dev` or `git-<commit>`):

```sh
docker run --rm -v "$PWD:/work" -w /work ghcr.io/alexanderslokov/naughtian-edda:<tag> check counter.hcl
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" -w /work ghcr.io/alexanderslokov/naughtian-edda:<tag> emit counter.hcl
docker run --rm ghcr.io/alexanderslokov/naughtian-edda:<tag> version
```

Use `--user "$(id -u):$(id -g)"` when you run `edda emit`, or when the mounted directory does not allow read access for user `65532`.

## Rules for a correct specification

- Each invariant must be true in all states.
- In each state, one or more steps must be able to occur. If no step can occur, TLC shows a deadlock.
- The number of states must be finite. Use `constraint` to set a limit, for example `check = length(log) <= 3`.
- If a `step` occurs 0 times across all examined states, `edda check` prints a `WARNING:` line. Check its `when` condition and `constraint`.

## Vocabulary

Edda accepts only these words. Each word has one TLA+ equivalent.

### Blocks

| Word | Meaning | TLA+ |
|---|---|---|
| `const { name = v }` | Constant values that do not change. Use one `const` block only. | `name == v` |
| `state { x = v }` | The variables and their initial values. Use one `state` block only. | `VARIABLES x`, `Init` |
| `step "X" { ... }` | One event that the system can do. | `X == ...`, part of `Next` |
| `for_each = S` | Inside a `step`, the step exists for each element of the set `S`. Use `each` for that element. | `\E each \in S : ...` |
| `when = e` | The step can occur only if `e` is true before the step. | `/\ e` |
| `after = { x = e }` | The value of `x` after the step. Names on the right side refer to the values before the step. | `/\ x' = e` |
| `after = { m[k] = e }` | The value of map `m` at key `k` after the step. | `/\ m' = [m EXCEPT ![k] = e]` |
| `invariant "sentence" { check = e }` | A rule that must be true in all states. The name is a sentence. | `INVARIANT` |
| `constraint { check = e }` | A limit on the states that TLC examines. Use one `constraint` block only. | `CONSTRAINT` |

### Values, operators and functions

| Word | Meaning | TLA+ | Example |
|---|---|---|---|
| `0`, `1`, ... | A number that is not negative. | `0`, `1`, ... | `acked = 0` |
| `true`, `false` | Boolean values. | `TRUE`, `FALSE` | `halted = false` |
| `"text"` | A string. It cannot contain `"` or `\`. | `"text"` | `"msg"` |
| `[a, b]` | A sequence. | `<<a, b>>` | `log = []` |
| `set(a, b)` | A finite set. | `{a, b}` | `set("node1", "node2")` |
| `{ for n in S : n => e }` | A map from each element `n` of `S` to `e`. | `[n \in S \|-> e]` | `{ for n in nodes : n => "idle" }` |
| `{ a = v, b = w }` | A map with fixed keys. | `[a \|-> v, b \|-> w]` | `{ node1 = 0, node2 = 0 }` |
| `m[k]` | The value of map `m` at key `k`. | `m[k]` | `phase[each]` |
| `( )` | Parentheses. | `( )` | `(acked + 1) <= 3` |
| `+` | The sum of two numbers. | `+` | `acked + 1` |
| `<` | The left number is less than the right number. | `<` | `count < 2` |
| `>` | The left number is more than the right number. | `>` | `length(log) > acked` |
| `<=` | The left number is not more than the right number. | `<=` | `acked <= length(log)` |
| `>=` | The left number is not less than the right number. | `>=` | `length(log) >= acked` |
| `==` | Both values are equal. | `=` | `phase[each] == "idle"` |
| `!=` | The two values are not equal. | `#` | `phase[n] != "idle"` |
| `&&` | Both conditions are true. | `/\` | `a && b` |
| `\|\|` | One or both conditions are true. | `\/` | `a \|\| b` |
| `!` | The condition is not true. | `~` | `!halted[each]` |
| `all([for n in S : e])` | The condition `e` is true for all elements `n` of `S`. | `\A n \in S : e` | `all([for n in nodes : ok[n]])` |
| `any([for n in S : e])` | The condition `e` is true for one or more elements `n` of `S`. | `\E n \in S : e` | `any([for n in nodes : n == leader])` |
| `length(s)` | The number of elements in the sequence `s`. | `Len(s)` | `length(log)` |
| `append(s, v)` | The sequence `s` with `v` added at the end. | `Append(s, v)` | `append(buffer, "msg")` |
| `concat(a, b)` | The sequence `a` followed by the sequence `b`. | `a \o b` | `concat(log, buffer)` |

## Development

| Command | Function |
|---|---|
| `make build` | Build `edda` into `bin/`. |
| `make test` | Run the tests. The TLC test runs only if TLC is installed. |
| `make image` | Build the distroless OCI image archive (`./result`) with Nix. |
| `make image-load` | Build and load the distroless OCI image into Docker. |
| `make image-test` | Load the image and run the distroless smoke tests. |
