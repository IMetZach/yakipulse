#!/usr/bin/env bash
# Copyright (c) 2026 Zach
# SPDX-License-Identifier: MIT
#
# Build YakiPulse packages: static CGO_ENABLED=0 binaries, .deb, RPM, and
# Homebrew tarballs plus a formula. VERSION, when set, is the stamp and
# package version (leading "v" is stripped). Otherwise the VERSION file is
# used. Tagged releases pass VERSION from the git tag.
# Usage:
#   scripts/package.sh dist|deb|rpm|homebrew|all|dry-run

set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

MODE="${1:-all}"

resolve_version() {
	local raw
	if [ -n "${VERSION:-}" ]; then
		raw="$VERSION"
	else
		raw="$(cat VERSION)"
	fi
	raw="$(printf '%s' "$raw" | tr -d '[:space:]')"
	raw="${raw#v}"
	if [ -z "$raw" ]; then
		echo "VERSION is empty" >&2
		exit 1
	fi
	case "$raw" in
		*[!A-Za-z0-9._~+-]*)
			echo "invalid VERSION: $raw" >&2
			exit 1
			;;
	esac
	printf '%s' "$raw"
}

VERSION="$(resolve_version)"
DEB_VERSION="${VERSION//-/\~}"
COMMIT="$(git rev-parse --short=12 HEAD 2>/dev/null || echo unknown)"
DATE="$(date -u +%Y-%m-%d)"
MODULE="github.com/IMetZach/yakipulse"
LDFLAGS="-s -w -X ${MODULE}/internal/version.stamped=${VERSION} -X ${MODULE}/internal/version.commit=${COMMIT} -X ${MODULE}/internal/version.date=${DATE}"

export CGO_ENABLED=0
export GOTOOLCHAIN=local

DIST="$ROOT/dist"
STAGE="$DIST/stage"

sha256_file() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1" | awk '{print $1}'
	else
		shasum -a 256 "$1" | awk '{print $1}'
	fi
}

need() {
	command -v "$1" >/dev/null 2>&1 || {
		echo "missing tool: $1" >&2
		exit 1
	}
}

build_bin() {
	local goos="$1" goarch="$2" goarm="${3:-}" out="$4"
	mkdir -p "$(dirname "$out")"
	if [ -n "$goarm" ]; then
		GOOS="$goos" GOARCH="$goarch" GOARM="$goarm" \
			go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/yakipulse
	else
		GOOS="$goos" GOARCH="$goarch" \
			go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/yakipulse
	fi
}

native_bin() {
	local out="$DIST/yakipulse-native"
	mkdir -p "$DIST"
	go build -trimpath -ldflags "$LDFLAGS" -o "$out" ./cmd/yakipulse
	printf '%s\n' "$out"
}

stage_unix() {
	local bin="$1" root="$2"
	local native
	native="$(native_bin)"
	rm -rf "$root"
	mkdir -p \
		"$root/usr/bin" \
		"$root/usr/share/man/man1" \
		"$root/usr/share/bash-completion/completions" \
		"$root/usr/share/zsh/site-functions" \
		"$root/usr/share/fish/vendor_completions.d" \
		"$root/usr/share/doc/yakipulse" \
		"$root/usr/share/licenses/yakipulse"
	install -m 0755 "$bin" "$root/usr/bin/yakipulse"
	install -m 0644 docs/yakipulse.1 "$root/usr/share/man/man1/yakipulse.1"
	"$native" completion bash > "$root/usr/share/bash-completion/completions/yakipulse"
	"$native" completion zsh > "$root/usr/share/zsh/site-functions/_yakipulse"
	"$native" completion fish > "$root/usr/share/fish/vendor_completions.d/yakipulse.fish"
	install -m 0644 LICENSE README.md CHANGELOG.md "$root/usr/share/doc/yakipulse/"
	install -m 0644 LICENSE "$root/usr/share/licenses/yakipulse/LICENSE"
}

build_deb() {
	local debarch="$1" goarch="$2" goarm="${3:-}"
	need dpkg-deb
	local bin="$DIST/bin/yakipulse-linux-${goarch}${goarm:+v$goarm}"
	build_bin linux "$goarch" "$goarm" "$bin"
	local root="$STAGE/deb-${debarch}"
	stage_unix "$bin" "$root"
	mkdir -p "$root/DEBIAN"
	cat > "$root/DEBIAN/control" <<EOF
Package: yakipulse
Version: ${DEB_VERSION}
Section: utils
Priority: optional
Architecture: ${debarch}
Maintainer: Zach <yakipulse@localhost>
Homepage: https://github.com/IMetZach/yakipulse
Description: Terminal ROM sorter and auditor
 YakiPulse matches DATs, applies 1G1R and region preferences, and audits
 ROM headers without silently rewriting them. Part of the NuriNet suite.
 License: MIT
EOF
	local out="$DIST/yakipulse_${DEB_VERSION}_${debarch}.deb"
	dpkg-deb --build --root-owner-group "$root" "$out"
	echo "deb $out"
}

