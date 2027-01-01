// Package app relie l'interface au moteur restic.
package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"restaurateur-restic/internal/restic"
	"restaurateur-restic/internal/system"
)

// Host est ce que la fenêtre fournit au service ; remplacé par un faux dans les tests.
type Host interface {
	Emit(event string, data any)
	PickFolder(title, button, start string) (string, error)
	Quit()
}

// Service est appelé par l'interface. Aucune méthode ne renvoie le mot de passe.
type Service struct {
	host    Host
	binary  string
	workDir string

	mu       sync.Mutex
	client   *restic.Client
	tree     *restic.Tree
	sets     []*Set
	prefs    *preferences
	job      *job
	shown    string // dernier emplacement créé, seul chemin que l'interface peut faire ouvrir
	preview  *preview
	quitting bool
}

func NewService(host Host, binary, workDir string) *Service {
	return &Service{host: host, binary: binary, workDir: workDir, prefs: loadPreferences()}
}

// StartInfo est lu une fois au démarrage de l'interface.
type StartInfo struct {
	OS          string `json:"os"`
	Preferences Prefs  `json:"preferences"`
}

func (s *Service) Start() StartInfo {
	return StartInfo{OS: runtime.GOOS, Preferences: s.prefs.get()}
}

// SetPreferences enregistre l'affichage choisi.
func (s *Service) SetPreferences(view string, treeWidth int, treeVisible *bool) {
	s.prefs.update(func(p *Prefs) { p.View, p.TreeWidth, p.TreeVisible = view, treeWidth, treeVisible })
}

func (s *Service) PickRepository(title, button string) (string, error) {
	return s.pickFolder(title, button, "")
}

// pickFolder renvoie un chemin vide si la personne annule.
func (s *Service) pickFolder(title, button, start string) (string, error) {
	// Sous Windows, la fenêtre ne s'ouvre pas si le dossier de départ n'existe plus.
	if _, err := os.Stat(start); err != nil {
		start = ""
	}
	dir, err := s.host.PickFolder(title, button, start)
	// Sous Windows, Wails signale l'annulation par une erreur. Son type est interne à Wails :
	// seul le texte permet de la reconnaître.
	if err != nil && strings.Contains(err.Error(), "cancelled by user") {
		return "", nil
	}
	return dir, err
}

// CheckRepository renvoie les dépôts trouvés dans ce dossier ou juste en dessous.
func (s *Service) CheckRepository(dir string) ([]string, error) { return restic.Detect(dir) }

// Open ouvre la sauvegarde et la mémorise, sans le mot de passe.
func (s *Service) Open(repository, password string) ([]*Set, error) {
	sets, err := s.open(repository, password)
	if err == nil {
		s.prefs.update(func(p *Prefs) { p.remember(repository) })
	}
	return sets, err
}

func (s *Service) open(repository, password string) ([]*Set, error) {
	// restic accepterait aussi une adresse (« sftp: », « rest: »…) : n'ouvrir qu'un vrai dossier.
	repository, err := filepath.Abs(repository)
	if err != nil || !restic.IsRepository(repository) {
		return nil, &restic.Error{Code: restic.CodeNotRepository}
	}
	client := restic.NewClient(s.binary, s.workDir, repository, password)
	sources, err := client.Sources(context.Background())
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return nil, &restic.Error{Code: "sauvegarde_vide"}
	}
	s.mu.Lock()
	previous := s.tree
	sets := newSets(sources)
	s.client, s.tree, s.sets, s.preview = client, restic.NewTree(client, len(sets)), sets, nil
	s.mu.Unlock()
	if previous != nil {
		previous.Close()
	}
	return sets, nil
}

// closeBackup abandonne toute référence au mot de passe.
func (s *Service) closeBackup() error {
	if s.busy() {
		return &restic.Error{Code: "occupe"}
	}
	s.mu.Lock()
	tree := s.tree
	s.client, s.tree, s.sets, s.preview = nil, nil, nil, nil
	s.mu.Unlock()
	if tree != nil {
		tree.Close()
	}
	return nil
}

// StopAndClose annule la copie en cours, attend son arrêt, puis ferme la sauvegarde.
func (s *Service) StopAndClose() error {
	s.stopJob()
	return s.closeBackup()
}

func (s *Service) opened() (*restic.Client, *restic.Tree, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tree == nil {
		return nil, nil, &restic.Error{Code: "fermee"}
	}
	return s.client, s.tree, nil
}

// OpenShown montre le dernier dossier restauré.
func (s *Service) OpenShown() error {
	s.mu.Lock()
	target := s.shown
	s.mu.Unlock()
	if target == "" {
		return nil
	}
	if _, err := os.Stat(target); err != nil {
		return &restic.Error{Code: "emplacement_absent", Details: err.Error()}
	}
	return system.OpenFolder(target)
}

// busy dit si une copie est en cours.
func (s *Service) busy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.job != nil
}

// CanClose est interrogé à la fermeture de la fenêtre.
func CanClose(s *Service) bool {
	s.mu.Lock()
	busy := s.job != nil && !s.quitting
	s.mu.Unlock()
	if busy {
		s.host.Emit("demande-fermeture", nil)
	}
	return !busy
}

// QuitAnyway est appelé après confirmation : la copie en cours est annulée proprement.
func (s *Service) QuitAnyway() {
	s.mu.Lock()
	s.quitting = true
	s.mu.Unlock()
	s.stopJob()
	s.host.Quit()
}

// Shutdown arrête restic et efface tout ce qui est temporaire.
func Shutdown(s *Service) {
	s.stopJob()
	_ = s.closeBackup()
	removeWorkDir(s.workDir)
}

func (s *Service) stopJob() {
	s.mu.Lock()
	j := s.job
	s.mu.Unlock()
	if j == nil {
		return
	}
	j.cancel()
	select {
	case <-j.done:
	case <-time.After(6 * time.Second):
	}
}

func samePath(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(x, y)
}

// inside compare les dossiers eux-mêmes et non leur texte : liens symboliques,
// majuscules et chemins équivalents sont ainsi pris en compte.
func inside(dir, container string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	if real, err = filepath.Abs(real); err != nil {
		return false
	}
	for {
		if samePath(real, container) {
			return true
		}
		parent := filepath.Dir(real)
		if parent == real {
			return false
		}
		real = parent
	}
}
