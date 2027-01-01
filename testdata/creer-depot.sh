#!/bin/bash
# Fabrique une fausse sauvegarde avec deux dates et des noms pièges.
# Usage : creer-depot.sh <binaire restic> <dossier neuf>
# Mot de passe : « test ». N'accepte qu'un dossier inexistant, pour ne jamais toucher à une vraie sauvegarde.
set -euo pipefail
restic=$1; base=$2
[ -e "$base" ] && { echo "$base existe déjà : arrêt." >&2; exit 1; }
mkdir -p "$base"; base=$(cd "$base" && pwd -P)
for v in $(env | grep -o '^RESTIC_[A-Z_]*' || true); do unset "$v"; done
export RESTIC_REPOSITORY="$base/depot" RESTIC_PASSWORD=test RESTIC_CACHE_DIR="$base/cache"

src="$base/sources"
mkdir -p "$src/Documents/Impôts/2025" "$src/Documents/Impôts/2026" "$src/Documents/Banque" "$src/Documents/Maison" \
  "$src/Photos/Vacances" "$src/Projets/Site" "$src/Pièges/sous-dossier" "$src/Vide" "$src/Beaucoup"
p="$src/Pièges"
printf 'crochets\n'  > "$p/photo[1]*.jpg"
printf 'voisin\n'    > "$p/photo1x.jpg"
printf 'dollar\n'    > "$p/prix \$HOME.txt"
printf 'diese\n'     > "$p/#note.txt"
printf 'exclam\n'    > "$p/!important.txt"
printf 'debut\n'     > "$p/ espace au début .txt"
printf 'fin\n'       > "$p/espace à la fin "
printf 'sans fin\n'  > "$p/espace à la fin"
printf 'antislash\n' > "$p/back\\slash.txt"
printf 'html\n'      > "$p/<img src=x>.txt"
printf 'question\n'  > "$p/quoi?.txt"
printf 'homonyme\n'  > "$p/sous-dossier/photo1x.jpg"
printf 'homonyme\n'  > "$p/sous-dossier/#note.txt"
printf 'ligne\n'     > "$p/sous-dossier/retour
ligne.txt"
printf '#!/bin/sh\ntouch /tmp/ne-doit-jamais-exister\n' > "$p/programme.sh"; chmod +x "$p/programme.sh"
ln -s photo1x.jpg "$p/lien"

printf 'version 1\n' > "$src/Documents/impôts.pdf"
printf 'Notes du projet\nDeuxième ligne accentuée : é à ü €\n' > "$src/Documents/Notes.txt"
printf '# Titre\n\nTexte **gras**\n' > "$src/Documents/Lisez-moi.md"
printf '<script>document.title="PIRATE"</script><b>gras</b>\n' > "$src/Documents/page.html"
head -c 48000 /dev/urandom > "$src/Documents/Budget 2026.xlsx"
head -c 92000 /dev/urandom > "$src/Documents/CV.docx"
head -c 435000 /dev/urandom > "$src/Documents/Banque/relevé.zip"
head -c 900000 /dev/urandom > "$src/Documents/Impôts/2025/avis.bin"
head -c 1500000 /dev/urandom > "$src/Documents/Impôts/2026/avis.bin"
head -c 4200000 /dev/urandom > "$src/Documents/Maison/plan.dwg"
head -c "${GROS:-60000000}" /dev/urandom > "$src/Photos/Vacances/film.mov"
printf 'tomate\n' > "$src/Projets/Site/index.js"
printf 'provisoire\n' > "$src/Documents/Supprimé ensuite.txt"
mkdir "$src/Documents/Ancien dossier"; printf 'x\n' > "$src/Documents/Ancien dossier/a.txt"
for i in $(seq 1 1200); do printf '%s' "$i" > "$src/Beaucoup/photo $i.txt"; done

# Une vraie image et un vrai PDF, fabriqués sans outil extérieur.
printf 'iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAIAAAACUFjqAAAAEklEQVR4nGP4z8CABzGMSjNgAQBwSwn3dJWwmwAAAABJRU5ErkJggg==' | base64 -D > "$src/Photos/image.png" 2>/dev/null || true
cat > "$src/Documents/Avis.pdf" <<'PDF'
%PDF-1.4
1 0 obj<</Type/Catalog/Pages 2 0 R>>endobj
2 0 obj<</Type/Pages/Kids[3 0 R]/Count 1>>endobj
3 0 obj<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>endobj
4 0 obj<</Length 58>>stream
BT /F1 28 Tf 72 740 Td (Document d'exemple PDF) Tj ET     
endstream endobj
5 0 obj<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>endobj
trailer<</Root 1 0 R>>
PDF

"$restic" init -q
"$restic" backup -q --host serveur --time "2026-12-29 03:00:00" "$src"
printf 'version 2, plus longue\n' > "$src/Documents/impôts.pdf"
rm -r "$src/Documents/Supprimé ensuite.txt" "$src/Documents/Ancien dossier"
"$restic" backup -q --host serveur --time "2026-12-30 03:00:00" "$src"
if [ -n "${DEUX_SOURCES:-}" ]; then
  "$restic" backup -q --host serveur --time "2026-12-30 04:00:00" "$src/Photos"
fi
rm -rf "$base/cache"
echo "$base/depot"
