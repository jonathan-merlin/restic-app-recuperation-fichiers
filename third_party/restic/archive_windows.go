// Package resticbin embarque l'archive officielle de restic dans le programme Windows.
package resticbin

import _ "embed"

//go:embed restic_0.20.0_windows_amd64.zip
var Archive []byte
