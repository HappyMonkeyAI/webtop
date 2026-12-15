#!/usr/bin/env bash
# Build webtop inside a Fedora toolbox, then install the host binaries.
#
# The core server stays CGO_ENABLED=0. The Linux tray needs cgo plus the GTK3
# and Ayatana AppIndicator development headers, which live only in the
# container; the resulting binary runs on the host and uses the host session
# bus and X11 display. Nothing is installed with root on the host.
set -euo pipefail

root=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$root"

toolbox_name=${WEBTOP_TOOLBOX:-webtop-build}
toolbox_image=${WEBTOP_TOOLBOX_IMAGE:-registry.fedoraproject.org/fedora-toolbox:41}
bindir=${WEBTOP_BINDIR:-$HOME/.local/bin}
outdir=${WEBTOP_BUILD_DIR:-$HOME/.cache/webtop-build}
version=${WEBTOP_VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
gotoolchain=${WEBTOP_GOTOOLCHAIN:-go1.27.5}

command -v toolbox >/dev/null || { echo "toolbox is required" >&2; exit 1; }
command -v podman >/dev/null || { echo "podman is required" >&2; exit 1; }

if ! podman container exists "$toolbox_name"; then
	echo "creating toolbox $toolbox_name from $toolbox_image"
	toolbox create --image "$toolbox_image" "$toolbox_name"
fi

# Start the container if it is stopped, then make the build dependencies
# idempotent. dnf runs as root *inside the container*, never on the host.
toolbox run -c "$toolbox_name" -- true
podman exec -u root "$toolbox_name" \
	dnf -y install golang gtk3-devel libayatana-appindicator-gtk3-devel >/dev/null

mkdir -p "$outdir" "$bindir"
rm -f "$outdir/webtop" "$outdir/webtop-tray" "$outdir/webtop.exe" "$outdir/webtop-tray.exe" "$outdir/webtop-darwin"

goenv=(env GOSUMDB=sum.golang.org GOTOOLCHAIN="$gotoolchain" GOMAXPROCS=2)
ldflags="-s -w -X main.version=$version"

echo "building core (CGO_ENABLED=0) in $toolbox_name"
toolbox run -c "$toolbox_name" -- "${goenv[@]}" CGO_ENABLED=0 \
	/usr/bin/go build -p=2 -trimpath -ldflags "$ldflags" -o "$outdir/webtop" ./cmd/webtop

echo "building Linux tray (cgo + GTK/AppIndicator) in $toolbox_name"
toolbox run -c "$toolbox_name" -- "${goenv[@]}" CGO_ENABLED=1 \
	/usr/bin/go build -p=2 -trimpath -ldflags "$ldflags" -o "$outdir/webtop-tray" ./cmd/webtop-tray

echo "cross-build sanity checks"
toolbox run -c "$toolbox_name" -- "${goenv[@]}" CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
	/usr/bin/go build -p=2 -trimpath -ldflags "$ldflags" -o "$outdir/webtop.exe" ./cmd/webtop
toolbox run -c "$toolbox_name" -- "${goenv[@]}" CGO_ENABLED=0 GOOS=windows GOARCH=amd64 \
	/usr/bin/go build -p=2 -trimpath -ldflags "$ldflags" -o "$outdir/webtop-tray.exe" ./cmd/webtop-tray
toolbox run -c "$toolbox_name" -- "${goenv[@]}" CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 \
	/usr/bin/go build -p=2 -trimpath -ldflags "$ldflags" -o "$outdir/webtop-darwin" ./cmd/webtop

install -m 0755 "$outdir/webtop" "$bindir/webtop"
install -m 0755 "$outdir/webtop-tray" "$bindir/webtop-tray"

echo
echo "version: $version"
sha256sum "$bindir/webtop" "$bindir/webtop-tray" "$outdir/webtop.exe" "$outdir/webtop-tray.exe" "$outdir/webtop-darwin"
if systemctl --user is-active --quiet webtop; then
	echo "webtop.service is active; run: systemctl --user restart webtop"
fi
