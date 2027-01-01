package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"restaurateur-restic/internal/restic"
	"restaurateur-restic/internal/system"
)

// Location est un emplacement proposé. L'interface traduit Kind en nom et en icône.
type Location struct {
	Kind string `json:"genre"` // bureau, telechargements, documents, images, disque, reseau, autre
	Name string `json:"nom"`
	Path string `json:"chemin"`
	Free int64  `json:"libre"` // -1 si inconnu
	// Folder est le dossier qui sera créé ici, avec « (2) » si le nom est déjà pris.
	Folder string `json:"dossier"`
	// Problem est le code de ce qui empêche d'y récupérer quoi que ce soit, vide si tout va bien.
	Problem string `json:"probleme"`
	// Shown est le chemin affiché.
	Shown ShownPath `json:"trajet"`
}

// ShownPath part du dossier de l'utilisateur (« camille/Bureau/salut »), ou du début (« D:/Photos »).
// Known désigne un dossier que le système affiche en français alors que son vrai nom
// est par exemple « Desktop ».
type ShownPath struct {
	Before string `json:"avant"`
	Known  string `json:"connu"` // bureau, telechargements, documents, images ou vide
	After  string `json:"apres"`
}

// below donne le chemin de dir sous parent, vide si c'est parent lui-même.
func below(parent, dir string) (string, bool) {
	if parent == "" {
		return "", false
	}
	relative, err := filepath.Rel(parent, dir)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", false
	}
	if relative == "." {
		return "", true
	}
	return "/" + filepath.ToSlash(relative), true
}

type standardFolder struct{ kind, dir string }

func standardFolders() []standardFolder {
	return []standardFolder{
		{"bureau", system.Desktop()}, {"telechargements", system.Downloads()},
		{"documents", system.Documents()}, {"images", system.Pictures()},
	}
}

func shownPath(dir string) ShownPath {
	for _, k := range standardFolders() {
		if after, ok := below(k.dir, dir); ok {
			return ShownPath{strings.TrimSuffix(fromHome(filepath.Dir(k.dir)), "/") + "/", k.kind, after}
		}
	}
	return ShownPath{Before: fromHome(dir)}
}

func fromHome(dir string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if after, ok := below(home, dir); ok {
			return filepath.Base(home) + after
		}
	}
	return filepath.ToSlash(dir)
}

// Destinations est lu à l'ouverture de la fenêtre : le nom du dossier ne change plus ensuite.
type Destinations struct {
	Folder    string     `json:"dossier"`
	Locations []Location `json:"lieux"`
}

const (
	maxLocations = 4
	folderPrefix = "Fichiers récupérés "
)

func (s *Service) location(kind, name, dir, folder string) Location {
	free, err := system.FreeSpace(dir)
	if err != nil {
		free = -1
	}
	problem := ""
	if client, _, err := s.opened(); err == nil && inside(dir, client.Repository()) {
		problem = "destination_dans_sauvegarde"
	} else if !system.Writable(dir) {
		problem = "destination_refusee"
	}
	return Location{kind, name, dir, free, freeName(dir, folder), problem, shownPath(dir)}
}

// Locations propose des raccourcis : seulement des emplacements où l'on peut écrire, et
// jamais le disque de la sauvegarde.
func (s *Service) Locations() Destinations {
	return s.locations(system.ExternalDisks(), time.Now())
}

func (s *Service) locations(disks []system.Disk, now time.Time) Destinations {
	found := Destinations{Folder: folderPrefix + now.Format("2006-01-02 15h04"), Locations: []Location{}}
	client, _, err := s.opened()
	add := func(dir string) {
		if len(found.Locations) == maxLocations || dir == "" {
			return
		}
		if slices.ContainsFunc(found.Locations, func(l Location) bool { return l.Path == dir }) {
			return
		}
		// Le disque de la sauvegarde n'est pas un bon endroit où récupérer.
		if slices.ContainsFunc(disks, func(d system.Disk) bool { return d.Path == dir && err == nil && inside(client.Repository(), dir) }) {
			return
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return
		}
		kind, name := describe(dir, disks)
		if l := s.location(kind, name, dir, found.Folder); l.Problem == "" {
			found.Locations = append(found.Locations, l)
		}
	}
	// D'abord les derniers utilisés, puis les plus courants.
	prefs := s.prefs.get()
	for _, dir := range append(slices.Clone(prefs.Used), prefs.LastDestination) {
		add(dir)
	}
	add(system.Desktop())
	add(system.Downloads())
	for _, network := range []bool{false, true} {
		for _, d := range disks {
			if d.Network == network {
				add(d.Path)
			}
		}
	}
	add(system.Documents())
	add(system.Pictures())
	if home, err := os.UserHomeDir(); err == nil {
		add(home)
	}
	return found
}

