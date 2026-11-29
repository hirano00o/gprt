#!/usr/bin/env bash
# Recomputes vendorHash in flake.nix from the current go.mod/go.sum.
#
# Nix only reports the correct hash when a build with a wrong one fails, so
# the hash is replaced with a placeholder, the go-modules derivation is built,
# and the hash Nix says it "got" is written back. Building only goModules
# avoids compiling gprt itself.
set -euo pipefail

cd "$(dirname "$0")/.."

set_hash() {
  sed -i.bak "s|vendorHash = \"[^\"]*\";|vendorHash = \"$1\";|" flake.nix
  rm flake.nix.bak
}

current=$(sed -n 's/.*vendorHash = "\([^"]*\)";.*/\1/p' flake.nix)
if [ -z "$current" ]; then
  echo "vendorHash not found in flake.nix" >&2
  exit 1
fi

trap 'set_hash "$current"' EXIT
set_hash "sha256-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="

if output=$(nix build --no-link .#default.goModules 2>&1); then
  echo "nix build accepted the placeholder hash" >&2
  exit 1
fi

got=$(printf '%s\n' "$output" | sed -n 's/^ *got: *\(sha256-[^ ]*\).*/\1/p' | tail -n 1)
if [ -z "$got" ]; then
  printf '%s\n' "$output" >&2
  echo "nix build failed without reporting a hash" >&2
  exit 1
fi

current=$got
echo "vendorHash: $got"
