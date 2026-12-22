# Copyright (c) 2026 Zach
# SPDX-License-Identifier: MIT

APP := yakipulse
MODULE := github.com/IMetZach/yakipulse
# Command-line or environment VERSION wins (tagged releases pass the git tag
# without a leading v). Otherwise the VERSION file is the development stamp.
VERSION ?= $(shell cat VERSION)
export VERSION
COMMIT := $(shell git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)
DATE := $(shell date -u +%Y-%m-%d)
LDFLAGS := -s -w \
	-X $(MODULE)/internal/version.stamped=$(VERSION) \
	-X $(MODULE)/internal/version.commit=$(COMMIT) \
	-X $(MODULE)/internal/version.date=$(DATE)
CMD := ./cmd/yakipulse
PREFIX ?= /usr
DESTDIR ?=
BINDIR := $(DESTDIR)$(PREFIX)/bin
MANDIR := $(DESTDIR)$(PREFIX)/share/man/man1
BASHDIR := $(DESTDIR)$(PREFIX)/share/bash-completion/completions
ZSHDIR := $(DESTDIR)$(PREFIX)/share/zsh/site-functions
FISHDIR := $(DESTDIR)$(PREFIX)/share/fish/vendor_completions.d

export CGO_ENABLED := 0
export GOTOOLCHAIN := local

.PHONY: build install test vet tidy clean dist deb rpm homebrew packages package-dry-run

build:
	mkdir -p bin
	go build -trimpath -ldflags "$(LDFLAGS)" -o bin/$(APP) $(CMD)

install: build
	install -d $(BINDIR) $(MANDIR) $(BASHDIR) $(ZSHDIR) $(FISHDIR)
	install -m 0755 bin/$(APP) $(BINDIR)/$(APP)
	install -m 0644 docs/yakipulse.1 $(MANDIR)/yakipulse.1
	bin/$(APP) completion bash > $(BASHDIR)/yakipulse
	bin/$(APP) completion zsh > $(ZSHDIR)/_yakipulse
	bin/$(APP) completion fish > $(FISHDIR)/yakipulse.fish

test:
	go test -count=1 ./...

vet:
	go vet ./...

tidy:
	go mod tidy -diff

clean:
	rm -rf bin dist

dist: build
	./scripts/package.sh dist

deb:
	./scripts/package.sh deb

rpm:
	./scripts/package.sh rpm

homebrew:
	./scripts/package.sh homebrew

packages:
	./scripts/package.sh all

package-dry-run:
	./scripts/package.sh dry-run
