# What one does most often. The programs behind it say more: go run ./cmd/g90fw, and go run ./cmd/docs

DO       ?= build
PACKAGES ?= 3
AT_ONCE  ?= 6
g90fw    := go run ./cmd/g90fw
docs     := go run ./cmd/docs
only      = $(if $(filter command line,$(origin T)),./tests/$(T),$(if $(PART),$(part),./...))
# PART=2/3 is each third package, beginning with the second: GitHub runs all parts at the same time.
part      = $(shell go list -f '{{if or .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}' ./... | awk 'NF && ++n % $(lastword $(subst /, ,$(PART))) == $(firstword $(subst /, ,$(PART))) % $(lastword $(subst /, ,$(PART)))')

help:
	@echo "make build           both units into build/ and onto the page of the flasher, to try them"
	@echo "make test            all tests"
	@echo "make test T=menu     only those in tests/menu"
	@echo "make check           what can be tested without Xiegu's firmware and the key. GitHub does the same"
	@echo "make serve           the page of the flasher on this computer. R=FILE.json: with this release"
	@echo "make docs            the maps of the memory, the table of the patches, and the guide on the site"
	@echo "make sizes           docs/sizes.md, from the versions in build/"
	@echo "make pictures        the pictures, films and charts of the firmware, in docs/images and web"
	@echo "make release         a release of the last commit: docs/releasing.md"
	@echo "make container       both units, built in a container that has all that is needed"
	@echo "make container DO=test   all tests there. DO='test T=menu' works, too"

# Both get the same number for the Version page.
build: digits := $(shell od -An -N3 -tx1 /dev/urandom)
build: id = $(word 1,$(digits))$(word 2,$(digits))$(word 3,$(digits))
build:
	$(g90fw) build -id $(id) main
	$(g90fw) build -id $(id) head
	$(g90fw) offer

# A test program has up to 450 MB. So many of them run together, and each does so many tests at once.
test:
	go vet $(only)
	go test -p $(PACKAGES) -parallel $(AT_ONCE) -timeout 30m $(only)

check:
	@test -z "$$(gofmt -l cmd internal tests)" || { gofmt -d cmd internal tests; echo "This puts it right: gofmt -w cmd internal tests"; exit 1; }
	go mod tidy -diff
	go vet ./...
	G90_WITHOUT_STOCK=1 go test -p $(PACKAGES) -parallel $(AT_ONCE) -timeout 10m ./...

serve:
	$(g90fw) serve $(R)

docs:
	$(docs) maps

sizes:
	$(g90fw) sizes > build/sizes.md
	mv build/sizes.md docs/sizes.md

# One of the pictures is made from a film.
pictures:
	$(docs) films
	$(docs) pictures

release:
	$(g90fw) release

# The container may read the project, but only write to build/, to the firmware of the page, and to the volume that keeps what has been compiled.
container:
	mkdir -p build web/firmware
	docker build -t g90-refit - < Dockerfile
	docker run --rm --init --memory 4g -u "$$(id -u):$$(id -g)" -v "$(CURDIR)":/refit:ro -v "$(CURDIR)/build":/refit/build -v "$(CURDIR)/web/firmware":/refit/web/firmware -v g90-refit:/home/refit g90-refit make $(DO)

.PHONY: help build test check serve docs sizes pictures release container
