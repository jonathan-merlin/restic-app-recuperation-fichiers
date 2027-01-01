// État partagé entre les zones, et messages « quelque chose a changé ».
export const etat = {
  os: '',
  preferences: {},
  ensembles: [],     // dossiers sauvegardés, enfants directs de « / » : { nom, machine, chemins, dates, actuelle }
  dossier: '/',      // « / » est la sauvegarde entière
  selection: new Map(), // chemin → élément, dans la zone principale
  cibleArbre: null,  // dossier visé par un clic droit dans l'arborescence
};

export const estMac = () => etat.os === 'darwin';
export const estDossier = (e) => e.type === 'dir';
export const parent = (chemin) => chemin.slice(0, chemin.lastIndexOf('/')) || '/';
export const segments = (chemin) => chemin.split('/').filter(Boolean);
export const racine = () => ({ nom: '', chemin: '/', type: 'dir', taille: 0 });

export const ensembleDe = (chemin) => etat.ensembles.find((e) => e.nom === segments(chemin)[0]) ?? null;
export const estEnsemble = (chemin) => segments(chemin).length === 1;
export const versionDe = (ensemble) => ensemble.dates.find((d) => d.id === ensemble.actuelle);
export const estAncien = (ensemble) => ensemble.actuelle !== ensemble.dates[0].id;
export const origine = (ensemble) => `${ensemble.machine} : ${ensemble.chemins.join(', ')}`;

export const lisible = (chemin, racineAffichee) => [racineAffichee, ...segments(chemin)].join(' › ');

const abonnes = {};
export const quand = (nom, suite) => (abonnes[nom] ??= []).push(suite);
export const signaler = (nom, valeur) => (abonnes[nom] ?? []).forEach((f) => f(valeur));

const comparer = new Intl.Collator('fr', { numeric: true, sensitivity: 'base' }).compare;
export const trier = (liste) => liste.slice().sort((a, b) => estDossier(b) - estDossier(a) || comparer(a.nom, b.nom) || (a.nom < b.nom ? -1 : 1));

// Ce qui serait restauré maintenant.
export const choisis = () => (etat.cibleArbre ? [etat.cibleArbre] : [...etat.selection.values()]);

export function enregistrerPreferences() {
  signaler('preferences');
}
