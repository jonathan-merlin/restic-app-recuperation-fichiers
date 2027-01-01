#!/bin/bash
# Vérifie les empreintes des archives officielles puis prépare le binaire restic pour macOS (universel).
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/verifier-restic.sh
cd third_party/restic
out=../../build/restic; mkdir -p "$out"
bunzip2 -kc restic_*_darwin_arm64.bz2 > "$out/arm64"
bunzip2 -kc restic_*_darwin_amd64.bz2 > "$out/amd64"
lipo -create "$out/arm64" "$out/amd64" -output "$out/restic"
chmod 755 "$out/restic"
codesign --force --sign - "$out/restic" 2>/dev/null
rm "$out/arm64" "$out/amd64"
"$out/restic" version
