package restic

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// IsRepository contrôle la structure d'un dépôt sans rien ouvrir ni écrire.
func IsRepository(dir string) bool {
	if info, err := os.Stat(filepath.Join(dir, "config")); err != nil || info.IsDir() {
		return false
	}
	for _, name := range []string{"data", "keys", "snapshots"} {
		if info, err := os.Stat(filepath.Join(dir, name)); err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// Detect cherche un dépôt dans le dossier donné, sinon dans ses enfants directs.
func Detect(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, accessError(err)
	}
	if !info.IsDir() {
		return nil, &Error{Code: "pas_un_dossier"}
	}
	if IsRepository(dir) {
		return []string{dir}, nil
	}
	children, err := os.ReadDir(dir)
	if err != nil {
		return nil, accessError(err)
	}
	found := []string{}
	for _, child := range children {
		if full := filepath.Join(dir, child.Name()); IsRepository(full) {
			found = append(found, full)
		}
	}
	if len(found) == 0 {
		return nil, &Error{Code: CodeNotRepository}
	}
	return found, nil
}

func accessError(err error) error {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return &Error{Code: "dossier_absent", Details: err.Error()}
	case errors.Is(err, fs.ErrPermission):
		return &Error{Code: "lecture_refusee", Details: err.Error()}
	}
	return &Error{Code: CodeUnreachable, Details: err.Error()}
}

// Snapshot est une date de sauvegarde.
type Snapshot struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	Hostname string    `json:"hostname"`
	Paths    []string  `json:"paths"`
}

// Source regroupe les dates d'une même machine et des mêmes chemins, de la plus récente à la plus ancienne.
type Source struct {
	Machine string     `json:"machine"`
	Paths   []string   `json:"chemins"`
	Dates   []Snapshot `json:"dates"`
}

// Sources ouvre le dépôt et liste ses dates.
func (c *Client) Sources(ctx context.Context) ([]Source, error) {
	var raw []byte
	err := c.run(ctx, func(line []byte) error {
		raw = append(raw, line...)
		return nil
	}, nil, "snapshots")
	if err != nil {
		return nil, err
	}
	var snapshots []Snapshot
	if err := json.Unmarshal(raw, &snapshots); err != nil {
		return nil, &Error{Code: CodeUnknown, Details: err.Error()}
	}
	return group(snapshots), nil
}

func group(snapshots []Snapshot) []Source {
	sort.SliceStable(snapshots, func(i, j int) bool { return snapshots[i].Time.After(snapshots[j].Time) })
	sources := []Source{}
	position := map[string]int{}
	for _, s := range snapshots {
		paths := append([]string{}, s.Paths...)
		sort.Strings(paths)
		key := s.Hostname + "\x00" + strings.Join(paths, "\x00")
		i, known := position[key]
		if !known {
			i = len(sources)
			position[key] = i
			sources = append(sources, Source{Machine: s.Hostname, Paths: paths})
		}
		sources[i].Dates = append(sources[i].Dates, s)
	}
	return sources
}
