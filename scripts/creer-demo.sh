#!/bin/bash
# Fabrique internal/app/demo.zip, la fausse sauvegarde ouverte par le bouton « Démo » (mot de passe : demo).
# À relancer seulement pour changer son contenu. Travaille uniquement dans un dossier temporaire neuf.
set -euo pipefail
cd "$(dirname "$0")/.."
restic=$PWD/build/restic/restic; sortie=$PWD/internal/app/demo.zip
tmp=$(mktemp -d); tmp=$(cd "$tmp" && pwd -P); trap 'rm -rf "$tmp"' EXIT
for v in $(env | grep -o '^RESTIC_[A-Z_]*' || true); do unset "$v"; done
export RESTIC_REPOSITORY="$tmp/depot" RESTIC_PASSWORD=demo RESTIC_CACHE_DIR="$tmp/cache"

# restic note le compte et le dossier de travail de celui qui sauvegarde. Cette démo est livrée à tous :
# on les remplace par des valeurs neutres.
cat > "$tmp/neutre.c" <<'C'
#include <errno.h>
#include <grp.h>
#include <pwd.h>
#include <stdlib.h>
#include <string.h>
#include <unistd.h>
#define REMPLACE(nouveau, ancien) __attribute__((used)) static struct { const void *n, *a; } r_##ancien \
  __attribute__((section("__DATA,__interpose"))) = { (const void *)nouveau, (const void *)ancien };
static int compte(uid_t i, struct passwd *p, char *b, size_t n, struct passwd **r) { *r = 0; return 0; }
static int groupe(gid_t i, struct group *p, char *b, size_t n, struct group **r) { *r = 0; return 0; }
static char *dossier(char *b, size_t n) {
  const char *d = getenv("DOSSIER_AFFICHE");
  if (!b || strlen(d) + 1 > n) { errno = ERANGE; return 0; }
  return strcpy(b, d);
}
REMPLACE(compte, getpwuid_r)
REMPLACE(groupe, getgrgid_r)
REMPLACE(dossier, getcwd)
C
clang -dynamiclib -arch arm64 -arch x86_64 -o "$tmp/neutre.dylib" "$tmp/neutre.c"

src="$tmp/src"; mkdir -p "$src"
python3 - "$src" <<'PY'
import io, math, os, struct, sys, wave, zipfile, zlib
src = sys.argv[1]
def ecrire(chemin, donnees):
    chemin = os.path.join(src, chemin); os.makedirs(os.path.dirname(chemin), exist_ok=True)
    open(chemin, 'wb').write(donnees if isinstance(donnees, bytes) else donnees.encode())
def paysage(chemin, haut, bas, soleil, collines):
    l, h = 900, 600; lignes = bytearray()
    bords = [[h * n + a * math.sin(x / p + d) + a / 2 * math.sin(x / p * 2.3 + d) for x in range(l)] for n, a, p, d, _ in collines]
    for y in range(h):
        lignes.append(0); k = y / h; ciel = [int(a + (b - a) * k) for a, b in zip(haut, bas)]
        for x in range(l):
            c = ciel
            if (x - soleil[0]) ** 2 + (y - soleil[1]) ** 2 < soleil[2] ** 2: c = soleil[3]
            for bord, colline in zip(bords, collines):
                if y > bord[x]: c = colline[4]
            lignes += bytes(c)
    bloc = lambda t, d: struct.pack('>I', len(d)) + t + d + struct.pack('>I', zlib.crc32(t + d))
    ecrire(chemin, b'\x89PNG\r\n\x1a\n' + bloc(b'IHDR', struct.pack('>IIBBBBB', l, h, 8, 2, 0, 0, 0)) + bloc(b'IDAT', zlib.compress(bytes(lignes))) + bloc(b'IEND', b''))
