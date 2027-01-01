#!/bin/bash
# Rassemble les licences de tout ce qui est compilé dans l'application. À relancer après un changement de dépendance.
set -euo pipefail
cd "$(dirname "$0")/.."
sortie=third_party/LICENCES.txt
dossiers=$(for os in darwin windows; do GOOS=$os go list -deps -tags production -f '{{if not .Standard}}{{if .Module}}{{if not .Module.Main}}{{.Dir}}|{{.Module.Dir}}{{end}}{{end}}{{end}}' .; done | sort -u)
cache=$(go env GOMODCACHE)
ajouter() { printf '\n%s\n%s\n%s\n\n' "$(printf '=%.0s' {1..78})" "$1" "$(printf '=%.0s' {1..78})"; cat "$2"; }
{
  echo "Composants tiers inclus dans « Récupérer mes fichiers », avec leurs licences."
  ajouter "restic" third_party/restic/LICENSE
  # Homebrew range la licence de Go un dossier plus haut.
  racine=$(cd "$(go env GOROOT)" && pwd -P); [ -f "$racine/LICENSE" ] || racine=$(dirname "$racine")
  ajouter "Go" "$racine/LICENSE"
  # Pour chaque paquet, la licence la plus proche en remontant jusqu'à la racine de son module.
  while IFS='|' read -r dossier module; do
    while [ -n "$dossier" ]; do
      if [ -f "$dossier/LICENSE" ]; then echo "$dossier/LICENSE"; [ "$dossier" = "$module" ] || echo "$module/LICENSE"; break; fi
      [ "$dossier" = "$module" ] && { echo "Aucune licence pour $module" >&2; exit 1; }
      dossier=$(dirname "$dossier")
    done
  done <<< "$dossiers" | sort -u | while read -r licence; do
    nom=${licence#"$cache/"}; ajouter "${nom%/LICENSE}" "$licence"
  done
} > "$sortie"
grep -c '^=\{78\}$' "$sortie" | awk '{print $1/2 " licences dans third_party/LICENCES.txt"}'
