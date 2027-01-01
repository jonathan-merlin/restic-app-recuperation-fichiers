package app

// contentPolicy interdit au moteur web tout contenu extérieur, et tout script ou style glissé dans un nom de fichier.
const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; " +
	"frame-src 'self'; object-src 'self'; base-uri 'none'; form-action 'none'; connect-src 'self'"
