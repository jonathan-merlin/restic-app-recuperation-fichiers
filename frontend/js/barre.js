// Barre du bas : sélection, progression, fin d'une copie.
import { api, ecouter, peser } from './api.js';
import { t, poids, compte, decrire, nommer, texteErreur } from './textes.js';
import { el, bouton, icones, clavierPerdu, viserZone } from './outils.js';
import { etat, estDossier, choisis, quand } from './etat.js';
import { aRestaurer, nombreAffiche, resumeRecherche, enRecherche } from './explorateur.js';
import { detailsErreur, listeAvertissements } from './dialogue.js';

const barre = document.getElementById('barre');
let copie = null;       // { elements, lieu }
let fin = null;         // dernière copie terminée, tant qu'elle est affichée
let demande = 0;
let progression = null; // éléments de page mis à jour pendant la copie

export function preparerBarre(restaurer) {
  quand('selection', () => {
    // Un succès s'efface dès qu'on choisit autre chose ; un problème reste jusqu'à « Fermer ».
    if (fin?.discret && (choisis().length || enRecherche())) fin = null;
    if (!copie && !fin) dessinerSelection();
  });
  // Changer de dossier referme aussi un succès, pour retrouver le bouton Restaurer.
  quand('dossier', () => { if (fin?.discret) fermerFin(); });
  ecouter('progression', avancer);
  ecouter('fin', terminer);
  barre.restaurer = restaurer;
}

export const copieEnCours = () => copie !== null;
const barreOccupee = () => copie !== null || fin !== null;

// Les mêmes éléments servent tant que le contenu ne change pas de nature : un bouton recréé perdrait le clavier.
const texte = el('span', { class: 'resume', role: 'status' });
const boutonRecuperer = bouton('', () => barre.restaurer(), 'principal');

function poser(mode, ...contenu) {
  const change = contenu.some((n, i) => barre.children[i] !== n) || barre.children.length !== contenu.length;
  const clavierIci = barre.contains(document.activeElement);
  barre.className = mode;
  if (change) {
    barre.replaceChildren(...contenu);
    // Jamais sur « Annuler » : une deuxième pression sur Entrée arrêterait la copie qui vient de partir.
    if (clavierIci && mode === 'progression') viserZone();
    else if (clavierIci || (clavierPerdu() && mode.startsWith('fin'))) (barre.querySelector('.principal:not(:disabled)') ?? barre.querySelector('button:not(:disabled)'))?.focus({ preventScroll: true });
    if (clavierIci && clavierPerdu()) viserZone();
  }
  document.getElementById('application').classList.toggle('barre-occupee', barreOccupee());
}

export function dessinerSelection() {
  if (copie || fin) return;
  const elements = aRestaurer(), choix = choisis().length > 0;
  const restaurer = boutonRecuperer;
  restaurer.textContent = t('action.restaurer');
  if (!elements.length && document.activeElement === restaurer) viserZone();
  restaurer.disabled = !elements.length;
  if (!elements.length) {
    texte.textContent = resumeRecherche();
    demande++;
    return poser('selection', texte, restaurer);
  }
  const ecrire = (p) => {
    if (elements.length === 1 && elements[0].chemin === '/') texte.textContent = t(choix ? 'selection.tout' : 'dossier.tout', { poids: p });
    else if (!choix) texte.textContent = nombreAffiche() ? compte('dossier.courant', nombreAffiche(), { nom: elements[0].nom, poids: p }) : t('dossier.courant.vide', { nom: elements[0].nom, poids: p });
    else texte.textContent = t(elements.length > 1 ? 'selection.plusieurs' : 'selection.un', { quoi: decrire(elements), poids: p });
  };
  const numero = ++demande;
  // En recherche, un dossier et son contenu peuvent être choisis ensemble : la partie Go évite de compter deux fois.
  if (!choix || enRecherche() || etat.cibleArbre) {
    ecrire(t('poids.calcul'));
    peser(elements.map((e) => e.chemin)).then((p) => { if (numero === demande && p.connu) ecrire(poids(p.octets)); }, () => {});
  } else if (elements.some((e) => estDossier(e) && e.sousDossiers === undefined)) ecrire(t('poids.calcul'));
  else ecrire(poids(elements.reduce((s, e) => s + e.taille, 0)));
  poser('selection', texte, restaurer);
}