build_rpm() {
	need rpmbuild
	local bin="$DIST/bin/yakipulse-linux-amd64"
	build_bin linux amd64 "" "$bin"
	local root="$STAGE/rpm-x86_64"
	stage_unix "$bin" "$root"
	local top="$STAGE/rpmbuild"
	rm -rf "$top"
	mkdir -p "$top"/{BUILD,RPMS,SOURCES,SPECS,SRPMS}
	local spec="$top/SPECS/yakipulse.spec"
	cat > "$spec" <<EOF
Name:           yakipulse
Version:        ${DEB_VERSION}
Release:        1
Summary:        Terminal ROM sorter and auditor
License:        MIT
URL:            https://github.com/IMetZach/yakipulse
BuildArch:      x86_64
AutoReqProv:    no

%description
YakiPulse is a terminal ROM sorter and auditor for emulators. Part of the
NuriNet suite. The binary is static (CGO_ENABLED=0).

%install
rm -rf %{buildroot}
mkdir -p %{buildroot}
cp -a ${root}/usr %{buildroot}/

%files
%license /usr/share/licenses/yakipulse/LICENSE
%doc /usr/share/doc/yakipulse/README.md
%doc /usr/share/doc/yakipulse/CHANGELOG.md
/usr/bin/yakipulse
/usr/share/man/man1/yakipulse.1*
/usr/share/bash-completion/completions/yakipulse
/usr/share/zsh/site-functions/_yakipulse
/usr/share/fish/vendor_completions.d/yakipulse.fish
/usr/share/doc/yakipulse/LICENSE

%changelog
* Tue Dec 22 2026 Zach <yakipulse@localhost> - ${DEB_VERSION}-1
- Packaging phase static binary
EOF
	rpmbuild --define "_topdir $top" --define "_build_id_links none" -bb "$spec"
	local built
	built="$(find "$top/RPMS" -name 'yakipulse-*.rpm' | head -n 1)"
	local out="$DIST/yakipulse-${DEB_VERSION}-1.x86_64.rpm"
	cp "$built" "$out"
	echo "rpm $out"
}

build_homebrew() {
	local arch="$1"
	local bin="$DIST/bin/yakipulse-darwin-${arch}"
	build_bin darwin "$arch" "" "$bin"
	local root="$STAGE/brew-${arch}"
	rm -rf "$root"
	mkdir -p "$root/bin" "$root/share/man/man1" \
		"$root/share/bash-completion/completions" \
		"$root/share/zsh/site-functions" \
		"$root/share/fish/vendor_completions.d"
	local native
	native="$(native_bin)"
	install -m 0755 "$bin" "$root/bin/yakipulse"
	install -m 0644 docs/yakipulse.1 "$root/share/man/man1/yakipulse.1"
	"$native" completion bash > "$root/share/bash-completion/completions/yakipulse"
	"$native" completion zsh > "$root/share/zsh/site-functions/_yakipulse"
	"$native" completion fish > "$root/share/fish/vendor_completions.d/yakipulse.fish"
	install -m 0644 LICENSE README.md "$root/"
	local tar="$DIST/yakipulse-${VERSION}-darwin-${arch}.tar.gz"
	tar -C "$root" -czf "$tar" .
	echo "brew $tar"
}

write_formula() {
	local formula="$DIST/yakipulse.rb"
	local arm sha_arm amd sha_amd
	arm="$DIST/yakipulse-${VERSION}-darwin-arm64.tar.gz"
	amd="$DIST/yakipulse-${VERSION}-darwin-amd64.tar.gz"
	sha_arm="$(sha256_file "$arm")"
	sha_amd="$(sha256_file "$amd")"
	local sum
	for sum in "$sha_arm" "$sha_amd"; do
		if ! [[ "$sum" =~ ^[0-9a-f]{64}$ ]]; then
			echo "invalid sha256: $sum" >&2
			exit 1
		fi
	done
	local url_arm url_amd tag
	if [ -n "${GITHUB_REF_NAME:-}" ] && [[ "${GITHUB_REF_NAME}" == v* ]]; then
		tag="${GITHUB_REF_NAME}"
		url_arm="https://github.com/IMetZach/yakipulse/releases/download/${tag}/yakipulse-${VERSION}-darwin-arm64.tar.gz"
		url_amd="https://github.com/IMetZach/yakipulse/releases/download/${tag}/yakipulse-${VERSION}-darwin-amd64.tar.gz"
	else
		url_arm="file://${arm}"
		url_amd="file://${amd}"
	fi
	local url
	for url in "$url_arm" "$url_amd"; do
		case "$url" in
			https://github.com/IMetZach/yakipulse/releases/download/v*/yakipulse-"${VERSION}"-darwin-*.tar.gz) ;;
			file:///*) ;;
			*)
				echo "invalid formula url: $url" >&2
				exit 1
				;;
		esac
	done
	cat > "$formula" <<EOF
