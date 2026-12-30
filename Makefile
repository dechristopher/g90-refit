# What one does most often. The programs behind it say more: go run ./cmd/g90fw, and go run ./cmd/docs

PACKAGES ?= 3
AT_ONCE  ?= 6
g90fw    := go run ./cmd/g90fw
docs     := go run ./cmd/docs
only      = $(if $(filter command line,$(origin T)),./tests/$(T),./...)

help:
	@echo "make build           both units into build/, to try them"
	@echo "make test            all tests"
	@echo "make test T=menu     only those in tests/menu"
	@echo "make serve           the page of the flasher on this computer. R=FILE.json: with this release"
	@echo "make docs            the maps of the memory, and the table of the patches"
	@echo "make sizes           docs/sizes.md, from the versions in build/"
	@echo "make pictures        the pictures and films of the firmware, in docs/images and web/films"
	@echo "make release         a release of the last commit: docs/releasing.md"

build:
	$(g90fw) build main
	$(g90fw) build head

# A test program has up to 900 MB. So many of them run together, and each does so many tests at once.
test:
	go vet $(only)
	go test -p $(PACKAGES) -parallel $(AT_ONCE) -timeout 30m $(only)

serve:
	$(g90fw) serve $(R)

docs:
	$(docs) maps

sizes:
	$(g90fw) sizes > build/sizes.md
	mv build/sizes.md docs/sizes.md

pictures:
	$(docs) pictures
	$(docs) films

release:
	$(g90fw) release

.PHONY: help build test serve docs sizes pictures release
