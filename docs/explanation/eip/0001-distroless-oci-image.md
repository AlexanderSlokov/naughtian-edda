# EIP-0001: Distroless OCI image with Determinate Nix

| Item | Value |
|---|---|
| Status | Draft |
| Date | 2026-12-26 |
| Freeze Date | 2027-01-02 |
| Target Version | v0.2.0 (Phase 1) |
| Author | @AlexanderSlokov |

## Context

Edda translates an HCL specification into TLA+ and runs TLC to check it.
To run `edda check`, a computer must have three items:

1. The `edda` binary.
2. A Java runtime (`java`) in `PATH`.
3. The pinned `tla2tools.jar` file (version `v1.8.0` in `scripts/tla2tools.txt`).

In Phase 1 (`v0.2.0`), `ROADMAP.md` plans a Homebrew formula for macOS and Linux workstations.
CI pipelines and containerized environments also need a reproducible, self-contained image that runs `edda check` without local Go or Java setup.

A standard Dockerfile with a base OS image (such as Debian or Alpine) adds a shell, a package manager, and mutable system packages.
Determinate Nix builds a distroless OCI image directly from exact Nixpkgs derivations with no base OS image and no Dockerfile layer drift.

## Proposal

Add a distroless OCI image alongside the Homebrew formula in Phase 1 (`v0.2.0`).

### 1. Image contents and security

Build the OCI image with `pkgs.dockerTools.buildLayeredImage` in `flake.nix`.

- **No shell or OS tools**: Do not include `/bin/sh`, coreutils, or a package manager.
- **Entrypoint**: Set `ENTRYPOINT ["/bin/edda"]` and `WORKDIR /work`.
- **Non-root user**: Set `User` to `65532:65532`.
- **Writable `/tmp`**: Create `/tmp` with mode `1777`. `edda check` creates a temporary directory with `os.MkdirTemp("", "edda-")`, and the JVM also writes temporary files there. Mode `1777` lets both `65532:65532` and host-mapped users (`--user $(id -u):$(id -g)` for `edda emit`) run without permission errors.
- **Java runtime**: Include `pkgs.temurin-jre-bin-21` from Nixpkgs (JRE only, without `javac` or JDK tools) so TLC `v1.8.0` has all required runtime modules at a smaller image size.
- **Single pin for `tla2tools.jar`**: Read `URL` and `SHA256` directly from `scripts/tla2tools.txt` in `flake.nix`. Place the jar at `/share/edda/tla2tools.jar` and set `EDDA_TLA2TOOLS=/share/edda/tla2tools.jar`.
- **Explicit binary version**: Build `edda` with `CGO_ENABLED=0` and `-ldflags "-s -w -X main.version=..."` so `edda version` reports the release version or commit hash.

### 2. Usage

Check a specification in a local directory or CI job:

```sh
docker run --rm -v "$PWD:/work" -w /work ghcr.io/alexanderslokov/naughtian-edda:v0.2.0 check spec.hcl
```

Emit `.tla` and `.cfg` files with host file ownership:

```sh
docker run --rm --user "$(id -u):$(id -g)" -v "$PWD:/work" -w /work ghcr.io/alexanderslokov/naughtian-edda:v0.2.0 emit spec.hcl
```

Show the Edda version:

```sh
docker run --rm ghcr.io/alexanderslokov/naughtian-edda:v0.2.0 version
```

### 3. Release and CI plan for `v0.2.0`

- **Registry**: Publish to `ghcr.io/alexanderslokov/naughtian-edda`.
- **Architectures**: Build and publish a multi-arch manifest for `linux/amd64` and `linux/arm64` on GitHub Actions with Determinate Nix (`DeterminateSystems/nix-installer-action`).
- **Tags**: On a release tag `vX.Y.Z`, push `:vX.Y.Z` and `:latest`.
- **OCI metadata**: Attach standard OCI labels (`org.opencontainers.image.source`, `org.opencontainers.image.title`, `org.opencontainers.image.version`).

### 4. Scope of this experimental branch

Before the freeze date (`2027-01-02`), this branch (`exp/eip-0001-distroless-nix`) validates the local proof of concept on WSL2 (`x86_64-linux`) with Determinate Nix:

1. Build the OCI archive with `nix build .#image`.
2. Load the archive with `docker load < result`.
3. Verify `edda version`, `edda check` on `internal/edda/testdata/canary.hcl`, and `edda check` on a specification with a failure.
4. Confirm that `/bin/sh` does not exist in the image and compare image size and layer layout against a standard Docker distroless build.

Do not update `ROADMAP.md` or `BACKLOG.md` until the Founder accepts this proposal after the freeze date.

### 5. Evidence from the proof of concept

1. **Upstream hash verification (`2026-12-26`)**: The first `nix build .#image` run caught a silent upstream asset change on GitHub.
   On `2026-11-24`, `scripts/tla2tools.txt` pinned `tla2tools.jar` from the TLA+ `v1.8.0` prerelease (`sha256:fdffef24...`).
   On `2026-12-24`, the TLA+ team promoted `v1.8.0` to a stable release and replaced `tla2tools.jar` at the same URL (`sha256:9b36e67c...`).
   Because `flake.nix` reads `scripts/tla2tools.txt` directly and Nix checks fixed-output hashes before the build proceeds, Nix stopped the build at once and showed the exact hash mismatch.
   A standard Dockerfile that runs `curl -fsSL` without a hash pin would accept the replaced jar silently.

2. **JRE size comparison and smoke test (`2026-12-26`)**:
   - With `pkgs.openjdk21_headless` (full JDK): OCI tarball was `452 MB` (`664 MB` content size in Docker).
   - With `pkgs.temurin-jre-bin-21` (JRE only): OCI tarball dropped to `153 MB` (`474 MB` content size in Docker).
   - Smoke tests passed on WSL2 (`x86_64-linux`): `edda version` printed the git commit tag, `edda check canary.hcl` verified 8 states with no failure, and `/bin/sh` did not exist in the image.

## Trade-offs and risks

- **CI job containers**: Because the image has no `/bin/sh`, CI platforms that require a shell inside a job container (such as GitHub Actions `container:` or GitLab CI `image:`) cannot use it as a job shell environment. Users run it through `docker run` instead.
- **Image size**: `pkgs.temurin-jre-bin-21` gives a `153 MB` compressed OCI tarball (`474 MB` content size). A custom `jlink` JRE (`pkgs.jre_minimal`) can reduce size further, but needs explicit module selection and TLC regression tests.
- **Go toolchain version**: `go.mod` pins a Go version. `flake.nix` must use a Nixpkgs revision whose Go toolchain satisfies `go.mod`.
- **Reproducibility**: `flake.lock` pins exact Nixpkgs inputs, and `scripts/tla2tools.txt` pins the exact SHA-256 of `tla2tools.jar`. Both the Homebrew path and the Nix path thus use the same TLC version (refer to `ADR-0001`).

## Open questions for the 7-day review

1. Is the `153 MB` OCI tarball (`pkgs.temurin-jre-bin-21`) small enough for CI pulls, or should `v0.2.0` cut a custom `pkgs.jre_minimal`?
2. Should GitHub Actions also run `nix flake check` on pull requests, or only build and push on release tags?
3. Should `v0.2.0` sign the OCI image with Sigstore Cosign, or defer image signatures to a later version?
