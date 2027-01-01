#!/bin/bash
# Vérifie que les archives de restic sont bien celles publiées officiellement.
set -euo pipefail
cd "$(dirname "$0")/../third_party/restic"
# Une archive absente de la liste serait ignorée en silence par shasum.
for f in restic_*.bz2 restic_*.zip; do
  grep -q "  $f\$" SHA256SUMS || { echo "$f absent de SHA256SUMS : arrêt." >&2; exit 1; }
done
shasum -a 256 -c SHA256SUMS --ignore-missing --quiet
