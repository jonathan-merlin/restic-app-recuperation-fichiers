package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"restaurateur-restic/internal/restic"
)

// L'interface voit une seule arborescence : « / » est la sauvegarde, et chaque ensemble
// de fichiers est un dossier juste en dessous (« /immich », « /pbs »…).
// Ce fichier traduit ces chemins vers la bonne date et le vrai chemin dans restic.

// Set est un ensemble de fichiers, avec la version affichée.
type Set struct {
	Name string `json:"nom"`
	restic.Source
	Current string `json:"actuelle"`

	finding sync.Mutex // une seule recherche de base à la fois
	mu      sync.Mutex // jamais gardé pendant un appel à restic : la racine doit s'afficher tout de suite
	base    string     // vrai dossier représenté par l'ensemble, le même pour toutes ses versions
}

func newSets(sources []restic.Source) []*Set {
	used := map[string]bool{}
	sets := []*Set{}
	for _, source := range sources {
		name := setName(source)
		// Deux ensembles peuvent porter le même nom sur deux machines. Sans distinguer
		// les majuscules, car ces noms deviennent des dossiers.
		candidates := []string{name, fmt.Sprintf("%s (%s)", name, flat(source.Machine))}
		for i := 2; used[restic.Fold(candidates[0])]; i++ {
			candidates = append(candidates[1:], fmt.Sprintf("%s (%d)", name, i))
		}
		used[restic.Fold(candidates[0])] = true
		sets = append(sets, &Set{Name: candidates[0], Source: source, Current: source.Dates[0].ID})
	}
	return sets
}

func setName(source restic.Source) string {
	names := []string{}
	for _, p := range source.Paths {
		parts := strings.FieldsFunc(p, func(r rune) bool { return r == '/' || r == '\\' })
		if len(parts) > 0 {
			names = append(names, flat(parts[len(parts)-1]))
		}
	}
	switch {
	case len(names) > 3:
		return fmt.Sprintf("%s + %d", strings.Join(names[:2], ", "), len(names)-2)
	case len(names) > 0:
		return strings.Join(names, ", ")
	case flat(source.Machine) != "":
		return flat(source.Machine)
	}
	return "Fichiers"
}

// flat garantit un nom utilisable comme un seul dossier.
func flat(name string) string {
	if name == "." || name == ".." {
		return "_"
	}
	return strings.Map(func(r rune) rune {
		if r < 32 || r == '/' || r == '\\' || r == ':' {
			return '_'
		}
		return r
	}, name)
}

func (set *Set) root(ctx context.Context, tree *restic.Tree) (string, error) {
	if base := set.knownBase(); base != "" {
		return base, nil
	}
	set.finding.Lock()
	defer set.finding.Unlock()
	if base := set.knownBase(); base != "" {
		return base, nil
	}
	base, err := tree.Base(ctx, set.Dates[0])
	if err != nil {
		return "", err
	}
	set.mu.Lock()
	set.base = base
	set.mu.Unlock()
	return base, nil
}

func (set *Set) knownBase() string {
	set.mu.Lock()
	defer set.mu.Unlock()
	return set.base
}

func (set *Set) virtual(base, real string) string {
	if real == base {
		return "/" + set.Name
	}
	return "/" + set.Name + "/" + strings.TrimPrefix(strings.TrimPrefix(real, base), "/")
}

func (set *Set) entries(base string, list []restic.Entry) []restic.Entry {
	translated := make([]restic.Entry, len(list))
	for i, e := range list {
		e.Path = set.virtual(base, e.Path)
		translated[i] = e
	}
	return translated
}

func (s *Service) openedSets() (*restic.Tree, []*Set, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return nil, nil, &restic.Error{Code: "fermee"}
	}
	return s.tree, s.sets, nil
}

func (s *Service) version(set *Set) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return set.Current
}

