package restic

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"
	"sync"
	"time"
)

// Entry est un fichier ou un dossier de la sauvegarde. Path utilise toujours « / ».
type Entry struct {
	Name     string    `json:"nom"`
	Path     string    `json:"chemin"`
	Type     string    `json:"type"` // dir, file, symlink…
	Size     int64     `json:"taille"`
	Modified time.Time `json:"modifie"`
	// Children : présence de sous-dossiers. Absent tant qu'on ne le sait pas.
	Children *bool `json:"sousDossiers,omitempty"`
}

func (e Entry) IsDir() bool { return e.Type == "dir" }

type node struct {
	Kind    string    `json:"message_type"`
	Name    string    `json:"name"`
	Type    string    `json:"type"`
	Path    string    `json:"path"`
	Size    int64     `json:"size"`
	ModTime time.Time `json:"mtime"`
}

// Total est la somme d'un ou plusieurs éléments, sous-dossiers compris.
type Total struct {
	Bytes int64 `json:"octets"`
	Files int64 `json:"fichiers"`
	Dirs  int64 `json:"dossiers"`
}

func (t *Total) add(o Total) { t.Bytes += o.Bytes; t.Files += o.Files; t.Dirs += o.Dirs }

type index struct {
	children map[string][]Entry
	totals   map[string]*Total
	folded   map[string][]string // noms sans accents ni majuscules, même ordre que children
	order    []string            // dossiers dans l'ordre de lecture
}

type snapshotTree struct {
	mu     sync.Mutex
	dirs   map[string][]Entry
	index  *index
	ready  chan struct{} // fermé à la fin de la lecture complète
	err    error
	cancel context.CancelFunc
}

// Tree garde en mémoire les dossiers déjà lus, par date de sauvegarde.
type Tree struct {
	client *Client
	mu     sync.Mutex
	snaps  map[string]*snapshotTree
	recent []string
	keep   int // nombre de dates gardées en mémoire
}

// NewTree garde en mémoire, pour chaque ensemble, la date affichée et la dernière, plus deux autres.
func NewTree(client *Client, sets int) *Tree {
	return &Tree{client: client, snaps: map[string]*snapshotTree{}, keep: 2*sets + 2}
}

func (t *Tree) get(id string) *snapshotTree {
	t.mu.Lock()
	defer t.mu.Unlock()
	for i, r := range t.recent {
		if r == id {
			t.recent = append(t.recent[:i], t.recent[i+1:]...)
			break
		}
	}
	t.recent = append(t.recent, id)
	if len(t.recent) > t.keep {
		old := t.recent[0]
		t.recent = t.recent[1:]
		t.snaps[old].stop()
		delete(t.snaps, old)
	}
	s := t.snaps[id]
	if s == nil {
		s = &snapshotTree{dirs: map[string][]Entry{}}
		t.snaps[id] = s
	}
	return s
}

func (s *snapshotTree) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.cancel != nil {
		s.cancel()
	}
}

// Close arrête les lectures en cours et libère la mémoire.
func (t *Tree) Close() {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, s := range t.snaps {
		s.stop()
	}
	t.snaps = map[string]*snapshotTree{}
	t.recent = nil
}

func (s *snapshotTree) known(dir string) ([]Entry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index != nil {
		if list, ok := s.index.children[dir]; ok {
			return list, true
		}
		_, exists := s.index.totals[dir]
		return []Entry{}, exists
	}
	list, ok := s.dirs[dir]
	return list, ok
}

// List donne les enfants directs d'un dossier.
func (t *Tree) List(ctx context.Context, snapshot, dir string) ([]Entry, error) {
	dir = path.Clean("/" + dir)
	s := t.get(snapshot)
	if list, ok := s.known(dir); ok {
		return list, nil
	}
	s.mu.Lock()
	complete := s.index != nil
	s.mu.Unlock()
	if complete {
		return nil, &Error{Code: CodeNotFound}
	}
	list := []Entry{}
	exists := dir == "/"
	err := t.client.run(ctx, func(line []byte) error {
		var n node
		if err := json.Unmarshal(line, &n); err != nil || n.Kind != "node" {
			return nil
		}
		// restic renvoie aussi le dossier demandé et ses parents.
		if n.Path == dir {
			exists = n.Type == "dir"
		} else if path.Dir(n.Path) == dir {
			list = append(list, n.entry())
		}
		return nil
	}, nil, "ls", snapshot, dir)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, &Error{Code: CodeNotFound}
	}
	s.mu.Lock()
	s.dirs[dir] = list
	s.mu.Unlock()
	return list, nil
}

