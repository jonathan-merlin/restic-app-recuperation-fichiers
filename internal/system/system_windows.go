package system

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
)

// PrepareCommand évite l'apparition d'une console noire.
func PrepareCommand(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

// Interrupt : Windows ne sait pas envoyer d'interruption à un processus sans console.
func Interrupt(p *os.Process) error { return p.Kill() }

func ProcessAlive(pid int) bool {
	const queryLimited, stillActive = 0x1000, 259
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return err == syscall.ERROR_ACCESS_DENIED
	}
	defer syscall.CloseHandle(h)
	var code uint32
	return syscall.GetExitCodeProcess(h, &code) == nil && code == stillActive
}

func FreeSpace(dir string) (int64, error) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, err
	}
	var free uint64
	ok, _, err := kernel32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&free)), 0, 0)
	if ok == 0 {
		return 0, err
	}
	return int64(free), nil
}

// Writable : Windows ne donne pas de réponse fiable sans écrire. Le vrai contrôle a lieu avant la copie.
func Writable(string) bool { return true }

// knownFolder suit les dossiers déplacés, par exemple un Bureau synchronisé par OneDrive.
func knownFolder(id syscall.GUID, fallback string) string {
	var p *uint16
	r, _, _ := shell32.NewProc("SHGetKnownFolderPath").Call(uintptr(unsafe.Pointer(&id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if p != nil {
		defer ole32.NewProc("CoTaskMemFree").Call(uintptr(unsafe.Pointer(p)))
	}
	if r != 0 || p == nil {
		dir, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return filepath.Join(dir, fallback)
	}
	return syscall.UTF16ToString(unsafe.Slice(p, length(p)))
}

func length(p *uint16) int {
	n := 0
	for ; *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0; n++ {
	}
	return n
}

func Desktop() string {
	return knownFolder(syscall.GUID{Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C, Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41}}, "Desktop")
}

func Downloads() string {
	return knownFolder(syscall.GUID{Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565, Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B}}, "Downloads")
}

func Documents() string {
	return knownFolder(syscall.GUID{Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF, Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7}}, "Documents")
}

func Pictures() string {
	return knownFolder(syscall.GUID{Data1: 0x33E28130, Data2: 0x4E1E, Data3: 0x4676, Data4: [8]byte{0x83, 0x5A, 0x98, 0x39, 0x5C, 0x3B, 0xC3, 0xBB}}, "Pictures")
}

func ExternalDisks() []Disk {
	const fixed, removable, remote = 3, 2, 4
	mask, _, _ := kernel32.NewProc("GetLogicalDrives").Call()
	disks := []Disk{}
	for i := 0; i < 26; i++ {
		if mask&(1<<i) == 0 {
			continue
		}
		letter := string(rune('A'+i)) + ":"
		root := letter + `\`
		if root == filepath.VolumeName(os.Getenv("SystemRoot"))+`\` {
			continue
		}
		p, _ := syscall.UTF16PtrFromString(root)
		kind, _, _ := kernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(p)))
		if kind != fixed && kind != removable && kind != remote {
			continue
		}
		if _, err := FreeSpace(root); err != nil {
			continue // lecteur de cartes vide, partage déconnecté
		}
		name := make([]uint16, 261)
		kernel32.NewProc("GetVolumeInformationW").Call(uintptr(unsafe.Pointer(p)), uintptr(unsafe.Pointer(&name[0])), 261, 0, 0, 0, 0, 0)
		label := syscall.UTF16ToString(name)
		if label == "" {
			label = letter
		} else {
			label += " (" + letter + ")"
		}
		disks = append(disks, Disk{Name: label, Path: root, Network: kind == remote})
	}
	return disks
}

// explorer renvoie toujours un code d'erreur, même en cas de succès : on ignore son résultat.
func explorer(line string) error {
	cmd := exec.Command(filepath.Join(os.Getenv("SystemRoot"), "explorer.exe"))
	cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: "explorer.exe " + line}
	if err := cmd.Start(); err != nil {
		return err
	}
	go cmd.Wait()
	return nil
}

func OpenFolder(dir string) error { return explorer(`"` + dir + `"`) }

// WebViewInstalled cherche WebView2, sur lequel repose toute l'interface. Lecture seule du registre.
func WebViewInstalled() bool {
	const client = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	places := []struct {
		root syscall.Handle
		path string
	}{
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + client},
		{syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\` + client},
		{syscall.HKEY_CURRENT_USER, `Software\` + client},
	}
	for _, place := range places {
		var key syscall.Handle
		p, _ := syscall.UTF16PtrFromString(place.path)
		if syscall.RegOpenKeyEx(place.root, p, 0, syscall.KEY_READ, &key) != nil {
			continue
		}
		var kind uint32
		buffer := make([]uint16, 128)
		size := uint32(len(buffer) * 2)
		name, _ := syscall.UTF16PtrFromString("pv")
		err := syscall.RegQueryValueEx(key, name, nil, &kind, (*byte)(unsafe.Pointer(&buffer[0])), &size)
		syscall.RegCloseKey(key)
		if version := syscall.UTF16ToString(buffer); err == nil && version != "" && version != "0.0.0.0" {
			return true
		}
	}
	return false
}

// Alert affiche un message sans passer par l'interface web.
func Alert(title, text string) {
	const iconError = 0x10
	t, _ := syscall.UTF16PtrFromString(title)
	m, _ := syscall.UTF16PtrFromString(text)
	user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), iconError)
}
