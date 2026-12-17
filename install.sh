#!/bin/sh
# Hantra installer for macOS and Linux.
#
#   curl -fsSL https://raw.githubusercontent.com/Naqara-Dev/Hantra/main/install.sh | sh
#
# Options (after `sh -s --` when piping):
#   --server        install the headless CLI (`hantra serve`, `hantra mcp`) instead of the desktop app
#   --service       with --server on Linux: run `hantra serve` as a systemd service
#   --appimage      Linux: use the AppImage even when a .deb or .rpm would fit
#   --version TAG   install a specific release, for example v0.2.0 (default: latest)
#   --bin-dir DIR   where --server puts the binary (default: /usr/local/bin)
#
# Environment: HANTRA_VERSION and HANTRA_BIN_DIR work like the options above.
# HANTRA_APP_DIR changes where the macOS app goes (default /Applications).
# HANTRA_DOWNLOAD_BASE points at a mirror of the release files (https only).
# Every download is checked against the release's SHA256SUMS. Nothing is sent
# anywhere except the GitHub downloads themselves.

set -eu

REPO="Naqara-Dev/Hantra"

say() { printf '%s\n' "$*"; }
warn() { printf 'hantra: %s\n' "$*" >&2; }
die() { warn "$*"; exit 1; }
has() { command -v "$1" >/dev/null 2>&1; }

usage() {
	cat <<'USAGE'
Usage: install.sh [--server [--service]] [--appimage] [--version TAG] [--bin-dir DIR]

  (no option)     install the Hantra desktop app
  --server        install the headless CLI (hantra serve, hantra mcp)
  --service       with --server on Linux: run hantra serve as a systemd service
  --appimage      Linux: use the AppImage even when a .deb or .rpm would fit
  --version TAG   install a specific release, for example v0.2.0
  --bin-dir DIR   where --server puts the binary (default /usr/local/bin)
USAGE
}

# Runs a command as root, through sudo when needed.
as_root() {
	if [ "$(id -u)" -eq 0 ]; then
		"$@"
	elif has sudo; then
		sudo "$@"
	else
		die "this step needs root and sudo is not installed: $*"
	fi
}

# A download counts only when the file is there: curl 8.14 (macOS) exits 0
# on a 404 when --retry is set, so its exit status alone can't be trusted.
fetch() { # url dest
	rm -f "$2"
	if has curl; then
		curl -fsSL --proto '=https' --tlsv1.2 --retry 3 -o "$2" "$1" || return 1
	elif has wget; then
		wget -q --https-only -O "$2" "$1" || return 1
	else
		die "curl or wget is required"
	fi
	[ -s "$2" ]
}

sha256() {
	if has sha256sum; then
		sha256sum "$1" | cut -d' ' -f1
	elif has shasum; then
		shasum -a 256 "$1" | cut -d' ' -f1
	else
		die "sha256sum or shasum is required to verify the download"
	fi
}

# Downloads one release asset into $TMP and verifies its checksum.
download() { # asset
	say "Downloading $1"
	fetch "$BASE/$1" "$TMP/$1" || die "could not download $BASE/$1"
	want=$(awk -v f="$1" '$2 == f || $2 == "*"f { print $1 }' "$TMP/SHA256SUMS")
	[ -n "$want" ] || die "$1 is not listed in SHA256SUMS"
	got=$(sha256 "$TMP/$1")
	[ "$want" = "$got" ] || die "checksum mismatch for $1 (expected $want, got $got)"
}

detect_arch() {
	case "$(uname -m)" in
	x86_64 | amd64) echo amd64 ;;
	aarch64 | arm64) echo arm64 ;;
	*) die "unsupported CPU: $(uname -m). Hantra ships for x86_64 and arm64." ;;
	esac
}