func (n node) entry() Entry {
	return Entry{Name: n.Name, Path: n.Path, Type: n.Type, Size: n.Size, Modified: n.ModTime}
}

// LoadIndex lit toute la sauvegarde une seule fois : tailles des dossiers et recherche.
// Les appels suivants attendent la même lecture.
func (t *Tree) LoadIndex(ctx context.Context, snapshot string) error {
	s := t.get(snapshot)
	s.mu.Lock()
	if s.ready == nil || (s.err != nil && isClosed(s.ready)) {
		// La lecture appartient à la sauvegarde ouverte, pas à celui qui la demande.
		work, cancel := context.WithCancel(context.Background())
		s.ready, s.err, s.cancel = make(chan struct{}), nil, cancel
		go func(done chan struct{}) {
			built, err := t.readAll(work, snapshot)
			cancel()
			s.mu.Lock()
			s.index, s.err = built, err
			if err == nil {
				s.dirs = map[string][]Entry{}
			}
			s.mu.Unlock()
			close(done)
		}(s.ready)
	}
	ready := s.ready
	s.mu.Unlock()
	select {
	case <-ready:
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.err
	case <-ctx.Done():
		return &Error{Code: CodeCancelled}
	}
}

func isClosed(c chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func (t *Tree) readAll(ctx context.Context, snapshot string) (*index, error) {
	x := &index{children: map[string][]Entry{}, totals: map[string]*Total{"/": {}}, folded: map[string][]string{}}
	err := t.client.run(ctx, func(line []byte) error {
		var n node
		if err := json.Unmarshal(line, &n); err != nil || n.Kind != "node" {
			return nil
		}
		parent := path.Dir(n.Path)
		if _, seen := x.children[parent]; !seen {
			x.order = append(x.order, parent)
		}
		x.children[parent] = append(x.children[parent], n.entry())
		x.folded[parent] = append(x.folded[parent], Fold(n.Name))
		if n.Type == "dir" && x.totals[n.Path] == nil {
			x.totals[n.Path] = &Total{}
		}
		for dir := parent; ; dir = path.Dir(dir) {
			total := x.totals[dir]
			if total == nil {
				total = &Total{}
				x.totals[dir] = total
			}
			total.add(n.weight())
			if dir == "/" {
				return nil
			}
		}
	}, nil, "ls", snapshot)
	if err != nil {
		return nil, err
	}
	for _, list := range x.children {
		for i := range list {
			if list[i].IsDir() {
				total := x.totals[list[i].Path]
				list[i].Size = total.Bytes
				has := false
				for _, c := range x.children[list[i].Path] {
					if c.IsDir() {
						has = true
						break
					}
				}
				list[i].Children = &has
			}
		}
	}
	return x, nil
}

func (n node) weight() Total {
	if n.Type == "dir" {
		return Total{Dirs: 1}
	}
	return Total{Files: 1, Bytes: n.Size}
}

func (t *Tree) loaded(snapshot string) *index {
	s := t.get(snapshot)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.index
}

// Weigh additionne des éléments. Le second résultat est faux si une taille n'est pas encore connue.
func (t *Tree) Weigh(ctx context.Context, snapshot string, paths []string) (Total, bool) {
	var sum Total
	x := t.loaded(snapshot)
	for _, p := range topmost(paths) {
		if x != nil {
			if total, isDir := x.totals[p]; isDir {
				sum.add(*total)
				continue
			}
		}
		e, err := t.Find(ctx, snapshot, p)
		if err != nil || e.IsDir() {
			return Total{}, false
		}
		sum.add(Total{Files: 1, Bytes: e.Size})
	}
	return sum, true
}

// Find retrouve un élément précis dans une date de sauvegarde.
func (t *Tree) Find(ctx context.Context, snapshot, p string) (Entry, error) {
	if p == "/" {
		return Entry{Name: "", Path: "/", Type: "dir"}, nil
	}
	list, err := t.List(ctx, snapshot, path.Dir(p))
	if err != nil {
		return Entry{}, err
	}
	for _, e := range list {
		if e.Path == p {
			return e, nil
		}
	}
	return Entry{}, &Error{Code: CodeNotFound}
}

// Matches dit si un nom contient tous les mots cherchés, sans tenir compte des accents ni des majuscules.
func Matches(name, query string) bool {
	return hasWords(Fold(name), strings.Fields(Fold(query)))
}

func hasWords(folded string, words []string) bool {
	for _, w := range words {
		if !strings.Contains(folded, w) {
			return false
		}
	}
	return len(words) > 0
}

// Search cherche dans les noms situés sous un dossier. La lecture complète doit être finie.
func (t *Tree) Search(snapshot, under, query string, limit int) (found []Entry, total int, ready bool) {
	x := t.loaded(snapshot)
	found = []Entry{}
	if x == nil {
		return found, 0, false
	}
	words := strings.Fields(Fold(query))
	if len(words) == 0 {
		return found, 0, true
	}
	for _, dir := range x.order {
		if under != "/" && dir != under && !strings.HasPrefix(dir, under+"/") {
			continue
		}
		for i, name := range x.folded[dir] {
			if !hasWords(name, words) {
				continue
			}
			if total++; len(found) < limit {
				found = append(found, x.children[dir][i])
			}
		}
	}
	return found, total, true
}

// Base donne le dossier qui contient tout ce qui a été sauvegardé : le chemin d'origine,
// ou son parent si c'était un simple fichier.
func (t *Tree) Base(ctx context.Context, s Snapshot) (string, error) {
	origin := commonParent(s.Paths)
	_, err := t.List(ctx, s.ID, origin)
	var known *Error
	if origin == "/" || !errors.As(err, &known) || known.Code != CodeNotFound {
		return origin, err
	}
	// Chemin d'origine absent : descendre depuis la racine tant qu'il correspond. Remonter dossier
	// par dossier relancerait restic, et le calcul de la clé, à chaque niveau manquant.
	dir := "/"
	for _, name := range strings.Split(strings.Trim(origin, "/"), "/") {
		list, err := t.List(ctx, s.ID, dir)
		if err != nil {
			return dir, err
		}
		next := path.Join(dir, name)
		if !slices.ContainsFunc(list, func(e Entry) bool { return e.Path == next && e.IsDir() }) {
			break
		}
		dir = next
	}
	return dir, nil
}

// Total donne le poids d'un dossier et dit s'il a des sous-dossiers, sans jamais lancer de lecture.
func (t *Tree) Total(snapshot, dir string) (total Total, subdirs, known bool) {
	x := t.loaded(snapshot)
	if x == nil || x.totals[dir] == nil {
		return Total{}, false, false
	}
	for _, e := range x.children[dir] {
		subdirs = subdirs || e.IsDir()
	}
	return *x.totals[dir], subdirs, true
}

// commonParent compare les chemins d'origine, y compris ceux de Windows (« C:\Users »).
func commonParent(paths []string) string {
	common := ""
	for i, p := range paths {
		if len(p) > 1 && p[1] == ':' {
			p = "/" + p[:1] + strings.ReplaceAll(p[2:], `\`, "/")
		}
		if !strings.HasPrefix(p, "/") {
			return "/"
		}
		p = path.Clean(p)
		if i == 0 {
			common = p
			continue
		}
		for common != "/" && p != common && !strings.HasPrefix(p, common+"/") {
			common = path.Dir(common)
		}
	}
	if common == "" {
		return "/"
	}
	return common
}

// topmost retire les doublons et les éléments déjà contenus dans un autre dossier de la liste.
func topmost(paths []string) []string {
	listed := map[string]bool{}
	for _, p := range paths {
		listed[path.Clean("/"+p)] = true
	}
	kept, seen := []string{}, map[string]bool{}
next:
	for _, p := range paths {
		p = path.Clean("/" + p)
		if seen[p] {
			continue
		}
		seen[p] = true
		for dir := p; dir != "/"; {
			if dir = path.Dir(dir); listed[dir] {
				continue next
			}
		}
		kept = append(kept, p)
	}
	return kept
}

const (
	accented = "àáâãäåāçćčďèéêëēėęğìíîïīłñńňòóôõöøōřśšşťùúûüūůýÿźžż"
	plain    = "aaaaaaacccdeeeeeeegiiiiilnnnooooooorssstuuuuuuyyzzz"
)

var foldTable = func() map[rune]rune {
	table := map[rune]rune{}
	target := []rune(plain)
	for i, r := range []rune(accented) {
		table[r] = target[i]
	}
	return table
}()

// Fold retire majuscules et accents, que la lettre accentuée soit en un ou deux caractères (macOS).
func Fold(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 0x300 && r <= 0x36f: // accents combinants
		case r == 'œ':
			b.WriteString("oe")
		case r == 'æ':
			b.WriteString("ae")
		default:
			if p, ok := foldTable[r]; ok {
				r = p
			}
			b.WriteRune(r)
		}
	}
	return b.String()
}