// ChooseVersion change la version affichée d'un ensemble ; les autres ne bougent pas.
func (s *Service) ChooseVersion(name, snapshot string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, set := range s.sets {
		for _, date := range set.Dates {
			if set.Name == name && date.ID == snapshot {
				set.Current = snapshot
				return nil
			}
		}
	}
	return &restic.Error{Code: restic.CodeNotFound}
}

// find sépare « /immich/Photos » en ensemble et vrai chemin.
func (s *Service) find(ctx context.Context, virtual string) (tree *restic.Tree, set *Set, base, real string, err error) {
	tree, sets, err := s.openedSets()
	if err != nil {
		return nil, nil, "", "", err
	}
	name, rest, _ := strings.Cut(strings.TrimPrefix(path.Clean("/"+virtual), "/"), "/")
	for _, set := range sets {
		if set.Name == name {
			base, err := set.root(ctx, tree)
			return tree, set, base, path.Join(base, rest), err
		}
	}
	return nil, nil, "", "", &restic.Error{Code: restic.CodeNotFound}
}

// locate donne la date et le vrai chemin d'un fichier.
func (s *Service) locate(ctx context.Context, virtual string) (snapshot, real string, err error) {
	_, set, _, real, err := s.find(ctx, virtual)
	if err != nil {
		return "", "", err
	}
	return s.version(set), real, nil
}

func (s *Service) setEntry(tree *restic.Tree, set *Set) restic.Entry {
	version := s.version(set)
	e := restic.Entry{Name: set.Name, Path: "/" + set.Name, Type: "dir"}
	for _, date := range set.Dates {
		if date.ID == version {
			e.Modified = date.Time
		}
	}
	// Si le vrai dossier n'est pas encore connu, la taille le sera plus tard.
	if total, subdirs, known := tree.Total(version, set.knownBase()); known {
		e.Size, e.Children = total.Bytes, &subdirs
	}
	return e
}

func (s *Service) List(dir string) ([]restic.Entry, error) {
	if dir == "/" {
		tree, sets, err := s.openedSets()
		if err != nil {
			return nil, err
		}
		list := []restic.Entry{}
		for _, set := range sets {
			list = append(list, s.setEntry(tree, set))
		}
		return list, nil
	}
	ctx := context.Background()
	tree, set, base, real, err := s.find(ctx, dir)
	if err != nil {
		return nil, err
	}
	list, err := tree.List(ctx, s.version(set), real)
	if err != nil {
		return nil, err
	}
	return set.entries(base, list), nil
}

// Find renvoie null si l'élément n'existe pas dans la version affichée.
func (s *Service) Find(virtual string) (*restic.Entry, error) {
	if virtual == "/" {
		return &restic.Entry{Path: "/", Type: "dir"}, nil
	}
	ctx := context.Background()
	tree, set, base, real, err := s.find(ctx, virtual)
	if err != nil {
		return nil, err
	}
	if real == base {
		e := s.setEntry(tree, set)
		return &e, nil
	}
	e, err := tree.Find(ctx, s.version(set), real)
	var known *restic.Error
	if errors.As(err, &known) && known.Code == restic.CodeNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	e.Path = virtual
	return &e, nil
}

// part est ce qui est demandé dans un même ensemble.
type part struct {
	set      *Set
	snapshot string
	base     string
	whole    bool     // tout l'ensemble
	paths    []string // sinon, vrais chemins
}

// parts répartit des chemins par ensemble. « / » prend la dernière version de chacun,
// quelle que soit celle affichée.
func (s *Service) parts(ctx context.Context, paths []string) ([]*part, error) {
	tree, sets, err := s.openedSets()
	if err != nil {
		return nil, err
	}
	list := []*part{}
	for _, virtual := range paths {
		if virtual != "/" {
			continue
		}
		for _, set := range sets {
			base, err := set.root(ctx, tree)
			if err != nil {
				return nil, err
			}
			list = append(list, &part{set: set, snapshot: set.Dates[0].ID, base: base, whole: true})
		}
		return list, nil
	}
	bySet := map[*Set]*part{}
	for _, virtual := range paths {
		_, set, base, real, err := s.find(ctx, virtual)
		if err != nil {
			return nil, err
		}
		p := bySet[set]
		if p == nil {
			p = &part{set: set, snapshot: s.version(set), base: base}
			bySet[set] = p
			list = append(list, p)
		}
		p.whole = p.whole || strings.Count(path.Clean(virtual), "/") == 1
		p.paths = append(p.paths, real)
	}
	if len(list) == 0 {
		return nil, &restic.Error{Code: restic.CodeNotFound}
	}
	return list, nil
}

