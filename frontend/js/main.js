// Démarrage et liens entre les zones.
import { api, ecouter } from './api.js';
import { t, texteErreur } from './textes.js';
import { etat, choisis, estMac, parent, quand, signaler, segments, ensembleDe, estEnsemble } from './etat.js';
import { preparerOuverture, montrerOuverture } from './ouverture.js';
import { preparerVersions, ouvrirVersions } from './versions.js';
import { preparerExplorateur, aller, precedent, oublierHistorique, completerTailles, toutSelectionner, deselectionner, viserRecherche, viserListe, numeroNavigation, dossierCourant, aRestaurer } from './explorateur.js';
import { preparerArbre, reinitialiserArbre, relireEnsemble, completerArbre, basculerArbre, appliquerArbre } from './arbre.js';
import { boucler } from './outils.js';
import { ouvrirMenu, menuOuvert, fermerMenu } from './menu.js';
import { choisirDestination, proprietes, confirmer, fenetreOuverte } from './dialogue.js';
import { preparerBarre, dessinerSelection, lancerCopie, fermerFin, oublierCopie, copieEnCours } from './barre.js';
import { montrerApercu, fermerApercu, apercuOuvert } from './apercu.js';

const ecranOuverture = document.getElementById('ouverture');
const application = document.getElementById('application');
const boiteAvis = document.getElementById('avis');

/* ---- Messages brefs ---- */

let minuterieAvis;
function avis(texte) {
  boiteAvis.textContent = texte;
  boiteAvis.hidden = false;
  clearTimeout(minuterieAvis);
  minuterieAvis = setTimeout(() => { boiteAvis.hidden = true; }, 8000);
}
boiteAvis.addEventListener('click', () => { boiteAvis.hidden = true; });

/* ---- Ouverture et versions ---- */

async function surOuverture(ensembles, estDemo = false) {
  Object.assign(etat, { ensembles, dossier: '/' });
  ecranOuverture.hidden = true;
  application.hidden = false;
  appliquerArbre();
  oublierHistorique();
  await reinitialiserArbre();
  // Un seul dossier sauvegardé : autant montrer tout de suite son contenu.
  await aller(ensembles.length === 1 ? `/${ensembles[0].nom}` : '/', { memoriser: false });
  lireTout();
  viserListe();
  // Valider le mot de passe avec Entrée ne veut pas dire naviguer au clavier : attendre la prochaine touche.
  document.documentElement.classList.remove('clavier');
  if (estDemo) avis(t('avis.demo'));
}

// Tailles des dossiers et recherche : lecture complète en arrière-plan, un ensemble après l'autre
// pour ne pas saturer un disque réseau. Celui qui est affiché passe en premier.
let tour = 0;
async function lireTout() {
  const numero = ++tour;
  const affiche = ensembleDe(etat.dossier);
  for (const ensemble of [...etat.ensembles].sort((a, b) => (b === affiche) - (a === affiche))) {
    try { await api.LoadIndex([`/${ensemble.nom}`]); } catch { continue; }
    if (numero !== tour) return;
    await Promise.all([completerTailles(), completerArbre()]);
    if (numero !== tour) return;
    dessinerSelection();
  }
}

let changement = 0;
async function changerVersion(ensemble, date) {
  if (date.id === ensemble.actuelle) return;
  const numero = ++changement;
  const racineEnsemble = `/${ensemble.nom}`;
  const dedans = (chemin) => chemin === racineEnsemble || chemin.startsWith(`${racineEnsemble}/`);
  const fichier = apercuOuvert();
  const cible = etat.cibleArbre;
  const voulu = etat.dossier;
  const navigation = numeroNavigation();
  try {
    await api.ChooseVersion(ensemble.nom, date.id);
    ensemble.actuelle = date.id;
    signaler('version');
    oublierHistorique(ensemble);
    let trouve = voulu;
    if (dedans(voulu)) while (trouve !== racineEnsemble && (await api.Find(trouve))?.type !== 'dir') trouve = parent(trouve);
    const version = fichier ? await api.Find(fichier.chemin) : null;
    if (numero !== changement) return;
    await relireEnsemble(ensemble);
    if (navigation !== numeroNavigation()) return lireTout(); // déjà parti ailleurs : ne pas le ramener
    const choisi = voulu === '/' ? etat.selection.keys().next().value : null;
    if (voulu === '/' || dedans(voulu)) await aller(trouve, { memoriser: false, choisi });
    if (numero !== changement) return;
    if (cible) {
      // Le dossier visé dans l'arborescence reste visé s'il existe dans cette version.
      etat.cibleArbre = await api.Find(cible.chemin);
      signaler('selection');
    }
    if (fichier && apercuOuvert()) {
      if (version?.type === 'file') ouvrirFichier(version);
      else { fermerApercu(); avis(t('avis.apercuFerme', { nom: fichier.nom })); }
    } else if (trouve !== voulu) avis(t('avis.parent', { nom: segments(voulu).pop() }));
  } catch (e) {
    if (numero !== changement) return;
    fermerApercu();
    avis(texteErreur(e));
    await aller(dedans(voulu) ? racineEnsemble : voulu, { memoriser: false });
  }
  lireTout();
}

let fermeture = false;
async function fermerSauvegarde() {
  if (application.hidden || fermeture || fenetreOuverte()) return;
  fermeture = true;
  try {
    if (copieEnCours()) {
      const oui = await confirmer({ titre: t('fermer.titre'), texte: t('fermer.texteSauvegarde'), oui: t('fermer.annuler'), non: t('fermer.continuer'), danger: true, classe: 'arret' });
      if (!oui) return;
    }
    await api.StopAndClose();
  } catch (e) { return avis(texteErreur(e)); } finally { fermeture = false; }
  oublierCopie();
  fermerMenu();
  fermerApercu();
  fermerFin();
  deselectionner();
  boiteAvis.hidden = true;
  application.hidden = true;
  tour++;
  Object.assign(etat, { ensembles: [], dossier: '/' });
  montrerOuverture((await api.Start()).preferences.recents);
}

