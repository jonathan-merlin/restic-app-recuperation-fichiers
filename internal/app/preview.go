package app

import (
	"bytes"
	"context"
	"encoding/binary"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync/atomic"
	"unicode/utf16"
	"unicode/utf8"

	"restaurateur-restic/internal/restic"
)

const (
	maxPreview = 50_000_000
	maxText    = 2_000_000 // au-delà, le moteur web devient très lent
)

var imageTypes = map[string]string{
	".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png", ".gif": "image/gif", ".webp": "image/webp",
}

// Les scripts qu'un double-clic exécuterait (.sh, .bat, .command, .ps1…) sont absents : ils ne s'affichent pas.
var textTypes = wordSet(`txt md markdown log csv tsv json jsonl xml yaml yml toml ini cfg conf config env properties
	html htm xhtml svg css scss less js mjs cjs ts tsx jsx vue svelte py rb go rs c h cpp hpp cc cs java kt swift php pl lua r
	sql graphql proto tex bib srt vtt ics vcf diff patch lock plist editorconfig gitignore gitattributes dockerignore
	npmrc eslintrc prettierrc service nfo rst adoc org`)

var textNames = wordSet(`dockerfile makefile readme license licence changelog authors caddyfile procfile`)

func wordSet(words string) map[string]bool {
	set := map[string]bool{}
	for _, w := range strings.Fields(words) {
		set[w] = true
	}
	return set
}

// previewKind renvoie image, pdf, texte ou vide si le fichier ne s'affiche pas.
func previewKind(name string) string {
	lower := strings.ToLower(name)
	ext := path.Ext(lower)
	switch {
	case imageTypes[ext] != "":
		return "image"
	case ext == ".pdf":
		return "pdf"
	case ext != "" && textTypes[ext[1:]], textNames[lower]:
		return "texte"
	}
	return ""
}

type preview struct {
	id          string
	contentType string
	data        []byte
}

// Preview dit à l'interface quoi faire d'un fichier.
type Preview struct {
	Kind      string `json:"genre"` // image, pdf, texte ; vide = ne s'affiche pas
	URL       string `json:"url"`
	Truncated bool   `json:"tronque"`
}

var previewCounter atomic.Int64

// limitedBuffer s'arrête à max : la taille annoncée par une sauvegarde abîmée ou piégée peut être
// fausse, et remplir toute la mémoire.
type limitedBuffer struct {
	bytes.Buffer
	max int
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.Len()+len(p) > b.max {
		return 0, &restic.Error{Code: "apercu_impossible"}
	}
	return b.Buffer.Write(p)
}

// PreviewKind répond tout de suite, sans lire le fichier.
func (s *Service) PreviewKind(name string, size int64) Preview {
	kind := previewKind(name)
	if kind != "" && size > maxPreview {
		return Preview{}
	}
	return Preview{Kind: kind}
}

// Preview lit un fichier en mémoire, sans rien écrire sur l'ordinateur.
func (s *Service) Preview(ctx context.Context, file restic.Entry) (Preview, error) {
	expected := s.PreviewKind(file.Name, file.Size)
	if expected.Kind == "" {
		return expected, nil
	}
	kind := expected.Kind
	client, _, err := s.opened()
	if err != nil {
		return Preview{}, err
	}
	snapshot, real, err := s.locate(ctx, file.Path)
	if err != nil {
		return Preview{}, err
	}
	buffer := limitedBuffer{max: maxPreview}
	if err := client.Dump(ctx, snapshot, real, &buffer); err != nil {
		if ctx.Err() != nil {
			return Preview{}, nil // aperçu refermé avant la fin : personne n'attend de réponse
		}
		return Preview{}, err
	}
	data, contentType, truncated := buffer.Bytes(), "", false
	switch kind {
	case "image":
		// Le contenu décide, pas l'extension : un faux .png ne doit jamais devenir du HTML.
		contentType = http.DetectContentType(data)
		if !strings.HasPrefix(contentType, "image/") {
			return Preview{}, &restic.Error{Code: "apercu_impossible"}
		}
	case "pdf":
		contentType = "application/pdf"
		if !bytes.Contains(data[:min(len(data), 1024)], []byte("%PDF-")) {
			return Preview{}, &restic.Error{Code: "apercu_impossible"}
		}
	case "texte":
		contentType = "text/plain; charset=utf-8"
		if truncated = len(data) > maxText; truncated {
			data = data[:maxText]
		}
		text, ok := decodeText(data, truncated)
		if !ok {
			return Preview{}, &restic.Error{Code: "apercu_impossible"}
		}
		data = []byte(text)
	}
	p := &preview{id: strconv.FormatInt(previewCounter.Add(1), 10), contentType: contentType, data: data}
	s.mu.Lock()
	s.preview = p
	s.mu.Unlock()
	return Preview{Kind: kind, URL: "/apercu/" + p.id, Truncated: truncated}, nil
}

// ClosePreview libère le contenu affiché.
func (s *Service) ClosePreview() {
	s.mu.Lock()
	s.preview = nil
	s.mu.Unlock()
}

// Middleware sert le contenu de l'aperçu au moteur web.
func Middleware(s *Service, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		id, isPreview := strings.CutPrefix(r.URL.Path, "/apercu/")
		if !isPreview {
			w.Header().Set("Content-Security-Policy", contentPolicy)
			next.ServeHTTP(w, r)
			return
		}
		s.mu.Lock()
		p := s.preview
		s.mu.Unlock()
		if p == nil || p.id != id {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Type", p.contentType)
		w.Header().Set("Content-Length", strconv.Itoa(len(p.data)))
		_, _ = w.Write(p.data)
	})
}

// decodeText accepte UTF-8, UTF-16 et l'ancien codage de Windows. Un contenu binaire est refusé.
func decodeText(data []byte, truncated bool) (string, bool) {
	var order binary.ByteOrder
	switch {
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		order = binary.LittleEndian
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		order = binary.BigEndian
	}
	if order != nil {
		units := make([]uint16, 0, len(data)/2)
		for i := 2; i+1 < len(data); i += 2 {
			units = append(units, order.Uint16(data[i:]))
		}
		return string(utf16.Decode(units)), true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", false
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	// Une coupure au milieu d'un caractère ne doit pas faire croire à un autre codage.
	for cut := 0; cut < utf8.UTFMax && cut <= len(data); cut++ {
		if utf8.Valid(data[:len(data)-cut]) {
			return string(data[:len(data)-cut]), true
		}
		if !truncated {
			break
		}
	}
	const special = "€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ"
	table := []rune(special)
	var b strings.Builder
	for _, c := range data {
		if c >= 0x80 && c <= 0x9F {
			b.WriteRune(table[c-0x80])
		} else {
			b.WriteRune(rune(c))
		}
	}
	return b.String(), true
}

// windowsName remplace ce que Windows refuse dans un nom.
func windowsName(name string) string {
	name = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimRight(name, " .")
	if name == "" || restic.InvalidOnWindows(name) {
		name = "_" + name
	}
	return name
}
