#!/bin/sh
# Install maren from GitHub releases (Linux, macOS, WSL).
#   curl -fsSL https://raw.githubusercontent.com/havluma/maren/main/install.sh | sh
# Options: MAREN_VERSION=v0.3.0  MAREN_INSTALL_DIR=~/.local/bin
set -e
REPO=havluma/maren

os=$(uname -s | tr '[:upper:]' '[:lower:]')
case "$(uname -m)" in
  x86_64|amd64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "unsupported CPU: $(uname -m)"; exit 1 ;;
esac

tag=${MAREN_VERSION:-$(curl -fsSL "https://api.github.com/repos/$REPO/releases/latest" | sed -n 's/.*"tag_name": *"\([^"]*\)".*/\1/p')}
if [ -z "$tag" ]; then
  echo "could not find a maren release."
  exit 1
fi

v=${tag#v}
dir=${MAREN_INSTALL_DIR:-$HOME/.local/bin}
mkdir -p "$dir"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
if ! curl -fsSL "https://github.com/$REPO/releases/download/$tag/maren_${v}_${os}_${arch}.tar.gz" | tar xz -C "$tmp" maren 2>/dev/null; then
  echo "no release archive for $tag ($os/$arch)"
  exit 1
fi
cp "$tmp/maren" "$dir/maren.new"
chmod +x "$dir/maren.new"
mv -f "$dir/maren.new" "$dir/maren"
echo "installed maren $tag to $dir/maren"
case ":$PATH:" in
  *":$dir:"*) ;;
  *) echo "add $dir to your PATH" ;;
esac