def pdf(chemin, titre, textes):
    o = lambda s: ''.join(c if ord(c) < 128 and c not in '()\\' else '\\%03o' % c.encode('cp1252')[0] for c in s)
    flux = f'BT /F1 24 Tf 72 760 Td ({o(titre)}) Tj /F1 12 Tf 0 -16 Td ' + ' '.join(f'0 -22 Td ({o(x)}) Tj' for x in textes) + ' ET'
    objets = ['<</Type/Catalog/Pages 2 0 R>>', '<</Type/Pages/Kids[3 0 R]/Count 1>>', '<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents 4 0 R/Resources<</Font<</F1 5 0 R>>>>>>',
              f'<</Length {len(flux)}>>stream\n{flux}\nendstream', '<</Type/Font/Subtype/Type1/BaseFont/Helvetica/Encoding/WinAnsiEncoding>>']
    d, places = '%PDF-1.4\n', []
    for i, x in enumerate(objets, 1): places.append(len(d)); d += f'{i} 0 obj{x}endobj\n'
    d2 = f'xref\n0 {len(objets)+1}\n0000000000 65535 f \n' + ''.join(f'{p:010d} 00000 n \n' for p in places)
    ecrire(chemin, d + d2 + f'trailer<</Size {len(objets)+1}/Root 1 0 R>>\nstartxref\n{len(d)}\n%%EOF\n')
def xlsx(chemin, lignes):
    ech = lambda v: str(v).replace('&', '&amp;').replace('<', '&lt;')
    cel = lambda v: f'<c><v>{v}</v></c>' if isinstance(v, (int, float)) else f'<c t="inlineStr"><is><t>{ech(v)}</t></is></c>'
    X = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>'; O = 'http://schemas.openxmlformats.org/'
    parts = {
      '[Content_Types].xml': f'<Types xmlns="{O}package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>',
      '_rels/.rels': f'<Relationships xmlns="{O}package/2006/relationships"><Relationship Id="r1" Type="{O}officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>',
      'xl/workbook.xml': f'<workbook xmlns="{O}spreadsheetml/2006/main" xmlns:r="{O}officeDocument/2006/relationships"><sheets><sheet name="Budget" sheetId="1" r:id="r1"/></sheets></workbook>',
      'xl/_rels/workbook.xml.rels': f'<Relationships xmlns="{O}package/2006/relationships"><Relationship Id="r1" Type="{O}officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/></Relationships>',
      'xl/worksheets/sheet1.xml': f'<worksheet xmlns="{O}spreadsheetml/2006/main"><sheetData>' + ''.join('<row>' + ''.join(map(cel, l)) + '</row>' for l in lignes) + '</sheetData></worksheet>'}
    archive(chemin, {n: X + c for n, c in parts.items()})
def archive(chemin, contenus):
    b = io.BytesIO()
    with zipfile.ZipFile(b, 'w', zipfile.ZIP_DEFLATED) as z:
        for n, c in contenus.items(): z.writestr(n, c)
    ecrire(chemin, b.getvalue())
def melodie(chemin, notes, duree):
    F = 22050; son = bytearray()
    for n in notes:
        for k in range(int(F * duree)):
            t = k / F; v = math.exp(-3 * t) * min(1, t * 80) * sum(math.sin(2 * math.pi * n * h * t) / h ** 2 for h in (1, 2, 3))
            son += struct.pack('<h', int(9000 * v))
    b = io.BytesIO()
    with wave.open(b, 'wb') as w: w.setnchannels(1); w.setsampwidth(2); w.setframerate(F); w.writeframes(bytes(son))
    ecrire(chemin, b.getvalue())
