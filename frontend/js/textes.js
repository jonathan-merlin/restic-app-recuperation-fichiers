// Tous les textes viennent de textes.json, partagé avec la partie Go.
const textes = await (await fetch('/textes.json')).json();

export function t(cle, valeurs = {}) {
  const texte = textes[cle] ?? cle;
  return texte.replace(/\{(\w+)\}/g, (_, nom) => valeurs[nom] ?? '');
}

export const existe = (cle) => cle in textes;

export const compte = (cle, n, valeurs = {}) => t(`${cle}.${n > 1 ? 'plusieurs' : 'un'}`, { ...valeurs, n: nombre(n) });

// Espace insécable normale : la fine se voit à peine dans les grands chiffres.
export const nombre = (n) => n.toLocaleString('fr-FR').replaceAll('\u202f', '\u00a0');

const mois = t('mois').split(' ');
const deux = (n) => String(n).padStart(2, '0');

export function jour(valeur) {
  const d = new Date(valeur);
  // restic écrit l'an 1 quand la date est inconnue.
  if (!valeur || d.getFullYear() < 1900) return '';
  return `${d.getDate()} ${mois[d.getMonth()]} ${d.getFullYear()}`;
}

export function moisAnnee(valeur) {
  const d = new Date(valeur);
  return `${mois[d.getMonth()]} ${d.getFullYear()}`;
}

export function jourHeure(valeur) {
  const d = new Date(valeur);
  return `${jour(valeur)}, ${deux(d.getHours())}:${deux(d.getMinutes())}`;
}

const unites = t('unites').split(' ');

export function poids(octets) {
  if (octets === 1) return t('octet');
  let valeur = octets, rang = 0;
  while (valeur >= 999.5 && rang < unites.length - 1) { valeur /= 1000; rang++; }
  const decimales = rang >= 2 && valeur < 99.95 ? 1 : 0;
  return `${valeur.toLocaleString('fr-FR', { maximumFractionDigits: decimales })}\u00a0${unites[rang]}`;
}

function dossiersEtFichiers(dossiers, fichiers) {
  const a = dossiers ? compte('dossiers', dossiers) : '';
  const b = fichiers ? compte('fichiers', fichiers) : '';
  return a && b ? t('et', { a, b }) : a || b;
}

const estDossier = (e) => e.type === 'dir';

export function decrire(elements) {
  const dossiers = elements.filter(estDossier).length;
  return dossiersEtFichiers(dossiers, elements.length - dossiers);
}

// Nomme ce qui est restauré : « Impôts », « 2 dossiers et 1 fichier » ou toute la sauvegarde.
export function nommer(elements, enPhrase = false) {
  if (elements.length !== 1) return decrire(elements);
  if (elements[0].chemin === '/') {
    const tout = t('touteLaSauvegarde');
    return enPhrase ? tout[0].toLowerCase() + tout.slice(1) : tout;
  }
  return t('nom.guillemets', { nom: elements[0].nom });
}

export function texteErreur(erreur) {
  const { code, valeurs = {} } = infoErreur(erreur);
  const v = { ...valeurs };
  if (v.manque) v.manque = poids(Number(v.manque));
  return t(existe(`erreur.${code}`) ? `erreur.${code}` : 'erreur.inconnue', v);
}

export function infoErreur(erreur) {
  if (erreur?.code) return erreur;
  if (erreur?.cause?.code) return erreur.cause;
  return { code: 'inconnue', details: String(erreur?.message ?? erreur) };
}
