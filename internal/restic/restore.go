package restic

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// États de fin possibles.
const (
	StatusDone      = "reussie"
	StatusWarnings  = "avertissements"
	StatusCancelled = "annulee"
	StatusFailed    = "echouee"
)

// Progress décrit l'avancement d'une copie.
type Progress struct {
	Done      int64 `json:"fait"`
	Total     int64 `json:"total"`
	Verifying bool  `json:"verification"`
}

// Warning est un élément qui n'a pas été restauré parfaitement.
type Warning struct {
	Item    string `json:"element"`
	Code    string `json:"code"`
	Details string `json:"details"`
}

// Result ne vaut StatusDone que si tout a été copié et vérifié.
type Result struct {
	Status   string    `json:"etat"`
	Warnings []Warning `json:"avertissements"`
	Failure  *Error    `json:"erreur,omitempty"`
}

type restorePlan struct {
	root     string   // dossier de la sauvegarde servant de racine
	includes []string // chemins relatifs à root ; vide = tout le dossier
}

// plan choisit la racine commune et les filtres. Aucun filtre si tout le dossier est pris.
func (t *Tree) plan(ctx context.Context, snapshot string, paths []string) (restorePlan, error) {
	items := topmost(paths)
	if len(items) == 0 {
		return restorePlan{}, &Error{Code: CodeNotFound}
	}
	if items[0] == "/" {
		return restorePlan{root: "/"}, nil
	}
	root := commonRoot(items)
	if children, err := t.List(ctx, snapshot, root); err == nil && len(items) > 1 && len(items) == len(children) {
		all := true
		for _, p := range items {
			all = all && path.Dir(p) == root
		}
		if all {
			return restorePlan{root: root}, nil
		}
	}
	plan := restorePlan{root: root}
	for _, p := range items {
		relative := "/" + strings.TrimPrefix(strings.TrimPrefix(p, root), "/")
		if hasNewline(relative) {
			parent := p
			for hasNewline(parent) {
				parent = path.Dir(parent)
			}
			return restorePlan{}, &Error{Code: CodeNewline, Values: map[string]string{"parent": parent}}
		}
		plan.includes = append(plan.includes, relative)
	}
	return plan, nil
}

// commonRoot donne le dossier à partir duquel la copie recrée l'arborescence.
func commonRoot(items []string) string {
	root := path.Dir(items[0])
	for _, p := range items {
		for dir := path.Dir(p); root != "/" && dir != root && !strings.HasPrefix(dir, root+"/"); {
			root = path.Dir(root)
		}
	}
	return root
}

// Created donne les éléments que la copie créera directement dans le dossier de destination.
type Created struct {
	Name string `json:"nom"`
	Type string `json:"type"`
}

// Layout répond avec la même logique que la copie : des éléments pris dans des dossiers
// différents y sont rangés dans leurs dossiers d'origine.
func (t *Tree) Layout(ctx context.Context, snapshot string, paths []string) ([]Created, error) {
	items := topmost(paths)
	if len(items) == 0 {
		return nil, &Error{Code: CodeNotFound}
	}
	root, seen, list := commonRoot(items), map[string]bool{}, []Created{}
	for _, p := range items {
		name, _, nested := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(p, root), "/"), "/")
		if seen[name] {
			continue
		}
		seen[name] = true
		kind := "dir"
		if !nested {
			e, err := t.Find(ctx, snapshot, p)
			if err != nil {
				return nil, err
			}
			kind = e.Type
		}
		list = append(list, Created{name, kind})
	}
	return list, nil
}

// CheckRestorable signale avant de commencer une sélection impossible à transmettre à restic.
func (t *Tree) CheckRestorable(ctx context.Context, snapshot string, paths []string) error {
	_, err := t.plan(ctx, snapshot, paths)
	return err
}

// Restore copie des éléments dans target, un dossier neuf, puis contrôle le résultat.
func (t *Tree) Restore(ctx context.Context, snapshot string, paths []string, target string, onProgress func(Progress)) Result {
	plan, err := t.plan(ctx, snapshot, paths)
	if err != nil {
		return failed(err)
	}
	return t.restore(ctx, snapshot, plan, target, onProgress)
}

// RestoreContents copie tout le contenu d'un dossier directement dans target.
func (t *Tree) RestoreContents(ctx context.Context, snapshot, dir, target string, onProgress func(Progress)) Result {
	return t.restore(ctx, snapshot, restorePlan{root: dir}, target, onProgress)
}