func (p *part) check(ctx context.Context, tree *restic.Tree) error {
	if p.whole {
		return nil
	}
	err := tree.CheckRestorable(ctx, p.snapshot, p.paths)
	var known *restic.Error
	if errors.As(err, &known) && known.Values["parent"] != "" {
		// Proposer le dossier parent, avec son chemin tel que l'interface le connaît.
		parent := known.Values["parent"]
		if p.base != "/" && !strings.HasPrefix(parent, p.base+"/") {
			parent = p.base
		}
		return &restic.Error{Code: known.Code, Details: known.Details, Values: map[string]string{"parent": p.set.virtual(p.base, parent)}}
	}
	return err
}

func (p *part) weigh(ctx context.Context, tree *restic.Tree) (restic.Total, bool) {
	if p.whole {
		total, _, known := tree.Total(p.snapshot, p.base)
		return total, known
	}
	return tree.Weigh(ctx, p.snapshot, p.paths)
}

func weighParts(ctx context.Context, tree *restic.Tree, parts []*part) (restic.Total, bool) {
	var sum restic.Total
	for _, p := range parts {
		total, known := p.weigh(ctx, tree)
		if !known {
			return restic.Total{}, false
		}
		sum.Bytes, sum.Files, sum.Dirs = sum.Bytes+total.Bytes, sum.Files+total.Files, sum.Dirs+total.Dirs
	}
	return sum, true
}

// folder est le dossier créé pour un ensemble.
func (p *part) folder() string {
	if runtime.GOOS == "windows" {
		return windowsName(p.set.Name)
	}
	return p.set.Name
}

// directly : une partie d'un seul ensemble est copiée telle quelle, sans dossier à son nom.
func directly(parts []*part) bool { return len(parts) == 1 && !parts[0].whole }

// Layout montre à l'avance ce qui sera créé dans le dossier daté.
func (s *Service) Layout(paths []string) ([]restic.Created, error) {
	ctx := context.Background()
	tree, _, err := s.openedSets()
	if err != nil {
		return nil, err
	}
	parts, err := s.parts(ctx, paths)
	if err != nil {
		return nil, err
	}
	if directly(parts) {
		return tree.Layout(ctx, parts[0].snapshot, parts[0].paths)
	}
	list := []restic.Created{}
	for _, p := range parts {
		list = append(list, restic.Created{Name: p.folder(), Type: "dir"})
	}
	return list, nil
}