# Puts the hantra command on PATH, pointing at the given binary.
link_cli() { # target
	for dir in /usr/local/bin "$HOME/.local/bin"; do
		# Never replace a real file someone else put there.
		if [ -e "$dir/hantra" ] && [ ! -L "$dir/hantra" ]; then
			continue
		fi
		if [ -d "$dir" ] && [ -w "$dir" ]; then
			ln -sf "$1" "$dir/hantra"
			say "Linked $dir/hantra"
			return 0
		fi
	done
	mkdir -p "$HOME/.local/bin"
	ln -sf "$1" "$HOME/.local/bin/hantra"
	say "Linked $HOME/.local/bin/hantra (add it to PATH if the hantra command is not found)"
}

install_macos_app() {
	download Hantra-macos-universal.dmg
	mnt="$TMP/mnt"
	mkdir -p "$mnt"
	hdiutil attach -nobrowse -readonly -mountpoint "$mnt" "$TMP/Hantra-macos-universal.dmg" >/dev/null
	dest=${HANTRA_APP_DIR:-/Applications}
	[ -w "$dest" ] || dest="$HOME/Applications"
	mkdir -p "$dest"
	rm -rf "$dest/Hantra.app"
	cp -R "$mnt/Hantra.app" "$dest/"
	hdiutil detach "$mnt" -quiet || true
	say "Installed $dest/Hantra.app"
	link_cli "$dest/Hantra.app/Contents/MacOS/hantra"
	say ""
	say "Open Hantra from Launchpad or Spotlight. Docker Desktop or OrbStack is needed to build."
}

# True when apt can install the WebKitGTK 6.0 runtime the .deb depends on.
apt_has_webkit6() {
	has apt-cache && apt-cache policy libwebkitgtk-6.0-4 2>/dev/null | grep -q 'Candidate: [0-9]'
}

dnf_has_webkit6() {
	if has dnf; then
		dnf -q list --available webkitgtk6.0 >/dev/null 2>&1 || rpm -q webkitgtk6.0 >/dev/null 2>&1
	else
		return 1
	fi
}

install_linux_app() {
	arch=$(detect_arch)
	if [ "$FORCE_APPIMAGE" = 0 ] && has apt-get && has dpkg && apt_has_webkit6; then
		download "hantra-linux-$arch.deb"
		as_root apt-get install -y "$TMP/hantra-linux-$arch.deb"
		say "Installed /usr/bin/hantra"
	elif [ "$FORCE_APPIMAGE" = 0 ] && has rpm && dnf_has_webkit6; then
		download "hantra-linux-$arch.rpm"
		as_root dnf install -y "$TMP/hantra-linux-$arch.rpm"
		say "Installed /usr/bin/hantra"
	else
		download "Hantra-linux-$arch.AppImage"
		apps="$HOME/.local/share/hantra"
		mkdir -p "$apps" "$HOME/.local/share/applications"
		install -m 0755 "$TMP/Hantra-linux-$arch.AppImage" "$apps/Hantra.AppImage"
		cat >"$HOME/.local/share/applications/hantra.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Hantra
Comment=Deploy web apps to your own server
Exec=$apps/Hantra.AppImage
Icon=hantra
Categories=Development;
Terminal=false
EOF
		link_cli "$apps/Hantra.AppImage"
		say "Installed $apps/Hantra.AppImage"
		if ! ldconfig -p 2>/dev/null | grep -q libfuse.so.2; then
			say "If it does not start, install FUSE 2 (Ubuntu: sudo apt install libfuse2t64) or run it with --appimage-extract-and-run."
		fi
	fi
	say ""
	say "Open Hantra from your app menu. Docker Engine or Docker Desktop is needed to build."
}

install_server() {
	os=$1
	arch=$(detect_arch)
	asset="hantra-server-$os-$arch.tar.gz"
	download "$asset"
	tar -xzf "$TMP/$asset" -C "$TMP"
	bin_dir=${HANTRA_BIN_DIR:-/usr/local/bin}
	if [ -w "$bin_dir" ] || { [ ! -e "$bin_dir" ] && mkdir -p "$bin_dir" 2>/dev/null; }; then
		install -m 0755 "$TMP/hantra" "$bin_dir/hantra"
	else
		as_root mkdir -p "$bin_dir"
		as_root install -m 0755 "$TMP/hantra" "$bin_dir/hantra"
	fi
	say "Installed $bin_dir/hantra"
	if [ "$SERVICE" = 1 ]; then
		install_service "$bin_dir/hantra"
	else
		say ""
		say "Start the web portal with: hantra serve"
	fi
}

