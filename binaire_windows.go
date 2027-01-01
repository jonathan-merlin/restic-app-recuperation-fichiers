package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	resticbin "restaurateur-restic/third_party/restic"
)

// resticBinary extrait restic du .exe vers le dossier temporaire privé.
func resticBinary(workDir string) (string, error) {
	archive, err := zip.NewReader(bytes.NewReader(resticbin.Archive), int64(len(resticbin.Archive)))
	if err != nil {
		return "", err
	}
	for _, f := range archive.File {
		if !strings.HasSuffix(f.Name, ".exe") {
			continue
		}
		in, err := f.Open()
		if err != nil {
			return "", err
		}
		defer in.Close()
		target := filepath.Join(workDir, "restic.exe")
		out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o700)
		if err != nil {
			return "", err
		}
		_, err = io.Copy(out, in)
		if closeErr := out.Close(); err == nil {
			err = closeErr
		}
		return target, err
	}
	return "", errors.New("restic.exe absent de l'archive")
}