// restoreParts copie chaque ensemble. Un ensemble en échec n'empêche pas de récupérer les autres,
// mais il est toujours signalé.
func restoreParts(ctx context.Context, tree *restic.Tree, parts []*part, target string, report func(restic.Progress)) restic.Result {
	if directly(parts) {
		return tree.Restore(ctx, parts[0].snapshot, parts[0].paths, target, report)
	}
	var total int64
	if len(parts) > 1 {
		// Le pourcentage porte sur l'ensemble de la copie : il faut le poids de chaque partie.
		for _, p := range parts {
			_ = tree.LoadIndex(ctx, p.snapshot)
		}
		sum, _ := weighParts(ctx, tree, parts)
		total = sum.Bytes
	}
	warnings := []restic.Warning{}
	var before int64
	var lastFailure *restic.Error
	failures := 0
	for i, p := range parts {
		if ctx.Err() != nil {
			return restic.Result{Status: restic.StatusCancelled, Warnings: []restic.Warning{}}
		}
		name := p.folder()
		dir := filepath.Join(target, name)
		if err := os.Mkdir(dir, 0o700); err != nil {
			return failure(writeError(err))
		}
		var partTotal int64
		follow := func(progress restic.Progress) {
			partTotal = progress.Total
			progress.Done += before
			progress.Total = max(total, before+progress.Total)
			progress.Verifying = progress.Verifying && i == len(parts)-1
			report(progress)
		}
		var result restic.Result
		if p.whole {
			result = tree.RestoreContents(ctx, p.snapshot, p.base, dir, follow)
		} else {
			result = tree.Restore(ctx, p.snapshot, p.paths, dir, follow)
		}
		before += partTotal
		for _, w := range result.Warnings {
			w.Item = name + "/" + strings.TrimPrefix(w.Item, "/")
			warnings = append(warnings, w)
		}
		switch result.Status {
		case restic.StatusCancelled:
			_ = os.Remove(dir) // seulement s'il est vide
			return result
		case restic.StatusFailed:
			_ = os.Remove(dir)
			if len(parts) == 1 || result.Failure.Code == restic.CodeDiskFull || result.Failure.Code == restic.CodeUnreachable {
				return result
			}
			failures++
			lastFailure = result.Failure
			warnings = append(warnings, restic.Warning{Item: name, Code: result.Failure.Code, Details: result.Failure.Details})
		}
	}
	switch {
	case failures == len(parts):
		return failure(lastFailure)
	case len(warnings) > 0:
		return restic.Result{Status: restic.StatusWarnings, Warnings: warnings}
	}
	return restic.Result{Status: restic.StatusDone, Warnings: warnings}
}

// LoadIndex répond quand tout ce qui concerne ces chemins a été lu.
func (s *Service) LoadIndex(paths []string) error {
	ctx := context.Background()
	tree, _, err := s.openedSets()
	if err != nil {
		return err
	}
	parts, err := s.parts(ctx, paths)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if err := tree.LoadIndex(ctx, p.snapshot); err != nil {
			return err
		}
	}
	return nil
}

// Weight : known est faux tant qu'une taille de dossier manque.
type Weight struct {
	restic.Total
	Known bool `json:"connu"`
}

func (s *Service) Weigh(paths []string) (Weight, error) {
	ctx := context.Background()
	tree, _, err := s.openedSets()
	if err != nil {
		return Weight{}, err
	}
	parts, err := s.parts(ctx, paths)
	if err != nil {
		return Weight{}, err
	}
	total, known := weighParts(ctx, tree, parts)
	if len(paths) == 1 && paths[0] == "/" {
		total.Dirs += int64(len(parts))
	}
	return Weight{total, known}, nil
}

// Found est le résultat d'une recherche.
type Found struct {
	Entries []restic.Entry `json:"elements"`
	Total   int            `json:"total"`
	Ready   bool           `json:"pret"`
}

const maxResults = 5000

// Search cherche dans l'ensemble affiché, ou dans tous depuis « Sauvegarde ».
func (s *Service) Search(dir, query string) (Found, error) {
	ctx := context.Background()
	tree, sets, err := s.openedSets()
	if err != nil {
		return Found{}, err
	}
	everywhere := dir == "/"
	if !everywhere {
		_, set, _, _, err := s.find(ctx, dir)
		if err != nil {
			return Found{}, err
		}
		sets = []*Set{set}
	}
	result := Found{Entries: []restic.Entry{}, Ready: true}
	for _, set := range sets {
		base, err := set.root(ctx, tree)
		if err != nil {
			return Found{}, err
		}
		if everywhere && restic.Matches(set.Name, query) {
			result.Entries = append(result.Entries, s.setEntry(tree, set))
			result.Total++
		}
		list, total, ready := tree.Search(s.version(set), base, query, max(0, maxResults-len(result.Entries)))
		if !ready {
			return Found{Entries: []restic.Entry{}}, nil
		}
		result.Entries = append(result.Entries, set.entries(base, list)...)
		result.Total += total
	}
	return result, nil
}
