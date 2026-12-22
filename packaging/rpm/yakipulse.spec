# Copyright (c) 2026 Zach
# SPDX-License-Identifier: MIT

Name:           yakipulse
Version:        %{yakipulse_version}
Release:        1%{?dist}
Summary:        Terminal ROM sorter and auditor
License:        MIT
URL:            https://github.com/IMetZach/yakipulse
Source0:        %{name}-%{version}.tar.gz
BuildRequires:  golang
Requires:       glibc

# The published RPM is a static CGO_ENABLED=0 binary. Distro builds that
# compile from source must set GOTOOLCHAIN=local.

%description
YakiPulse is a terminal ROM sorter and auditor for emulators. It matches
DATs, applies 1G1R and region preferences, and audits ROM headers without
silently rewriting them. Part of the NuriNet suite.

%prep
%setup -q

%build
export GOTOOLCHAIN=local
export CGO_ENABLED=0
make build

%install
rm -rf %{buildroot}
make install DESTDIR=%{buildroot} PREFIX=%{_prefix}

%files
%license LICENSE
%doc README.md CHANGELOG.md
%{_bindir}/yakipulse
%{_mandir}/man1/yakipulse.1*
%{_datadir}/bash-completion/completions/yakipulse
%{_datadir}/zsh/site-functions/_yakipulse
%{_datadir}/fish/vendor_completions.d/yakipulse.fish

%changelog
* Tue Dec 22 2026 Zach <yakipulse@localhost> - %{yakipulse_version}-1
- Packaging phase: static binary, man page, and shell completions.
