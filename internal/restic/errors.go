package restic

import (
	"fmt"
	"strings"
)

// Codes d'erreur stables. L'interface les transforme en phrases (voir frontend/textes.json).
const (
	CodeNotRepository = "pas_une_sauvegarde"
	CodeBadPassword   = "mot_de_passe"
	CodeUnreachable   = "sauvegarde_inaccessible"
	CodeDamaged       = "sauvegarde_abimee"
	CodeDiskFull      = "disque_plein"
	CodeWriteDenied   = "ecriture_refusee"
	CodeNotFound      = "introuvable"
	CodeCancelled     = "annule"
	CodeNewline       = "retour_ligne"
	CodeVerify        = "verification"
	CodeMetadata      = "attributs"
	CodeInvalidName   = "nom_invalide"
	CodeNotCopied     = "non_copie"
	CodeUnknown       = "inconnue"
)

// Error est une erreur affichable : un code traduit par l'interface et des détails techniques.
type Error struct {
	Code    string            `json:"code"`
	Details string            `json:"details,omitempty"`
	Values  map[string]string `json:"valeurs,omitempty"`
}

func (e *Error) Error() string {
	if e.Details == "" {
		return e.Code
	}
	return fmt.Sprintf("%s : %s", e.Code, e.Details)
}

func errorFromExit(exit int, details string) *Error {
	switch exit {
	case 10:
		return &Error{Code: CodeNotRepository, Details: details}
	case 12:
		return &Error{Code: CodeBadPassword, Details: details}
	}
	return &Error{Code: explain(details), Details: details}
}

// explain reconnaît les messages de restic et du système les plus courants.
func explain(message string) string {
	m := strings.ToLower(message)
	has := func(parts ...string) bool {
		for _, p := range parts {
			if strings.Contains(m, p) {
				return true
			}
		}
		return false
	}
	switch {
	case has("no space left", "not enough space", "disk full", "quota exceeded", "file too large"):
		return CodeDiskFull
	case has("wrong password"):
		return CodeBadPassword
	case has("readfull(", "load(<", "loadblob", "ciphertext verification failed", "does not match id", "not found in index", "invalid data returned"):
		return CodeDamaged
	case has("unexpected content", "invalid file size", "unexpected file size", "verification failed"):
		return CodeVerify
	case has("not found in snapshot", ": not found"):
		return CodeNotFound
	case has("filename, directory name, or volume label syntax", "invalid argument", "illegal byte sequence", "file name too long"):
		return CodeInvalidName
	// Avant « permission » : ces opérations ne touchent que les attributs, pas le contenu.
	case has("lchown", "chown ", "chmod ", "xattr", "utimes", "chtimes", "security descriptor", "extended attribute", "file attributes"):
		return CodeMetadata
	case has("permission denied", "operation not permitted", "access is denied", "read-only file system"):
		return CodeWriteDenied
	}
	return CodeUnknown
}

// ownerError : un compte ordinaire ne peut pas rétablir le propriétaire d'origine.
// Le fichier appartient à l'utilisateur courant, ce qui est le résultat voulu.
func ownerError(message string) bool {
	m := strings.ToLower(message)
	if strings.Contains(m, "chown") {
		return strings.Contains(m, "not permitted") || strings.Contains(m, "permission denied") || strings.Contains(m, "not supported")
	}
	return strings.Contains(m, "security descriptor") && strings.Contains(m, "privilege")
}
