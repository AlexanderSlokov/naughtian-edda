.PHONY: build install test image image-load image-test clean

IMAGE_NAME ?= ghcr.io/alexanderslokov/naughtian-edda
IMAGE_TAG  ?= dev
IMAGE      := $(IMAGE_NAME):$(IMAGE_TAG)

# Build edda into bin/.
build:
	go build -o bin/edda ./cmd/edda

# Install edda into $(go env GOPATH)/bin and TLC into ~/.cache/edda.
install:
	go install ./cmd/edda
	scripts/fetch-tla2tools.sh

test:
	go test ./...

# Build the distroless OCI image tarball (./result) with Nix.
image:
	nix build .#image && ls -lhL result

# Load ./result into the local Docker daemon.
image-load: image
	docker load < result
	docker images $(IMAGE_NAME)

# Run smoke tests against the loaded distroless image.
image-test:
	docker run --rm $(IMAGE) version
	docker run --rm -v "$(CURDIR)/internal/edda/testdata:/work" -w /work $(IMAGE) check canary.hcl
	! docker run --rm --entrypoint /bin/sh $(IMAGE) 2>/dev/null

clean:
	rm -rf bin result