fictif = 'Document fictif, pour la démonstration.'
plage = ((120,190,240), (235,245,250), (680,150,45,(255,240,190)), [(.55,4,90,0,(60,140,190)), (.78,16,160,1,(238,214,165))])
paysage('Images/Vacances à la mer/Plage au matin.png', *plage)
paysage('Images/Vacances à la mer/Coucher de soleil.png', (90,60,130), (255,170,110), (450,330,70,(255,225,150)), [(.62,3,70,0,(120,70,110)), (.85,12,200,2,(50,35,60))])
paysage('Images/Montagne/Lac.png', (130,180,230), (225,238,250), (150,120,35,(255,250,225)), [(.45,70,110,0,(125,145,170)), (.58,40,80,2,(85,115,110)), (.75,3,60,0,(70,130,170))])
paysage('Images/Montagne/Forêt.png', (170,205,220), (235,240,230), (700,110,30,(255,252,235)), [(.42,40,150,1,(140,170,150)), (.56,28,90,3,(85,130,95)), (.72,20,60,0,(40,85,60))])
paysage("Images/Fond d'écran.png", (40,60,120), (150,120,190), (640,140,30,(245,240,225)), [(.6,50,140,1,(70,60,120)), (.78,25,90,0,(35,35,75))])
ecrire('Bureau/À faire.txt', 'Appeler le garage\nRendre les livres\nRéserver le train\n')
ecrire('Bureau/Codes postaux utiles.txt', 'Paris : 75001\nLyon : 69001\nNantes : 44000\n')
pdf('Bureau/Voyage/Billet de train.pdf', 'Billet de train (exemple)', [fictif, 'Nantes - Lyon, 14 mars 2027, 9 h 12'])
ecrire('Bureau/Voyage/Valise.txt', 'Chargeur\nMaillot de bain\nLivre\nTrousse de toilette\n')
D = 'Documents/'
pdf(D+'Factures/Électricité novembre.pdf', "Facture d'électricité (exemple)", [fictif, 'Période : novembre 2026', 'Consommation : 312 kWh', 'Total : 78,40 €'])
pdf(D+'Factures/Internet novembre.pdf', 'Facture Internet (exemple)', [fictif, 'Période : novembre 2026', 'Total : 29,99 €'])
pdf(D+'Impôts/Avis 2025.pdf', "Avis d'impôt 2025 (exemple)", [fictif, 'Montant : 1 240 €'])
pdf(D+'Impôts/Avis 2026.pdf', "Avis d'impôt 2026 (exemple)", [fictif, 'Montant : 1 310 €'])
ecrire(D+'Recettes/Crêpes.md', '# Crêpes\n\n- 250 g de farine\n- 4 œufs\n- 50 cl de lait\n\nLaisser reposer une heure.\n')
ecrire(D+'Recettes/Tarte aux pommes.md', '# Tarte aux pommes\n\n- 1 pâte brisée\n- 5 pommes\n- 40 g de sucre\n\n35 minutes à 190 °C.\n')
xlsx(D+'Budget 2026.xlsx', [['Mois', 'Dépenses', 'Épargne']] + [[m, 1400+i*17, 250+i*5] for i, m in enumerate('Janvier Février Mars Avril Mai Juin Juillet Août Septembre Octobre Novembre Décembre'.split())])
ecrire(D+'Lettre de motivation.html', f'<h1>Lettre de motivation (exemple)</h1><p>{fictif}</p>')
ecrire(D+'CV.html', f'<h1>CV (exemple)</h1><p>{fictif}</p>')
pdf('Téléchargements/Notice imprimante.pdf', "Notice de l'imprimante (exemple)", [fictif, '1. Brancher le câble.', "2. Allumer l'imprimante."])
pdf('Téléchargements/Programme cinéma.pdf', 'Programme du cinéma (exemple)', [fictif, 'Séances à 14 h, 18 h et 21 h'])
paysage('Téléchargements/Carte postale.png', *plage)
archive('Téléchargements/Modèles de lettres.zip', {'Résiliation.txt': fictif, 'Réclamation.txt': fictif})
melodie('Musique/Mes compositions/Berceuse.wav', [330, 392, 392, 330, 392, 392, 330, 392, 523, 494, 440, 440, 392], .5)
melodie('Musique/Mes compositions/Matin calme.wav', [262, 330, 392, 523, 392, 330, 294, 349, 440, 587, 440, 349, 262], .4)
ecrire('Musique/Liste à écouter.txt', 'Jazz du dimanche\nPiano pour lire\n')
PY
find "$src" -name '*.wav' | while read -r f; do afconvert -f m4af -d aac -b 48000 "$f" "${f%.wav}.m4a"; rm "$f"; done

