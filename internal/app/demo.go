package app

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"os"
	"path/filepath"

	"restaurateur-restic/internal/restic"
)

// Fausse sauvegarde livrée avec l'application, fabriquée par scripts/creer-demo.sh.
// Son mot de passe n'est pas un secret : elle ne contient que des fichiers fictifs.
//
//go:embed demo.zip
var demoArchive []byte

const demoPassword = "demo"

// OpenDemo ouvre la fausse sauvegarde depuis le dossier temporaire, effacé à la fermeture.
// Elle n'entre pas dans les derniers dossiers utilisés.
func (s *Service) OpenDemo() ([]*Set, error) {
	dir := filepath.Join(s.workDir, "demo")
	if err := extractDemo(dir); err != nil {
		return nil, &restic.Error{Code: "demo_impossible", Details: err.Error()}
	}
	return s.open(dir, demoPassword)
}

func extractDemo(dir string) error {
	s, err := zip.NewReader(bytes.NewReader(demoArchive), int64(len(demoArchive)))
	if err != nil {
		return err
	}
	// Repartir de zéro : une extraction interrompue laisserait une sauvegarde incomplète.
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.CopyFS(dir, s)
}
