package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
)

func PrepareCommand(*exec.Cmd) {}

func Interrupt(p *os.Process) error { return p.Signal(os.Interrupt) }

func ProcessAlive(pid int) bool {
	err := syscall.Kill(pid, 0)
	return err == nil || err == syscall.EPERM
}

// FreeSpace donne l'espace réellement disponible pour l'utilisateur.
func FreeSpace(dir string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}

// Writable dit si l'on peut créer des fichiers dans ce dossier, sans rien y écrire.
func Writable(dir string) bool {
	const write, enter = 0x2, 0x1
	return syscall.Access(dir, write|enter) == nil
}

func home(name string) string {
	dir, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, name)
}

func Desktop() string   { return home("Desktop") }
func Downloads() string { return home("Downloads") }
func Documents() string { return home("Documents") }
func Pictures() string  { return home("Pictures") }

func ExternalDisks() []Disk {
	const readOnly, local, hidden = 0x1, 0x1000, 0x100000 // MNT_RDONLY, MNT_LOCAL, MNT_DONTBROWSE
	volumes, _ := os.ReadDir("/Volumes")
	disks := []Disk{}
	for _, v := range volumes {
		full := filepath.Join("/Volumes", v.Name())
		var s syscall.Statfs_t
		// Le disque interne apparaît ici sous forme de lien symbolique.
		if v.Type()&os.ModeSymlink != 0 || strings.HasPrefix(v.Name(), ".") || syscall.Statfs(full, &s) != nil {
			continue
		}
		if mount := cString(s.Mntonname[:]); mount != full || s.Flags&(readOnly|hidden) != 0 {
			continue
		}
		disks = append(disks, Disk{Name: v.Name(), Path: full, Network: s.Flags&local == 0})
	}
	return disks
}

func cString(raw []int8) string {
	b := []byte{}
	for _, c := range raw {
		if c == 0 {
			break
		}
		b = append(b, byte(c))
	}
	return string(b)
}

// OpenFolder montre le contenu d'un dossier dans le Finder.
func OpenFolder(dir string) error { return exec.Command("/usr/bin/open", "-a", "Finder", dir).Run() }

// WebViewInstalled : le moteur web fait partie de macOS.
func WebViewInstalled() bool { return true }

func Alert(title, text string) {
	script := `on run argv
display alert (item 1 of argv) message (item 2 of argv) as critical
end run`
	_ = exec.Command("/usr/bin/osascript", "-e", script, title, text).Run()
}