# De courtes vraies vidéos : un lent mouvement sur un paysage.
cat > "$tmp/video.swift" <<'SWIFT'
import AVFoundation
import AppKit
let a = CommandLine.arguments, l = 640, h = 360, images = 75
let image = NSImage(contentsOfFile: a[1])!.cgImage(forProposedRect: nil, context: nil, hints: nil)!
let w = try! AVAssetWriter(outputURL: URL(fileURLWithPath: a[2]), fileType: .mp4)
let e = AVAssetWriterInput(mediaType: .video, outputSettings: [AVVideoCodecKey: AVVideoCodecType.h264, AVVideoWidthKey: l, AVVideoHeightKey: h, AVVideoCompressionPropertiesKey: [AVVideoAverageBitRateKey: 250_000]])
let p = AVAssetWriterInputPixelBufferAdaptor(assetWriterInput: e, sourcePixelBufferAttributes: [kCVPixelBufferPixelFormatTypeKey as String: kCVPixelFormatType_32ARGB, kCVPixelBufferWidthKey as String: l, kCVPixelBufferHeightKey as String: h])
w.add(e); guard w.startWriting() else { fatalError("\(w.error!)") }; w.startSession(atSourceTime: .zero)
for i in 0..<images {
  while !e.isReadyForMoreMediaData { usleep(2000) }
  var b: CVPixelBuffer?; CVPixelBufferPoolCreatePixelBuffer(nil, p.pixelBufferPool!, &b); CVPixelBufferLockBaseAddress(b!, [])
  let c = CGContext(data: CVPixelBufferGetBaseAddress(b!), width: l, height: h, bitsPerComponent: 8, bytesPerRow: CVPixelBufferGetBytesPerRow(b!), space: CGColorSpaceCreateDeviceRGB(), bitmapInfo: CGImageAlphaInfo.noneSkipFirst.rawValue)!
  let t = CGFloat(i) / CGFloat(images)
  c.draw(image, in: CGRect(x: -120 * t, y: -60, width: 780, height: 520)); CVPixelBufferUnlockBaseAddress(b!, [])
  p.append(b!, withPresentationTime: CMTime(value: CMTimeValue(i), timescale: 25))
}
e.markAsFinished(); let fini = DispatchSemaphore(value: 0); w.finishWriting { fini.signal() }; fini.wait()
guard w.status == .completed else { fatalError("\(w.error!)") }
SWIFT
swiftc -O -o "$tmp/video" "$tmp/video.swift"
mkdir -p "$src/Vidéos/Vacances"
"$tmp/video" "$src/Images/Vacances à la mer/Plage au matin.png" "$src/Vidéos/Vacances/Plage.mp4"
"$tmp/video" "$src/Images/Montagne/Lac.png" "$src/Vidéos/Randonnée.mp4"
find "$src" -name '*.png' | while read -r f; do sips -s format jpeg -s formatOptions 70 "$f" --out "${f%.png}.jpg" >/dev/null; rm "$f"; done
find "$src/Documents" -name '*.html' | while read -r f; do textutil -convert docx "$f" -output "${f%.html}.docx"; rm "$f"; done
xattr -cr "$src"
dater() { find "$src" -exec touch -h -t "$1" {} +; }

"$restic" init -q
sauver() { # date ; les dossiers en même temps, pour aller plus vite
  local nom attente=()
  for nom in Bureau Documents Images Musique Téléchargements Vidéos; do
    (cd "$src/$nom" && env -u PWD -u USER -u LOGNAME DOSSIER_AFFICHE="C:\\Utilisateurs\\Demo\\$nom" DYLD_INSERT_LIBRARIES="$tmp/neutre.dylib" \
      "$restic" backup -q --host pc-demo --time "$1" .) & attente+=($!)
  done
  for nom in "${attente[@]}"; do wait "$nom"; done
}
dater 202611151030
sauver "2026-12-15 04:00:00"
printf 'Appeler le garage\nRéserver le train\nAcheter les cadeaux\n' > "$src/Bureau/À faire.txt"
touch -t 202612201815 "$src/Bureau/À faire.txt"
sauver "2026-12-22 04:00:00"
# Un fichier supprimé, que seules les anciennes versions contiennent encore.
rm "$src/Documents/Impôts/Avis 2025.pdf"
printf 'Crème solaire\n' >> "$src/Bureau/Voyage/Valise.txt"
touch -t 202612281120 "$src/Bureau/Voyage/Valise.txt" "$src/Documents/Impôts"
sauver "2026-12-29 04:00:00"

# La clé créée par « init » contient le nom du compte et de l'ordinateur, en clair : la remplacer.
ancienne=$(ls "$tmp/depot/keys"); printf 'demo\ndemo\n' > "$tmp/passe"
"$restic" key add -q --host pc-demo --user demo --new-password-file <(echo demo) >/dev/null
nouvelle=$(ls "$tmp/depot/keys" | grep -v "$ancienne")
"$restic" --key-hint "$nouvelle" key remove "$ancienne" >/dev/null
"$restic" check -q
[ "$(ls "$tmp/depot/keys" | wc -l)" -eq 1 ]
if "$restic" cat key "$nouvelle" | grep -i "$(id -un)\|$(hostname -s)"; then echo "La démo contient le nom du compte : arrêt." >&2; exit 1; fi
rm -f "$sortie"
(cd "$tmp/depot" && find . -exec touch -t 202612290400 {} + && zip -qrX "$sortie" .)
ls -l "$sortie"
