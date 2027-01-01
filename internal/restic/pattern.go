package restic

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// includeLine transforme un chemin (commençant par « / ») en ligne pour --include-file.
// Le « / » initial ancre le motif : sans lui, un homonyme dans un sous-dossier serait aussi restauré.
func includeLine(p string, windows bool) string {
	var b strings.Builder
	for _, r := range p {
		switch r {
		case '*', '?', '[':
			b.WriteString("[" + string(r) + "]")
		case '$':
			// restic remplace les variables d'environnement dans ce fichier.
			b.WriteString("$$")
		case '\\':
			if windows {
				b.WriteRune(r)
			} else {
				b.WriteString(`\\`)
			}
		default:
			b.WriteRune(r)
		}
	}
	line := b.String()
	// restic retire les espaces en fin de ligne : on protège le dernier par une classe de caractères.
	if last, size := utf8.DecodeLastRuneInString(line); unicode.IsSpace(last) {
		line = line[:len(line)-size] + "[" + string(last) + "]"
	}
	return line
}

// hasNewline : un tel nom ne peut pas être écrit dans un fichier lu ligne par ligne.
func hasNewline(p string) bool { return strings.ContainsAny(p, "\n") }

// InvalidOnWindows dit si Windows refuse ce nom de fichier.
func InvalidOnWindows(name string) bool {
	if strings.ContainsAny(name, `<>:"/\|?*`) || strings.HasSuffix(name, ".") || strings.HasSuffix(name, " ") {
		return true
	}
	for _, r := range name {
		if r < 32 {
			return true
		}
	}
	base, _, _ := strings.Cut(strings.ToUpper(name), ".")
	switch base = strings.TrimSpace(base); base {
	case "CON", "PRN", "AUX", "NUL":
		return true
	}
	return len(base) == 4 && (strings.HasPrefix(base, "COM") || strings.HasPrefix(base, "LPT")) && base[3] >= '1' && base[3] <= '9'
}