func (t *Tree) restore(ctx context.Context, snapshot string, plan restorePlan, target string, onProgress func(Progress)) Result {
	args := []string{snapshot + ":" + plan.root, "--target", target, "--verify"}
	if len(plan.includes) > 0 {
		file, err := t.writeIncludes(plan.includes)
		if err != nil {
			return failed(&Error{Code: CodeUnknown, Details: err.Error()})
		}
		defer os.Remove(file)
		args = append(args, "--include-file", file)
	}

	collector := newCollector()
	summary := false
	err := t.client.run(ctx, func(line []byte) error {
		var m message
		if json.Unmarshal(line, &m) != nil {
			return nil
		}
		switch m.Type {
		case "status":
			onProgress(Progress{Done: m.BytesRestored, Total: m.TotalBytes, Verifying: m.TotalBytes > 0 && m.BytesRestored >= m.TotalBytes})
		case "summary":
			summary = true
		}
		return nil
	}, func(m message) { collector.add(m.Item, m.Error.Message) }, "restore", args...)

	var failure *Error
	if errors.As(err, &failure) {
		switch {
		case failure.Code == CodeCancelled:
			return Result{Status: StatusCancelled, Warnings: []Warning{}}
		case collector.diskFull:
			return failed(&Error{Code: CodeDiskFull, Details: failure.Details})
		case failure.Code == CodeUnreachable || !summary || (len(collector.list) == 0 && !collector.ignored):
			return failed(failure)
		}
	} else if err != nil {
		return failed(err)
	}

	// restic réussit même si un filtre ne correspond à rien : on vérifie chaque élément demandé.
	for _, relative := range plan.includes {
		if _, err := os.Lstat(filepath.Join(target, filepath.FromSlash(relative))); err != nil {
			collector.warn(relative, CodeNotCopied, err.Error())
		}
	}
	if runtime.GOOS == "windows" {
		t.warnInvalidNames(ctx, snapshot, plan, collector)
	}
	if len(collector.list) == 0 {
		return Result{Status: StatusDone, Warnings: []Warning{}}
	}
	if isEmpty(target) {
		w := collector.list[0]
		return failed(&Error{Code: w.Code, Details: w.Item + " : " + w.Details})
	}
	return Result{Status: StatusWarnings, Warnings: collector.list}
}

// warnInvalidNames : restic peut écrire « a:b » dans un flux caché de « a » sans rien dire.
func (t *Tree) warnInvalidNames(ctx context.Context, snapshot string, plan restorePlan, c *collector) {
	if err := t.LoadIndex(ctx, snapshot); err != nil {
		c.warn("", CodeUnknown, err.Error())
		return
	}
	x := t.loaded(snapshot)
	if x == nil {
		return
	}
	for _, dir := range x.order {
		for _, e := range x.children[dir] {
			relative, inside := relativeTo(plan.root, e.Path)
			if inside && plan.contains(relative) && InvalidOnWindows(e.Name) {
				c.warn(relative, CodeInvalidName, "")
			}
		}
	}
}

func relativeTo(root, p string) (string, bool) {
	if root == "/" {
		return p, true
	}
	rest, inside := strings.CutPrefix(p, root+"/")
	return "/" + rest, inside
}

func (p restorePlan) contains(relative string) bool {
	if len(p.includes) == 0 {
		return true
	}
	for _, i := range p.includes {
		if relative == i || strings.HasPrefix(relative, i+"/") {
			return true
		}
	}
	return false
}

func (t *Tree) writeIncludes(paths []string) (string, error) {
	file, err := os.CreateTemp(t.client.workDir, "selection-*.txt")
	if err != nil {
		return "", err
	}
	defer file.Close()
	lines := make([]string, len(paths))
	for i, p := range paths {
		lines[i] = includeLine(p, runtime.GOOS == "windows")
	}
	_, err = file.WriteString(strings.Join(lines, "\n") + "\n")
	return file.Name(), err
}

func failed(err error) Result {
	var e *Error
	if !errors.As(err, &e) {
		e = &Error{Code: CodeUnknown, Details: err.Error()}
	}
	return Result{Status: StatusFailed, Warnings: []Warning{}, Failure: e}
}

func isEmpty(dir string) bool {
	list, err := os.ReadDir(dir)
	return err != nil || len(list) == 0
}

// collector garde une seule ligne par élément : restic répète la même erreur à chaque bloc.
type collector struct {
	list     []Warning
	position map[string]int
	diskFull bool
	ignored  bool
}

func newCollector() *collector { return &collector{list: []Warning{}, position: map[string]int{}} }

func (c *collector) add(item, text string) {
	if ownerError(text) {
		c.ignored = true
		return
	}
	code := explain(text)
	c.diskFull = c.diskFull || code == CodeDiskFull
	c.warn(item, code, text)
}

func (c *collector) warn(item, code, details string) {
	if i, known := c.position[item]; known {
		// Une perte de contenu prime sur un simple attribut manquant.
		if c.list[i].Code == CodeMetadata {
			c.list[i] = Warning{item, code, details}
		}
		return
	}
	c.position[item] = len(c.list)
	c.list = append(c.list, Warning{item, code, details})
}
