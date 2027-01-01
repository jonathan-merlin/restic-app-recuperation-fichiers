#!/bin/bash
# Construit « Récupérer mes fichiers.app », universel (Apple Silicon et Intel). À lancer sur un Mac.
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/preparer-restic.sh
export MACOSX_DEPLOYMENT_TARGET=13.0 CGO_ENABLED=1 CGO_CFLAGS="-mmacosx-version-min=13.0" CGO_LDFLAGS="-mmacosx-version-min=13.0"
for arch in arm64 amd64; do
  GOOS=darwin GOARCH=$arch go build -tags production -trimpath -buildvcs=false -ldflags "-s -w" -o "build/mac-$arch" . &
  jobs_ids="${jobs_ids:-} $!"
done
for id in $jobs_ids; do wait "$id"; done
app="build/Récupérer mes fichiers.app"
rm -rf "$app"; mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
lipo -create build/mac-arm64 build/mac-amd64 -output "$app/Contents/MacOS/restaurateur-restic"
rm build/mac-arm64 build/mac-amd64
cp build/restic/restic "$app/Contents/MacOS/restic"
cp ressources/Info.plist "$app/Contents/Info.plist"
cp ressources/icone.icns "$app/Contents/Resources/icone.icns"
cp third_party/LICENCES.txt "$app/Contents/Resources/LICENCES.txt"
# « runtime » empêche un autre programme d'injecter du code dans l'application, donc d'y lire le mot de passe.
codesign --force --options runtime --sign - "$app/Contents/MacOS/restic"
codesign --force --options runtime --sign - "$app"
codesign --verify --deep --strict "$app"
echo "Prêt : $app"
