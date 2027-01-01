package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
)

// Prefs ne contient jamais de mot de passe.
type Prefs struct {
	View            string   `json:"affichage"`
	TreeWidth       int      `json:"largeurArbre"`
	TreeVisible     *bool    `json:"arbreVisible"`
	Recent          []string `json:"recents"`
	LastDestination string   `json:"derniereDestination"`
	// Used va de l'emplacement le plus récent au plus ancien.
	Used []string `json:"emplacements"`
}

func (p *Prefs) useDestination(dir string) {
	// Plus que les 4 affichés : certains peuvent être sur un disque débranché.
	list := []string{dir}
	for _, u := range p.Used {
		if u != dir && len(list) < 20 {
			list = append(list, u)
		}
	}
	p.Used = list
	p.LastDestination = dir
}

func (p *Prefs) remember(repository string) {
	list := []string{repository}
	for _, r := range p.Recent {
		if r != repository && len(list) < 5 {
			list = append(list, r)
		}
	}
	p.Recent = list
}

type preferences struct {
	mu   sync.Mutex
	file string
	data Prefs
}

func loadPreferences() *preferences {
	p := &preferences{data: Prefs{Recent: []string{}}}
	dir, err := os.UserConfigDir()
	if err != nil {
		return p
	}
	// Ancien nom de l'application, gardé pour ne pas perdre les préférences existantes.
	p.file = filepath.Join(dir, "Restaurateur restic", "preferences.json")
	if raw, err := os.ReadFile(p.file); err == nil {
		_ = json.Unmarshal(raw, &p.data)
	}
	if p.data.Recent == nil {
		p.data.Recent = []string{}
	}
	return p
}

func (p *preferences) get() Prefs {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.data
}

// update ignore les erreurs d'écriture : l'application fonctionne sans préférences.
func (p *preferences) update(change func(*Prefs)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	change(&p.data)
	if p.file == "" {
		return
	}
	raw, _ := json.MarshalIndent(p.data, "", "  ")
	_ = os.MkdirAll(filepath.Dir(p.file), 0o700)
	tmp := p.file + ".tmp"
	if os.WriteFile(tmp, raw, 0o600) == nil {
		_ = os.Rename(tmp, p.file)
	}
}
