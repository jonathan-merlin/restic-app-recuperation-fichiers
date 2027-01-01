// Arborescence à droite : uniquement les dossiers, chargés à la demande.
import { api } from './api.js';
import { t, jour } from './textes.js';
import { el, icones } from './outils.js';
import { etat, estDossier, parent, racine, ensembleDe, estEnsemble, versionDe, estAncien, origine, trier, signaler, quand, enregistrerPreferences } from './etat.js';

const panneau = document.getElementById('arbre');
const poignee = document.getElementById('poignee');
const HAUTEUR = 34, MARGE = 11;
let toile, lignes = [], curseur = 0;
let enfants = new Map();   // chemin → sous-dossiers déjà lus
const ouverts = new Set();

export function preparerArbre(aller) {
  toile = el('div', { class: 'toile' });
  panneau.replaceChildren(toile);
  for (const [k, v] of Object.entries({ role: 'tree', tabindex: 0, 'aria-label': t('arbre.titre') })) panneau.setAttribute(k, v);
  poignee.setAttribute('aria-label', t('arbre.redimensionner'));
  panneau.addEventListener('scroll', () => requestAnimationFrame(dessiner), { passive: true });
  new ResizeObserver(() => dessiner()).observe(panneau);

  const viser = (e) => { const n = e.target.closest('[data-i]'); return n ? lignes[Number(n.dataset.i)] : null; };
  panneau.addEventListener('click', (e) => {
    const l = viser(e);
    if (!l) return;
    curseur = lignes.indexOf(l);
    if (e.target.closest('.fleche-arbre')) basculer(l.chemin);
    else aller(l.chemin);
  });
  const menu = (l, x, y) => {
    etat.selection = new Map();
    etat.cibleArbre = l.element;
    signaler('selection');
    signaler('menu', { x, y, elements: [l.element], ouvrir: () => aller(l.chemin) });
  };
  panneau.addEventListener('contextmenu', (e) => {
    e.preventDefault();
    const l = viser(e) ?? (e.button === 2 || e.ctrlKey ? null : lignes[curseur]);
    if (l) menu(l, e.clientX, e.clientY);
  });
  panneau.addEventListener('keydown', (e) => {
    if (e.metaKey || e.ctrlKey || e.altKey) return;
    const l = lignes[curseur];
    if (!l) return;
    if (e.key === 'ArrowDown') curseur = Math.min(lignes.length - 1, curseur + 1);
    else if (e.key === 'ArrowUp') curseur = Math.max(0, curseur - 1);
    else if (e.key === 'ArrowRight') { if (!ouverts.has(l.chemin)) basculer(l.chemin); else if (lignes[curseur + 1]?.niveau > l.niveau) curseur++; }
    else if (e.key === 'ArrowLeft') { if (ouverts.has(l.chemin) && enfants.get(l.chemin)?.length) basculer(l.chemin); else curseur = Math.max(0, lignes.findIndex((x) => x.chemin === parent(l.chemin))); }
    else if (e.key === 'Home') curseur = 0;
    else if (e.key === 'End') curseur = lignes.length - 1;
    else if (e.key === 'Enter' || e.key === ' ') aller(l.chemin);
    else return;
    e.preventDefault();
    montrer(curseur);
  });
  quand('dossier', suivre);
  quand('selection', dessiner);
  preparerPoignee();
}

export async function reinitialiserArbre() {
  enfants = new Map();
  ouverts.clear();
  ouverts.add('/');
  await charger('/');
}

// Une autre version est affichée : relire les dossiers dépliés de cet ensemble.
export async function relireEnsemble(ensemble) {
  const chemin = `/${ensemble.nom}`;
  const lus = [...enfants.keys()].filter((c) => c === chemin || c.startsWith(`${chemin}/`));
  lus.forEach((c) => enfants.delete(c));
  await Promise.all(['/', ...lus].map((c) => charger(c, true)));
  construire();
}

// Une fois toutes les tailles connues, on sait aussi quels dossiers ont des sous-dossiers.
export async function completerArbre() {
  const lus = [...enfants.keys()];
  await Promise.all(lus.map((c) => charger(c, true)));
  construire();
}

async function charger(chemin, encore = false) {
  if (enfants.has(chemin) && !encore) return;
  const table = enfants, version = ensembleDe(chemin)?.actuelle;
  try {
    const liste = trier((await api.List(chemin)).filter(estDossier));
    if (table === enfants && version === ensembleDe(chemin)?.actuelle) enfants.set(chemin, liste);
  } catch { /* la zone principale affiche déjà l'erreur */ }
}

async function basculer(chemin) {
  if (ouverts.delete(chemin)) return construire();
  ouverts.add(chemin);
  await charger(chemin);
  construire();
}

// Déplie les parents du dossier affiché à gauche.
async function suivre() {
  const chemins = [];
  for (let c = etat.dossier; ; c = parent(c)) { chemins.unshift(c); if (c === '/') break; }
  chemins.forEach((c) => ouverts.add(c));
  await Promise.all(chemins.map((c) => charger(c)));
  construire();
  curseur = Math.max(0, lignes.findIndex((l) => estCourant(l)));
  montrer(curseur);
}

