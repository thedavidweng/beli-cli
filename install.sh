#!/bin/sh
set -eu

# beli-cli installer
# Usage: curl -fsSL https://raw.githubusercontent.com/thedavidweng/beli-cli/main/install.sh | sh

REPO="thedavidweng/beli-cli"
BINARY="beli"

step()  { printf '==> %s\n' "$1"; }
die()   { printf 'ERROR: %s\n' "$1" >&2; exit 1; }

os="$(uname -s)"
arch="$(uname -m)"

case "$os" in
  Darwin) platform="darwin" ;;
  Linux)  platform="linux"  ;;
  *)      die "Unsupported OS: $os. Use install.ps1 on Windows." ;;
esac

case "$arch" in
  x86_64|amd64)  goarch="x86_64" ;;
  arm64|aarch64) goarch="arm64" ;;
  *)             die "Unsupported architecture: $arch" ;;
esac

platform_label="$platform/$goarch"

resolve_version() {
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | head -1 | sed 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/'
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O - "https://api.github.com/repos/$REPO/releases/latest" | grep '"tag_name"' | head -1 | sed 's/.*"tag_name":[[:space:]]*"\([^"]*\)".*/\1/'
  else
    die "curl or wget is required."
  fi
}

download() {
  url="$1"
  output="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fsSL "$url" -o "$output"
  elif command -v wget >/dev/null 2>&1; then
    wget -q -O "$output" "$url"
  else
    die "curl or wget is required."
  fi
}

install_binary() {
  version="$1"
  case "$platform" in
    darwin) asset="${BINARY}_darwin_universal.tar.gz" ;;
    linux)  asset="${BINARY}_linux_${goarch}.tar.gz" ;;
    *)      die "Unsupported platform: $platform" ;;
  esac

  url="https://github.com/$REPO/releases/download/$version/$asset"
  bin_dir="${BELI_INSTALL_DIR:-$HOME/.local/bin}"
  mkdir -p "$bin_dir"

  tmp_dir="$(mktemp -d)"
  trap 'rm -rf "$tmp_dir"' EXIT INT TERM

  step "Downloading $asset"
  download "$url" "$tmp_dir/$asset"

  step "Installing to $bin_dir/$BINARY"
  tar -xzf "$tmp_dir/$asset" -C "$tmp_dir"
  chmod +x "$tmp_dir/$BINARY"
  mv -f "$tmp_dir/$BINARY" "$bin_dir/$BINARY"

  case ":$PATH:" in
    *":$bin_dir:"*) ;;
    *)
      shell_profile=""
      case "$platform:${SHELL:-}" in
        darwin:*/zsh)  shell_profile="$HOME/.zprofile" ;;
        darwin:*/bash) shell_profile="$HOME/.bash_profile" ;;
        linux:*/zsh)   shell_profile="$HOME/.zshrc" ;;
        linux:*/bash)  shell_profile="$HOME/.bashrc" ;;
        *)             shell_profile="$HOME/.profile" ;;
      esac
      printf "\n# >>> beli-cli >>>\nexport PATH=\"%s:\$PATH\"\n# <<< beli-cli <<<\n" "$bin_dir" >> "$shell_profile"
      step "Added $bin_dir to PATH in $shell_profile"
      ;;
  esac

  step "Installed $("${bin_dir}/${BINARY}" --version 2>/dev/null || echo "$version")"
}

uninstall_binary() {
  bin_dir="${BELI_INSTALL_DIR:-$HOME/.local/bin}"
  if [ -f "$bin_dir/$BINARY" ]; then
    step "Removing $bin_dir/$BINARY"
    rm -f "$bin_dir/$BINARY"
  fi
}

case "${1:-}" in
  uninstall)
    uninstall_binary
    step "Uninstalled beli-cli."
    exit 0
    ;;
  --help|-h)
    cat <<USAGE
Usage: install.sh [uninstall]

Installs beli-cli from the latest GitHub Release into ~/.local/bin.

Environment:
  BELI_INSTALL_DIR  Directory for binary (default: ~/.local/bin)
USAGE
    exit 0
    ;;
esac

step "Installing beli-cli ($platform_label)"
version="$(resolve_version)"
[ -z "$version" ] && die "Could not resolve latest version."
step "Latest version: $version"
install_binary "$version"

printf '\n'
step "Run 'beli auth login' to get started."
step "Run 'beli --help' to see available commands."