install_service() { # binary
	[ "$OS" = linux ] || die "--service is only available on Linux (systemd)"
	has systemctl || die "--service needs systemd"
	user=${SUDO_USER:-$(id -un)}
	[ "$user" != root ] || warn "the service will run as root. Consider installing as a normal user in the docker group."
	unit="$TMP/hantra.service"
	cat >"$unit" <<EOF
[Unit]
Description=Hantra web portal
After=network-online.target docker.service
Wants=network-online.target

[Service]
User=$user
ExecStart=$1 serve
Restart=on-failure
RestartSec=5
NoNewPrivileges=true
PrivateTmp=true

[Install]
WantedBy=multi-user.target
EOF
	as_root install -m 0644 "$unit" /etc/systemd/system/hantra.service
	as_root systemctl daemon-reload
	as_root systemctl enable --now hantra.service
	say "Started hantra.service as $user"
	say "Follow it with: journalctl -u hantra -f"
	say "Change its options with: sudo systemctl edit hantra"
}

main() {
	SERVER=0
	SERVICE=0
	FORCE_APPIMAGE=0
	VERSION=${HANTRA_VERSION:-latest}
	while [ $# -gt 0 ]; do
		case "$1" in
		--server) SERVER=1 ;;
		--service) SERVICE=1 ;;
		--appimage) FORCE_APPIMAGE=1 ;;
		--version)
			[ $# -ge 2 ] || die "--version needs a value, for example v0.2.0"
			VERSION=$2
			shift
			;;
		--version=*) VERSION=${1#*=} ;;
		--bin-dir)
			[ $# -ge 2 ] || die "--bin-dir needs a directory"
			HANTRA_BIN_DIR=$2
			shift
			;;
		--bin-dir=*) HANTRA_BIN_DIR=${1#*=} ;;
		-h | --help)
			usage
			exit 0
			;;
		*) die "unknown option: $1 (see --help)" ;;
		esac
		shift
	done
	[ "$SERVICE" = 0 ] || [ "$SERVER" = 1 ] || die "--service goes together with --server"

	case "$VERSION" in
	*[!A-Za-z0-9.+-]*) die "invalid version: $VERSION" ;;
	latest) BASE="https://github.com/$REPO/releases/latest/download" ;;
	v*) BASE="https://github.com/$REPO/releases/download/$VERSION" ;;
	*) BASE="https://github.com/$REPO/releases/download/v$VERSION" ;;
	esac
	if [ -n "${HANTRA_DOWNLOAD_BASE:-}" ]; then
		case "$HANTRA_DOWNLOAD_BASE" in
		https://*) BASE=${HANTRA_DOWNLOAD_BASE%/} ;;
		*) die "HANTRA_DOWNLOAD_BASE must start with https://" ;;
		esac
	fi

	case "$(uname -s)" in
	Darwin) OS=darwin ;;
	Linux) OS=linux ;;
	*) die "this script supports macOS and Linux. On Windows run: irm https://raw.githubusercontent.com/$REPO/main/install.ps1 | iex" ;;
	esac

	TMP=$(mktemp -d 2>/dev/null || mktemp -d -t hantra)
	trap 'rm -rf "$TMP"' EXIT
	trap 'exit 130' INT TERM

	if ! fetch "$BASE/SHA256SUMS" "$TMP/SHA256SUMS" 2>/dev/null; then
		if [ "$VERSION" = latest ]; then
			die "no release found at https://github.com/$REPO/releases. If one was just published, try again in a few minutes. Otherwise check your connection."
		fi
		die "release $VERSION not found. See https://github.com/$REPO/releases for the versions there are."
	fi

	if [ "$SERVER" = 1 ]; then
		install_server "$OS"
	elif [ "$OS" = darwin ]; then
		install_macos_app
	else
		install_linux_app
	fi
}

main "$@"