const estCourant = (l) => l.chemin === etat.dossier;

function construire() {
  const nouvelles = [];
  const ajouter = (element, niveau) => {
    const chemin = element.chemin, liste = enfants.get(chemin);
    const vide = liste ? !liste.length : element.sousDossiers === false;
    const ouvert = ouverts.has(chemin) && !vide;
    nouvelles.push({ element, chemin, niveau, vide, ouvert });
    if (ouvert && liste) for (const e of liste) ajouter(e, niveau + 1);
  };
  ajouter(racine(), 0);
  lignes = nouvelles;
  curseur = Math.min(curseur, lignes.length - 1);
  toile.style.height = `${2 * MARGE + lignes.length * HAUTEUR}px`;
  dessiner();
}

function dessiner() {
  if (panneau.hidden) return;
  const premier = Math.max(0, Math.floor((panneau.scrollTop - MARGE) / HAUTEUR) - 4);
  const dernier = Math.min(lignes.length, Math.ceil((panneau.scrollTop + panneau.clientHeight) / HAUTEUR) + 4);
  const noeuds = [];
  for (let i = premier; i < dernier; i++) {
    const l = lignes[i], courant = estCourant(l), vise = etat.cibleArbre?.chemin === l.element.chemin;
    const nom = l.element.nom || t('racine');
    const ensemble = estEnsemble(l.chemin) ? ensembleDe(l.chemin) : null;
    noeuds.push(el('div', {
      id: `branche-${i}`, 'data-i': i, class: `branche${courant ? ' courant' : ''}${vise ? ' vise' : ''}${i === curseur ? ' curseur' : ''}`, title: ensemble ? `${nom}\n${origine(ensemble)}` : nom,
      role: 'treeitem', 'aria-level': l.niveau + 1, 'aria-expanded': l.vide ? null : String(l.ouvert), 'aria-selected': String(vise || courant), 'aria-current': courant ? 'true' : null,
      style: `transform: translateY(${MARGE + i * HAUTEUR}px); padding-left: ${4 + l.niveau * 16}px`,
    }, el('span', { class: l.vide ? 'place-fleche' : 'fleche-arbre' }, l.vide ? null : l.ouvert ? icones.chevronBas() : icones.chevronDroite()),
    icones.petitDossier(), el('span', { class: 'nom', texte: nom }),
    ensemble && estAncien(ensemble) ? el('span', { class: 'date-arbre', texte: jour(versionDe(ensemble).time) }) : null));
  }
  toile.replaceChildren(...noeuds);
  panneau.setAttribute('aria-activedescendant', `branche-${curseur}`);
}

function montrer(i) {
  const haut = MARGE + i * HAUTEUR;
  if (haut < panneau.scrollTop + MARGE) panneau.scrollTop = haut - MARGE;
  else if (haut + HAUTEUR > panneau.scrollTop + panneau.clientHeight) panneau.scrollTop = haut + HAUTEUR + MARGE - panneau.clientHeight;
  dessiner();
}

/* ---- Largeur et visibilité ---- */

const ETROIT = 800;
const visible = () => etat.preferences.arbreVisible ?? innerWidth >= ETROIT;

export function basculerArbre() {
  etat.preferences.arbreVisible = !visible();
  enregistrerPreferences();
  appliquerArbre();
}

export function appliquerArbre() {
  panneau.hidden = poignee.hidden = !visible();
  document.querySelector('#outils .panneau').setAttribute('aria-pressed', String(visible()));
  largeur(etat.preferences.largeurArbre || 280);
}

function largeur(px) {
  const max = Math.max(180, innerWidth - 320);
  const valeur = Math.round(Math.max(180, Math.min(max, px)));
  panneau.style.width = `${valeur}px`;
  for (const [k, v] of Object.entries({ valuemin: 180, valuemax: max, valuenow: valeur })) poignee.setAttribute(`aria-${k}`, v);
  return valeur;
}

function preparerPoignee() {
  const garder = (px) => { etat.preferences.largeurArbre = largeur(px); };
  poignee.addEventListener('pointerdown', (e) => {
    e.preventDefault();
    poignee.setPointerCapture(e.pointerId);
    const bouger = (m) => garder(innerWidth - m.clientX);
    poignee.addEventListener('pointermove', bouger);
    poignee.addEventListener('lostpointercapture', () => { poignee.removeEventListener('pointermove', bouger); enregistrerPreferences(); }, { once: true });
  });
  poignee.addEventListener('keydown', (e) => {
    const pas = { ArrowLeft: 16, ArrowRight: -16 }[e.key];
    if (!pas) return;
    e.preventDefault();
    garder(panneau.offsetWidth + pas);
    enregistrerPreferences();
  });
  addEventListener('resize', appliquerArbre);
}
