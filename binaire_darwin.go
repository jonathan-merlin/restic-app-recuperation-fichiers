package main

import (
	"os"
	"path/filepath"
)

// resticBinary : restic est livré à côté du programme, dans Contents/MacOS.
func resticBinary(string) (string, error) {
	self, err := os.Executable()
	if err != nil {
		return "", err
	}
	if self, err = filepath.EvalSymlinks(self); err != nil {
		return "", err
	}
	binary := filepath.Join(filepath.Dir(self), "restic")
	_, err = os.Stat(binary)
	return binary, err
}