/* ---- Restaurer, ouvrir, propriétés ---- */

function restaurer(elements = aRestaurer()) {
  if (!elements.length || fenetreOuverte()) return;
  if (copieEnCours()) return avis(t('erreur.occupe'));
  choisirDestination(elements, (chemins, finaux, lieu) => lancerCopie(
    { elements: finaux, lieu: lieu.affiche },
    () => api.Restore(chemins, lieu.chemin, lieu.dossier),
  ));
}

// Un fichier qui ne peut pas être affiché mène à la fenêtre « Récupérer » : rien n'est copié sans y cliquer.
async function ouvrirFichier(element) {
  try {
    const nature = element.type === 'file' ? await api.PreviewKind(element.nom, element.taille) : {};
    if (nature.genre) return montrerApercu(element, restaurer);
    if (apercuOuvert()) fermerApercu();
    restaurer([element]);
  } catch (e) { avis(texteErreur(e)); }
}

async function montrerProprietes(elements) {
  // Le dossier courant n'a pas sa date de modification : la demander.
  if (elements.length === 1 && !elements[0].modifie && elements[0].chemin !== '/') {
    elements = [(await api.Find(elements[0].chemin).catch(() => null)) ?? elements[0]];
  }
  proprietes(elements, restaurer);
}

quand('menu', ({ x, y, elements, ouvrir }) => {
  const lignes = [{ texte: t('action.restaurer'), action: () => restaurer(elements) }, null, { texte: t('action.proprietes'), action: () => montrerProprietes(elements) }];
  if (ouvrir) lignes.unshift({ texte: t('action.ouvrir'), action: ouvrir });
  const ensemble = elements.length === 1 && estEnsemble(elements[0].chemin) ? ensembleDe(elements[0].chemin) : null;
  if (ensemble?.dates.length > 1) lignes.splice(-2, 0, { texte: t('action.version'), action: () => ouvrirVersions(ensemble, x, y) });
  ouvrirMenu(x, y, lignes);
});
quand('ouvrir-fichier', ouvrirFichier);
quand('preferences', () => {
  const p = etat.preferences;
  api.SetPreferences(p.affichage ?? '', p.largeurArbre ?? 0, p.arbreVisible ?? null);
});

/* ---- Clavier ---- */

// Le focus n'est entouré que pour ceux qui naviguent au clavier.
addEventListener('keydown', () => document.documentElement.classList.add('clavier'), true);
addEventListener('mousedown', () => document.documentElement.classList.remove('clavier'), true);

document.addEventListener('keydown', (e) => {
  const commande = estMac() ? e.metaKey : e.ctrlKey;
  const touche = e.key.toLowerCase();
  // Recharger la page perdrait la sauvegarde ouverte.
  if (touche === 'f5' || (commande && touche === 'r')) e.preventDefault();
  if (application.hidden || fenetreOuverte() || menuOuvert()) return;
  const dansChamp = e.target.matches?.('input, textarea');
  const apercu = apercuOuvert();
  const faire = (action) => { e.preventDefault(); action(); };
  if (commande && touche === 'r') return faire(() => restaurer(apercu ? [apercu] : aRestaurer()));
  if (commande && touche === 'o') return faire(fermerSauvegarde);
  if (estMac() ? commande && touche === 'i' : e.altKey && touche === 'enter') {
    return faire(() => { const c = choisis(); montrerProprietes(apercu ? [apercu] : c.length ? c : [dossierCourant()]); });
  }
  if (e.key === 'Escape') return faire(() => { if (apercu) fermerApercu(); else if (!boiteAvis.hidden) boiteAvis.hidden = true; else deselectionner(); });
  if (apercu) { if (e.key === 'Backspace') faire(fermerApercu); return; }
  if (commande && touche === 'f') return faire(viserRecherche);
  if (dansChamp) return;
  if (commande && touche === 'a') return faire(toutSelectionner);
  if (e.key === 'Backspace') return faire(precedent);
});
document.addEventListener('keydown', (e) => { if (!fenetreOuverte() && !menuOuvert()) boucler(e, document.body); });
document.addEventListener('contextmenu', (e) => e.preventDefault());
document.addEventListener('dragover', (e) => e.preventDefault());
document.addEventListener('drop', (e) => e.preventDefault());

/* ---- Démarrage ---- */

ecouter('autre-sauvegarde', fermerSauvegarde);
// La copie s'est terminée pendant la question : il n'y a plus rien à annuler, montrer le résultat.
ecouter('fin', () => document.querySelector('dialog.arret')?.close());
let demandeFermeture = false;
ecouter('demande-fermeture', async () => {
  if (demandeFermeture) return;
  demandeFermeture = true;
  const oui = await confirmer({ titre: t('fermer.titre'), texte: t('fermer.texte'), oui: t('fermer.quitter'), non: t('fermer.continuer'), danger: true });
  demandeFermeture = false;
  if (oui) api.QuitAnyway();
});

const depart = await api.Start();
etat.os = depart.os;
etat.preferences = depart.preferences;
preparerOuverture(surOuverture);
preparerVersions(changerVersion);
preparerExplorateur({ basculerArbre, fermerSauvegarde });
preparerArbre((dossier) => aller(dossier));
preparerBarre(() => restaurer());
montrerOuverture(etat.preferences.recents);
