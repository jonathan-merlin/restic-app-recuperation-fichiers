// Package system regroupe ce qui dépend du système d'exploitation.
package system

// Disk est un disque externe ou un partage réseau branché.
type Disk struct {
	Name string
	Path string
	// Network : partage réseau, et non un disque branché.
	Network bool
}