// describe reconnaît les dossiers habituels et les disques, pour leur donner leur nom et leur icône.
func describe(dir string, disks []system.Disk) (kind, name string) {
	for _, k := range standardFolders() {
		if k.dir == dir {
			return k.kind, ""
		}
	}
	for _, d := range disks {
		if d.Path == dir && d.Network {
			return "reseau", d.Name
		} else if d.Path == dir {
			return "disque", d.Name
		}
	}
	if filepath.Dir(dir) == dir {
		return "autre", filepath.ToSlash(dir) // racine d'un disque : « D:/ »
	}
	return "autre", filepath.Base(dir)
}

// PickDestination renvoie null si l'utilisateur referme la fenêtre du système.
func (s *Service) PickDestination(title, button, folder string) (*Location, error) {
	dir, err := s.pickFolder(title, button, s.prefs.get().LastDestination)
	if err != nil || dir == "" {
		return nil, err
	}
	dir = filepath.Clean(dir)
	kind, name := describe(dir, system.ExternalDisks())
	l := s.location(kind, name, dir, folder)
	return &l, nil
}

// checkDestination contrôle le dossier choisi. needed vaut -1 si le poids n'est pas encore connu.
func (s *Service) checkDestination(dir string, needed int64) error {
	info, err := os.Stat(dir)
	if err != nil || !info.IsDir() {
		return &restic.Error{Code: "destination_absente", Details: fmt.Sprint(err)}
	}
	client, _, err := s.opened()
	if err != nil {
		return err
	}
	if inside(dir, client.Repository()) {
		return &restic.Error{Code: "destination_dans_sauvegarde"}
	}
	probe, err := os.CreateTemp(dir, ".restaurateur-essai-*")
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return &restic.Error{Code: "destination_refusee", Details: err.Error()}
		}
		return writeError(err)
	}
	probe.Close()
	_ = os.Remove(probe.Name())
	if free, err := system.FreeSpace(dir); err == nil && needed > free {
		return &restic.Error{Code: "place_insuffisante", Values: map[string]string{"manque": strconv.FormatInt(needed-free, 10)}}
	}
	return nil
}

func writeError(err error) error {
	return &restic.Error{Code: "destination_erreur", Details: err.Error()}
}

var numbered = regexp.MustCompile(` \(\d+\)$`)

// freeName ajoute « (2) », « (3) »… tant que le nom est pris à cet emplacement.
func freeName(parent, folder string) string {
	base := numbered.ReplaceAllString(folder, "")
	name := base
	for i := 2; i < 1000; i++ {
		if _, err := os.Lstat(filepath.Join(parent, name)); err != nil {
			break
		}
		name = fmt.Sprintf("%s (%d)", base, i)
	}
	return name
}

// createFolder crée exactement le dossier annoncé à l'écran, et jamais un dossier existant :
// os.Mkdir échoue s'il est déjà là.
func createFolder(parent, folder string) (string, error) {
	if !strings.HasPrefix(folder, folderPrefix) || strings.ContainsAny(folder, `/\:`) {
		return "", &restic.Error{Code: "destination_erreur", Details: folder}
	}
	dir := filepath.Join(parent, folder)
	// Des fichiers privés : lisibles seulement par la personne qui les récupère.
	err := os.Mkdir(dir, 0o700)
	if errors.Is(err, fs.ErrExist) {
		return "", &restic.Error{Code: "dossier_existe", Values: map[string]string{"dossier": freeName(parent, folder)}}
	}
	if err != nil {
		return "", writeError(err)
	}
	return dir, nil
}

// Restore contrôle la destination, crée le dossier annoncé puis lance la copie en arrière-plan.
func (s *Service) Restore(paths []string, destination, folder string) error {
	ctx := context.Background()
	_, tree, err := s.opened()
	if err != nil {
		return err
	}
	if s.busy() {
		return &restic.Error{Code: "occupe"}
	}
	parts, err := s.parts(ctx, paths)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if err := p.check(ctx, tree); err != nil {
			return err
		}
	}
	needed := int64(-1)
	if total, known := weighParts(ctx, tree, parts); known {
		needed = total.Bytes
	}
	if err := s.checkDestination(destination, needed); err != nil {
		return err
	}
	target, err := createFolder(destination, folder)
	if err != nil {
		return err
	}
	err = s.startJob(func(ctx context.Context, report func(restic.Progress)) (restic.Result, string) {
		s.prefs.update(func(p *Prefs) { p.useDestination(destination) })
		result := restoreParts(ctx, tree, parts, target, report)
		if result.Status == restic.StatusFailed || result.Status == restic.StatusCancelled {
			// N'efface le dossier que s'il est vide.
			if os.Remove(target) == nil {
				return result, ""
			}
		}
		return result, target
	})
	if err != nil {
		_ = os.Remove(target)
	}
	return err
}

func failure(err error) restic.Result {
	var e *restic.Error
	if !errors.As(err, &e) {
		e = &restic.Error{Code: restic.CodeUnknown, Details: err.Error()}
	}
	return restic.Result{Status: restic.StatusFailed, Warnings: []restic.Warning{}, Failure: e}
}
