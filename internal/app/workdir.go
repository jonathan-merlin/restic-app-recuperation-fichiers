package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"restaurateur-restic/internal/system"
)

const workPrefix = "restaurateur-restic-"

// NewWorkDir crée un dossier temporaire privé, après avoir supprimé les restes d'un arrêt brutal.
func NewWorkDir() (string, error) {
	leftovers, _ := filepath.Glob(filepath.Join(os.TempDir(), workPrefix+"*"))
	for _, dir := range leftovers {
		number, _, _ := strings.Cut(strings.TrimPrefix(filepath.Base(dir), workPrefix), "-")
		if pid, err := strconv.Atoi(number); err == nil && !system.ProcessAlive(pid) {
			_ = os.RemoveAll(dir)
		}
	}
	return os.MkdirTemp("", fmt.Sprintf("%s%d-*", workPrefix, os.Getpid()))
}

// removeWorkDir insiste un peu : sous Windows, un programme qui se ferme garde ses fichiers ouverts un instant.
func removeWorkDir(dir string) {
	if !strings.HasPrefix(filepath.Base(dir), workPrefix) {
		return
	}
	for i := 0; i < 20; i++ {
		if os.RemoveAll(dir) == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}
