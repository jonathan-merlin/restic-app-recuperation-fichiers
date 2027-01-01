#!/bin/bash
# Construit « Récupérer mes fichiers.exe » (Windows 10/11, 64 bits). Fonctionne aussi depuis un Mac.
set -euo pipefail
cd "$(dirname "$0")/.."
scripts/verifier-restic.sh
# Icône, version et manifeste (asInvoker : jamais de droits administrateur).
syso=ressources_windows_amd64.syso
if [ ! -f $syso ] || [ ressources/windows.manifest -nt $syso ] || [ ressources/icone.ico -nt $syso ] || [ ressources/version.json -nt $syso ]; then
  go run github.com/wailsapp/wails/v3/cmd/wails3@v3.2.0 generate syso -arch amd64 -icon ressources/icone.ico -manifest ressources/windows.manifest -info ressources/version.json -out $syso
fi
mkdir -p build
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -tags production -trimpath -buildvcs=false -ldflags "-s -w -H windowsgui" -o "build/Récupérer mes fichiers.exe" .
echo "Prêt : build/Récupérer mes fichiers.exe"