// Annonce une copie avant de la demander : les premiers événements peuvent arriver très vite.
export async function lancerCopie(infos, demarrer) {
  if (copie) throw { code: 'occupe' };
  copie = infos;
  try {
    await demarrer();
    if (copie === infos && !progression) dessinerProgression();
  } catch (e) {
    if (copie === infos) copie = null;
    throw e;
  }
}

function dessinerProgression() {
  fin = null;
  const titre = el('strong', { texte: t('copie.titre', { quoi: nommer(copie.elements, true) }) });
  const volume = el('span', { class: 'volume', texte: t('copie.preparation') });
  const pourcent = el('span', { class: 'pourcent' });
  const niveau = el('div', { class: 'niveau' });
  const jauge = el('div', { class: 'jauge', role: 'progressbar', 'aria-valuemin': 0, 'aria-valuemax': 100, 'aria-label': titre.textContent }, niveau);
  const annuler = bouton(t('action.annuler'), () => { annuler.disabled = true; volume.textContent = t('copie.annulation'); progression.annulee = true; api.Cancel(); });
  progression = { titre, volume, pourcent, niveau, jauge };
  poser('progression', el('div', { class: 'avancement' }, el('div', { class: 'textes' }, titre, volume, pourcent), jauge), annuler);
}

function avancer(p) {
  if (!copie) return;
  if (!progression) dessinerProgression();
  if (progression.annulee) return;
  // 100 % n'est annoncé qu'à la vraie fin, vérification comprise.
  const n = p.total ? Math.min(99, Math.floor((p.fait / p.total) * 100)) : 0;
  progression.pourcent.textContent = t('copie.pourcent', { n });
  progression.volume.textContent = t('copie.volume', { fait: poids(p.fait), total: poids(p.total) });
  progression.niveau.style.width = `${n}%`;
  progression.jauge.setAttribute('aria-valuenow', n);
  if (p.verification) progression.titre.textContent = t('copie.verification', { quoi: nommer(copie.elements, true) });
}

function terminer(resultat) {
  if (!copie) return; // sauvegarde refermée entre-temps
  const { elements, lieu } = copie;
  copie = progression = null;
  const quoi = nommer(elements);
  const cree = resultat.nom !== '';
  const ou = cree ? `${lieu ?? resultat.parent} › ${resultat.nom}` : '';
  const detail = ou ? `${quoi} : ${ou}` : quoi;
  const montrer = (principal) => (cree ? [bouton(t(`fin.ouvrir.${etat.os}`), () => api.OpenShown().catch((e) => detailsErreur(e)), principal ? 'principal' : '')] : []);
  const fins = {
    reussie: () => [icones.succes(), t('fin.reussie'), detail, montrer(true)],
    avertissements: () => [icones.alerte(), t(`fin.avertissements.${resultat.avertissements.length > 1 ? 'plusieurs' : 'un'}`, { n: resultat.avertissements.length }), detail,
      [bouton(t('fin.voirListe'), () => listeAvertissements(resultat.avertissements), 'principal'), ...montrer(false)]],
    annulee: () => [icones.info(), t(cree ? 'fin.annulee' : 'fin.annuleeRien'), ou, montrer(false)],
    echouee: () => [icones.alerte(), t('fin.echouee'), texteErreur(resultat.erreur),
      [bouton(t('fin.details'), () => detailsErreur(resultat.erreur, t('fin.detailsTitre'))), ...montrer(false)]],
  };
  const [icone, titre, sousTitre, boutons] = fins[resultat.etat]();
  fin = { discret: resultat.etat === 'reussie' || resultat.etat === 'annulee' };
  poser(`fin ${resultat.etat}`, icone, el('div', { class: 'bilan', role: 'status' }, el('strong', { texte: titre, title: titre }), el('span', { texte: sousTitre, title: sousTitre })),
    bouton(t('action.fermer'), fermerFin), ...boutons);
}

// À la fermeture de la sauvegarde : ne plus rien attendre de la copie annulée.
export function oublierCopie() {
  copie = progression = fin = null;
}

export function fermerFin() {
  fin = null;
  dessinerSelection();
}