# Copyright (c) 2026 Zach
# SPDX-License-Identifier: MIT
# typed: false
# frozen_string_literal: true
class Yakipulse < Formula
  desc "Terminal ROM sorter and auditor"
  homepage "https://github.com/IMetZach/yakipulse"
  version "${VERSION}"
  license "MIT"

  on_macos do
    on_arm do
      url "${url_arm}"
      sha256 "${sha_arm}"
    end
    on_intel do
      url "${url_amd}"
      sha256 "${sha_amd}"
    end
  end

  def install
    bin.install "bin/yakipulse"
    man1.install "share/man/man1/yakipulse.1"
    bash_completion.install "share/bash-completion/completions/yakipulse"
    zsh_completion.install "share/zsh/site-functions/_yakipulse"
    fish_completion.install "share/fish/vendor_completions.d/yakipulse.fish"
  end

  test do
    output = shell_output("#{bin}/yakipulse --version")
    assert_match "YakiPulse", output
    assert_match "MIT", output
  end
end
EOF
	echo "formula $formula"
}

do_dist() {
	mkdir -p "$DIST/bin"
	build_bin darwin arm64 "" "$DIST/bin/yakipulse-darwin-arm64"
	build_bin darwin amd64 "" "$DIST/bin/yakipulse-darwin-amd64"
	build_bin linux amd64 "" "$DIST/bin/yakipulse-linux-amd64"
	build_bin linux arm64 "" "$DIST/bin/yakipulse-linux-arm64"
	build_bin linux arm 6 "$DIST/bin/yakipulse-linux-armv6"
	local f
	for f in "$DIST/bin"/yakipulse-*; do
		file "$f" || true
	done
}

do_deb() {
	mkdir -p "$DIST/bin"
	build_deb amd64 amd64
	build_deb arm64 arm64
	build_deb armhf arm 6
}

do_rpm() {
	mkdir -p "$DIST/bin"
	build_rpm
}

do_homebrew() {
	mkdir -p "$DIST/bin"
	build_homebrew arm64
	build_homebrew amd64
	write_formula
}

verify() {
	local native
	native="$(native_bin)"
	"$native" --version | grep -F "YakiPulse"
	"$native" --version | grep -F "MIT"
	"$native" --version | grep -F "$VERSION"
	"$native" --version | grep -F "commit "
	"$native" --version | grep -F "built "

	local deb rpm
	for deb in "$DIST"/yakipulse_*.deb; do
		[ -f "$deb" ] || continue
		case "$deb" in
			*"_${DEB_VERSION}_"*) ;;
			*)
				echo "deb filename does not carry ${DEB_VERSION}: $deb" >&2
				exit 1
				;;
		esac
		dpkg-deb -I "$deb" | grep -F "Package: yakipulse"
		dpkg-deb -I "$deb" | grep -F "Version: ${DEB_VERSION}"
		dpkg-deb -I "$deb" | grep -F "MIT" || dpkg-deb -c "$deb" | grep -F LICENSE
		dpkg-deb -c "$deb" | grep -F "./usr/bin/yakipulse"
		dpkg-deb -c "$deb" | grep -F "yakipulse.1"
		echo "verified $deb"
	done
	for rpm in "$DIST"/yakipulse-*.rpm; do
		[ -f "$rpm" ] || continue
		case "$rpm" in
			*"yakipulse-${DEB_VERSION}-"*) ;;
			*)
				echo "rpm filename does not carry ${DEB_VERSION}: $rpm" >&2
				exit 1
				;;
		esac
		rpm -qip "$rpm" | grep -F "Name        : yakipulse"
		rpm -qip "$rpm" | grep -F "Version     : ${DEB_VERSION}"
		rpm -qip "$rpm" | grep -F "License     : MIT"
		rpm -qlp "$rpm" | grep -F "/usr/bin/yakipulse"
		echo "verified $rpm"
	done
	if [ -f "$DIST/yakipulse.rb" ]; then
		grep -F "license \"MIT\"" "$DIST/yakipulse.rb"
		grep -F "version \"${VERSION}\"" "$DIST/yakipulse.rb"
		grep -F "yakipulse-${VERSION}-darwin-arm64.tar.gz" "$DIST/yakipulse.rb"
		grep -F "yakipulse-${VERSION}-darwin-amd64.tar.gz" "$DIST/yakipulse.rb"
		grep -Eq 'sha256 "[0-9a-f]{64}"' "$DIST/yakipulse.rb"
		if grep -Eq 'version "v' "$DIST/yakipulse.rb"; then
			echo "formula version must not keep a leading v" >&2
			exit 1
		fi
		echo "verified $DIST/yakipulse.rb"
	fi
	# Static binaries: no PT_INTERP on Linux builds when file(1) is available.
	if command -v file >/dev/null 2>&1 && [ -f "$DIST/bin/yakipulse-linux-amd64" ]; then
		file "$DIST/bin/yakipulse-linux-amd64" | grep -Eiq 'statically linked|static-pie'
	fi
}

case "$MODE" in
	dist) do_dist ;;
	deb) do_deb ;;
	rpm) do_rpm ;;
	homebrew) do_homebrew ;;
	all)
		do_dist
		do_deb
		do_rpm
		do_homebrew
		;;
	dry-run)
		do_dist
		do_deb
		do_rpm
		do_homebrew
		verify
		;;
	*)
		echo "usage: $0 dist|deb|rpm|homebrew|all|dry-run" >&2
		exit 2
		;;
esac
