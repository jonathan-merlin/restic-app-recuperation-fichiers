// Zone principale : contenu du dossier ou résultats de recherche. Seuls les éléments visibles existent dans la page.
import { api } from './api.js';
import { t, poids, jour, compte, nombre, texteErreur } from './textes.js';
import { el, bouton, icones, iconeFichier, clavierPerdu } from './outils.js';
import { etat, choisis, estDossier, estMac, parent, segments, racine, trier, signaler, quand, lisible, enregistrerPreferences } from './etat.js';
import { preparerBoutonVersion } from './versions.js';

const zoneListe = document.getElementById('liste');
const outils = document.getElementById('outils');
let entetes, contenu, toile, message, boutonRetour, chemin, champRecherche, boutonsVue;

let elements = [];
let curseur = -1, ancre = -1;     // dernier élément visé, départ d'une sélection étendue
let historique = [];
let recherche = null;             // { texte, total, pret } pendant une recherche
let demande = 0;                  // ignore les réponses arrivées trop tard
let avantRecherche = null;
const visibles = new Map();       // position → élément de page

export function preparerExplorateur({ basculerArbre, fermerSauvegarde }) {
  boutonRetour = el('button', { type: 'button', class: 'icone', title: t('barre.precedent'), 'aria-label': t('barre.precedent'), onclick: precedent }, icones.retour());
  chemin = el('ol', { class: 'chemin', 'aria-label': t('barre.chemin') });
  const vue = (nom, cle, icone) => el('button', { type: 'button', 'data-vue': nom, title: t(cle), 'aria-label': t(cle), onclick: () => choisirVue(nom) }, icone);
  boutonsVue = el('div', { class: 'vues', role: 'group' }, vue('icones', 'barre.icones', icones.grille()), vue('liste', 'barre.liste', icones.lignes()));
  champRecherche = el('input', { type: 'search', class: 'recherche', placeholder: t('barre.rechercher'), 'aria-label': t('barre.rechercher'), spellcheck: 'false', autocomplete: 'off' });
  let attente;
  champRecherche.addEventListener('input', () => { clearTimeout(attente); attente = setTimeout(chercher, 180); });
  champRecherche.addEventListener('keydown', (e) => {
    if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); clearTimeout(attente); quitterRecherche(); contenu.focus(); }
    if (e.key === 'ArrowDown' || e.key === 'Enter') { e.preventDefault(); contenu.focus(); if (elements.length && !etat.selection.size) choisirSeul(0); }
  });
  const fermer = bouton('', fermerSauvegarde, 'fermer-sauvegarde');
  fermer.title = t('barre.fermer');
  fermer.setAttribute('aria-label', t('barre.fermer'));
  fermer.append(icones.ejecter(), el('span', { texte: t('barre.fermer') }));
  outils.replaceChildren(boutonRetour, chemin, preparerBoutonVersion(), boutonsVue, champRecherche,
    el('button', { type: 'button', class: 'icone panneau', title: t('barre.arbre'), 'aria-label': t('barre.arbre'), onclick: basculerArbre }, icones.panneau()),
    el('span', { class: 'trait-outils', 'aria-hidden': 'true' }), fermer);

  entetes = el('div', { class: 'entetes', 'aria-hidden': 'true' });
  toile = el('div', { class: 'toile' });
  message = el('div', { class: 'message' });
  contenu = el('div', { class: 'contenu', tabindex: 0, role: 'listbox', 'aria-multiselectable': 'true', 'aria-label': t('liste.contenu') }, toile, message);
  zoneListe.replaceChildren(entetes, contenu);

  contenu.addEventListener('scroll', () => requestAnimationFrame(dessiner), { passive: true });
  new ResizeObserver(() => { if (contenu.clientWidth) toutRedessiner(); }).observe(contenu);
  contenu.addEventListener('mousedown', debutRectangle);
  contenu.addEventListener('click', clic);
  contenu.addEventListener('dblclick', (e) => { const i = position(e); if (i >= 0) ouvrir(elements[i]); });
  contenu.addEventListener('contextmenu', clicDroit);
  contenu.addEventListener('keydown', clavier);
  quand('selection', majSelection);
}

/* ---- Navigation ---- */

export async function aller(dossier, { memoriser = true, defilement = 0, choisi = null } = {}) {
  const numero = ++demande;
  const ancien = { dossier: etat.dossier, defilement: contenu.scrollTop, choisi: etat.selection.keys().next().value };
  const enRecherche = recherche !== null;
  const lent = setTimeout(() => { if (numero === demande) afficherMessage(t('liste.chargement')); }, 200);
  let liste;
  try {
    liste = await api.List(dossier);
  } catch (e) {
    if (numero !== demande) return;
    poser([]);
    afficherMessage(texteErreur(e), () => aller(dossier, { memoriser, defilement }));
    return;
  } finally { clearTimeout(lent); }
  if (numero !== demande) return;
  if (memoriser && (dossier !== ancien.dossier || enRecherche)) historique.push(ancien);
  recherche = null;
  champRecherche.value = '';
  etat.dossier = dossier;
  poser(trier(liste));
  contenu.scrollTop = defilement;
  const i = choisi ? elements.findIndex((e) => e.chemin === choisi) : -1;
  if (i >= 0) choisirSeul(i, false);
  dessinerChemin();
  signaler('dossier');
}

// Change à chaque dossier demandé : permet de savoir si l'utilisateur est parti ailleurs entre-temps.
export const numeroNavigation = () => demande;

export function precedent() {
  if (recherche) return quitterRecherche();
  const p = historique.pop();
  if (p) aller(p.dossier, { memoriser: false, defilement: p.defilement, choisi: p.choisi });
}

// Après un changement de version, les dossiers déjà visités dans cet ensemble n'existent peut-être plus.
export function oublierHistorique(ensemble) {
  historique = ensemble ? historique.filter((h) => !h.dossier.startsWith(`/${ensemble.nom}/`)) : [];
  recherche = null;
  champRecherche.value = '';
}

export function ouvrir(element) {
  if (estDossier(element)) aller(element.chemin);
  else signaler('ouvrir-fichier', element);
}

function dessinerChemin() {
  const parties = segments(etat.dossier);
  const lien = (nom, cible, dernier) => el('li', {},
    el('button', { type: 'button', texte: nom, title: nom, 'aria-current': dernier ? 'location' : null, onclick: () => aller(cible) }));
  const jusqua = (i) => `/${parties.slice(0, i + 1).join('/')}`;
  const noeuds = [lien(t('racine'), '/', !parties.length), ...parties.map((nom, i) => lien(nom, jusqua(i), i === parties.length - 1))];
  const clavierIci = chemin.contains(document.activeElement);
  chemin.replaceChildren(...noeuds.flatMap((n, i) => (i ? [el('li', { class: 'chevron', 'aria-hidden': 'true' }, icones.chevronDroite()), n] : [n])));
  if (clavierIci) chemin.querySelector('[aria-current]').focus({ preventScroll: true });
  const sansRetour = !historique.length && !recherche;
  // Un bouton grisé perd le clavier : continuer dans la liste.
  if (sansRetour && document.activeElement === boutonRetour) contenu.focus({ preventScroll: true });
  boutonRetour.disabled = sansRetour;
}

/* ---- Recherche ---- */

export function viserRecherche() { champRecherche.focus(); champRecherche.select(); }

async function chercher() {
  const texte = champRecherche.value.trim();
  if (!texte) return quitterRecherche();
  const numero = ++demande;
  if (!recherche) avantRecherche = { defilement: contenu.scrollTop, choisi: etat.selection.keys().next().value };
  const dossier = etat.dossier;
  recherche = { texte, total: 0 };
  boutonRetour.disabled = false;
  try {
    let r = await api.Search(dossier, texte);
    if (!r.pret) {
      if (numero !== demande) return;
      poser([]);
      afficherMessage(t('recherche.preparation'));
      await api.LoadIndex(dossier === '/' ? etat.ensembles.map((e) => `/${e.nom}`) : [dossier]);
      r = await api.Search(dossier, texte);
    }
    if (numero !== demande) return;
    recherche = { texte, total: r.total };
    poser(trier(r.elements));
    if (!r.total) afficherMessage(t('recherche.aucun', { texte }));
  } catch (e) {
    if (numero !== demande) return;
    poser([]);
    afficherMessage(texteErreur(e), chercher);
  }
}

function quitterRecherche() {
  if (!recherche) { champRecherche.value = ''; return; }
  aller(etat.dossier, { memoriser: false, ...avantRecherche });
}

// Ce que restaure le bouton : la sélection, sinon le dossier affiché. Pendant une recherche,
// le dossier affiché n'est plus à l'écran : il faut choisir un résultat.
export function aRestaurer() {
  const elus = choisis();
  return elus.length || recherche ? elus : [dossierCourant()];
}

export const nombreAffiche = () => elements.length;

export function resumeRecherche() {
  const n = elements.length;
  if (recherche.total > n && n) return t('recherche.limite', { total: nombre(recherche.total), limite: nombre(n) });
  return n ? compte('recherche.resultats', n) : '';
}

export const enRecherche = () => recherche !== null;

/* ---- Affichage ---- */

function poser(liste) {
  elements = liste;
  curseur = ancre = -1;
  etat.selection = new Map();
  etat.cibleArbre = null;
  message.replaceChildren();
  message.hidden = true;
  if (clavierPerdu()) contenu.focus({ preventScroll: true });
  contenu.scrollTop = 0;
  toutRedessiner();
  if (!liste.length && !recherche) afficherMessage(t('liste.vide'));
  signaler('selection');
}

function afficherMessage(texte, reessayer) {
  message.hidden = false;
  message.replaceChildren(el('p', { texte }), ...(reessayer ? [bouton(t('action.reessayer'), reessayer)] : []));
}

// Quand toutes les tailles sont connues, on complète l'affichage sans toucher à la sélection.
export async function completerTailles() {
  if (recherche) return;
  const numero = demande, dossier = etat.dossier;
  const liste = await api.List(dossier).catch(() => null);
  if (!liste || numero !== demande) return;
  const parChemin = new Map(liste.map((e) => [e.chemin, e]));
  elements = elements.map((e) => parChemin.get(e.chemin) ?? e);
  for (const c of etat.selection.keys()) if (parChemin.has(c)) etat.selection.set(c, parChemin.get(c));
  toutRedessiner();
}

const enListe = () => recherche !== null || etat.preferences.affichage === 'liste';
const ICONES = { marge: 18, espace: 8, largeur: 136, hauteur: 128 };
const LIGNE = { marge: 8, hauteur: 34 };

function grille() {
  const largeur = contenu.clientWidth;
  if (enListe()) return { colonnes: 1, largeur: largeur - 2 * LIGNE.marge, hauteur: LIGNE.hauteur, pas: LIGNE.hauteur, pasX: 0, marge: LIGNE.marge };
  const { marge, espace } = ICONES;
  const colonnes = Math.max(1, Math.floor((largeur - 2 * marge + espace) / (ICONES.largeur + espace)));
  const tuile = (largeur - 2 * marge - (colonnes - 1) * espace) / colonnes;
  return { colonnes, largeur: tuile, hauteur: ICONES.hauteur, pas: ICONES.hauteur + espace, pasX: tuile + espace, marge };
}

function toutRedessiner() {
  visibles.forEach((n) => n.remove());
  visibles.clear();
  zoneListe.classList.toggle('en-liste', enListe());
  zoneListe.classList.toggle('en-recherche', recherche !== null);
  for (const b of boutonsVue.children) b.setAttribute('aria-pressed', String((b.dataset.vue === 'liste') === enListe()));
  const colonnes = ['nom', ...(recherche ? ['dossier'] : []), 'taille', 'date'];
  entetes.replaceChildren(...colonnes.map((c) => el('span', { class: `col-${c}`, texte: t(`liste.${c}`) })));
  const g = grille();
  toile.style.height = elements.length ? `${2 * g.marge + Math.ceil(elements.length / g.colonnes) * g.pas}px` : '0';
  dessiner();
}

function dessiner() {
  const g = grille();
  const premier = Math.max(0, Math.floor((contenu.scrollTop - g.marge) / g.pas) - 3) * g.colonnes;
  const dernier = Math.min(elements.length, (Math.ceil((contenu.scrollTop + contenu.clientHeight) / g.pas) + 3) * g.colonnes);
  for (const [i, n] of visibles) if (i < premier || i >= dernier) { n.remove(); visibles.delete(i); }
  for (let i = premier; i < dernier; i++) {
    if (visibles.has(i)) continue;
    const n = enListe() ? creerLigne(elements[i]) : creerTuile(elements[i]);
    n.id = `element-${i}`;
    n.dataset.i = i;
    n.setAttribute('role', 'option');
    n.setAttribute('aria-setsize', elements.length);
    n.setAttribute('aria-posinset', i + 1);
    Object.assign(n.style, { width: `${g.largeur}px`, height: `${g.hauteur}px`, transform: `translate(${g.marge + (i % g.colonnes) * g.pasX}px, ${g.marge + Math.floor(i / g.colonnes) * g.pas}px)` });
    marquer(n, i);
    visibles.set(i, n);
    toile.append(n);
  }
}

const tailleElement = (e) => (estDossier(e) && !e.sousDossiers && e.sousDossiers !== false ? t('poids.attente') : poids(e.taille));

function creerTuile(e) {
  return el('div', { class: 'tuile', title: e.nom },
    el('span', { class: 'image' }, estDossier(e) ? icones.dossier() : iconeFichier(e.nom)),
    el('span', { class: 'nom', texte: e.nom }), el('span', { class: 'taille', texte: tailleElement(e) }));
}

function creerLigne(e) {
  const dossier = lisible(parent(e.chemin), t('racine'));
  return el('div', { class: 'ligne', title: recherche ? e.chemin : e.nom },
    el('span', { class: 'col-nom' }, el('span', { class: 'image' }, estDossier(e) ? icones.petitDossier() : iconeFichier(e.nom)), el('span', { class: 'nom', texte: e.nom })),
    recherche ? el('span', { class: 'col-dossier', texte: dossier }) : null,
    el('span', { class: 'col-taille', texte: tailleElement(e) }), el('span', { class: 'col-date', texte: jour(e.modifie) }));
}

function marquer(n, i) {
  const choisi = etat.selection.has(elements[i].chemin);
  n.classList.toggle('choisi', choisi);
  n.classList.toggle('curseur', i === curseur);
  n.setAttribute('aria-selected', String(choisi));
}

function majSelection() {
  visibles.forEach((n, i) => marquer(n, i));
  if (curseur >= 0) contenu.setAttribute('aria-activedescendant', `element-${curseur}`);
  else contenu.removeAttribute('aria-activedescendant');
}

function choisirVue(nom) {
  etat.preferences.affichage = nom;
  enregistrerPreferences();
  toutRedessiner();
}

/* ---- Sélection ---- */

function selectionner(chemins) {
  etat.selection = chemins;
  etat.cibleArbre = null;
  signaler('selection');
}

function choisirSeul(i, montrer = true) {
  curseur = ancre = i;
  if (montrer) rendreVisible(i);
  selectionner(new Map([[elements[i].chemin, elements[i]]]));
}

function etendre(i, base = new Map()) {
  if (ancre < 0) ancre = 0;
  const [a, b] = [Math.min(ancre, i), Math.max(ancre, i)];
  curseur = i;
  for (const e of elements.slice(a, b + 1)) base.set(e.chemin, e);
  selectionner(base);
}

export function toutSelectionner() {
  selectionner(new Map(elements.map((e) => [e.chemin, e])));
}

export function deselectionner() { curseur = ancre = -1; selectionner(new Map()); }

function rendreVisible(i) {
  const g = grille();
  const haut = g.marge + Math.floor(i / g.colonnes) * g.pas;
  if (haut < contenu.scrollTop) contenu.scrollTop = haut - g.marge;
  else if (haut + g.hauteur > contenu.scrollTop + contenu.clientHeight) contenu.scrollTop = haut + g.hauteur + g.marge - contenu.clientHeight;
  dessiner();
}

const position = (e) => Number(e.target.closest?.('[data-i]')?.dataset.i ?? -1);
const ajoute = (e) => (estMac() ? e.metaKey : e.ctrlKey);

function clic(e) {
  if (estMac() && e.ctrlKey) return; // sur Mac, c'est un clic droit
  const i = position(e);
  if (i < 0) return; // le vide est traité par le rectangle
  if (e.shiftKey) return etendre(i, ajoute(e) ? new Map(etat.selection) : new Map());
  if (ajoute(e)) {
    const s = new Map(etat.selection);
    if (!s.delete(elements[i].chemin)) s.set(elements[i].chemin, elements[i]);
    curseur = ancre = i;
    return selectionner(s);
  }
  choisirSeul(i);
}

function clicDroit(e) {
  e.preventDefault();
  let { clientX: x, clientY: y } = e;
  let i = position(e);
  if (i < 0 && curseur >= 0 && e.button !== 2 && !e.ctrlKey && visibles.has(curseur)) {
    // Touche « menu » du clavier : viser l'élément courant.
    i = curseur;
    const place = visibles.get(i).getBoundingClientRect();
    [x, y] = [place.left + 40, place.top + 40];
  }
  if (i >= 0 && !etat.selection.has(elements[i].chemin)) choisirSeul(i);
  if (i < 0 && etat.cibleArbre) selectionner(new Map());
  const choisis = [...etat.selection.values()];
  const vide = i < 0;
  signaler('menu', { x, y, elements: choisis.length ? choisis : [dossierCourant()], ouvrir: vide || choisis.length !== 1 ? null : () => ouvrir(choisis[0]) });
}

export function dossierCourant() {
  if (etat.dossier === '/') return racine();
  return { ...racine(), nom: segments(etat.dossier).pop(), chemin: etat.dossier, modifie: '' };
}

/* ---- Rectangle de sélection ---- */

function debutRectangle(e) {
  if (e.button !== 0 || (estMac() && e.ctrlKey) || position(e) >= 0) return;
  const cadre = contenu.getBoundingClientRect();
  if (e.clientX - cadre.left >= contenu.clientWidth) return; // barre de défilement
  if (e.target.closest('button')) return;
  e.preventDefault();
  contenu.focus({ preventScroll: true });
  const garder = ajoute(e) || e.shiftKey ? new Map(etat.selection) : new Map();
  const point = (x, y) => ({ x: Math.max(0, Math.min(x - cadre.left, contenu.clientWidth)), y: Math.max(0, y - cadre.top + contenu.scrollTop) });
  const depart = point(e.clientX, e.clientY);
  let souris = { x: e.clientX, y: e.clientY }, boite = null, image;

  const tracer = () => {
    const bord = 32;
    const depasse = souris.y < cadre.top + bord ? souris.y - cadre.top - bord : souris.y > cadre.bottom - bord ? souris.y - cadre.bottom + bord : 0;
    if (boite && depasse) contenu.scrollTop += Math.max(-24, Math.min(24, depasse / 2));
    const fin = point(souris.x, souris.y);
    const r = { gauche: Math.min(depart.x, fin.x), haut: Math.min(depart.y, fin.y), droite: Math.max(depart.x, fin.x), bas: Math.max(depart.y, fin.y) };
    if (!boite && r.droite - r.gauche < 4 && r.bas - r.haut < 4) { image = requestAnimationFrame(tracer); return; }
    if (!boite) { boite = el('div', { class: 'rectangle' }); toile.append(boite); }
    const limite = Math.max(contenu.scrollHeight, contenu.clientHeight);
    Object.assign(boite.style, { left: `${r.gauche}px`, top: `${r.haut}px`, width: `${r.droite - r.gauche}px`, height: `${Math.min(r.bas, limite) - r.haut}px` });
    const s = new Map(garder);
    for (const i of touches(r)) s.set(elements[i].chemin, elements[i]);
    if (s.size !== etat.selection.size || [...s.keys()].some((c) => !etat.selection.has(c))) selectionner(s);
    image = requestAnimationFrame(tracer);
  };
  const bouger = (m) => { souris = { x: m.clientX, y: m.clientY }; };
  const finir = () => {
    cancelAnimationFrame(image);
    removeEventListener('mousemove', bouger);
    removeEventListener('mouseup', finir);
    removeEventListener('blur', finir);
    if (boite) boite.remove();
    else if (!garder.size) deselectionner(); // simple clic dans le vide
  };
  addEventListener('mousemove', bouger);
  addEventListener('mouseup', finir);
  addEventListener('blur', finir);
  image = requestAnimationFrame(tracer);
}

// Calcul géométrique : fonctionne aussi pour les éléments qui ne sont pas dessinés.
function touches(r) {
  const g = grille(), trouves = [];
  const premiere = Math.max(0, Math.floor((r.haut - g.marge) / g.pas)), derniere = Math.floor((r.bas - g.marge) / g.pas);
  for (let l = premiere; l <= derniere; l++) {
    const haut = g.marge + l * g.pas;
    if (haut > r.bas || haut + g.hauteur < r.haut) continue;
    for (let c = 0; c < g.colonnes; c++) {
      const gauche = g.marge + c * g.pasX, i = l * g.colonnes + c;
      if (i < elements.length && gauche <= r.droite && gauche + g.largeur >= r.gauche) trouves.push(i);
    }
  }
  return trouves;
}

/* ---- Clavier ---- */

function clavier(e) {
  if (e.metaKey || e.ctrlKey || e.altKey || !elements.length) return;
  const { colonnes, pas } = grille();
  const page = Math.max(1, Math.floor(contenu.clientHeight / pas)) * colonnes;
  const saut = { ArrowRight: 1, ArrowLeft: -1, ArrowDown: colonnes, ArrowUp: -colonnes, PageDown: page, PageUp: -page, Home: -Infinity, End: Infinity }[e.key];
  if (saut !== undefined) {
    e.preventDefault();
    let i = curseur < 0 && saut !== Infinity ? 0 : curseur + saut;
    if (Math.abs(saut) === colonnes && colonnes > 1 && (i < 0 || i >= elements.length)) {
      // Dernière ligne incomplète : aller au dernier élément plutôt que de rester bloqué.
      i = saut > 0 && Math.floor(curseur / colonnes) < Math.floor((elements.length - 1) / colonnes) ? elements.length - 1 : curseur;
    }
    i = Math.max(0, Math.min(elements.length - 1, i));
    if (e.shiftKey) { etendre(i); rendreVisible(i); } else choisirSeul(i);
  } else if (e.key === 'Enter' && etat.selection.size === 1) {
    e.preventDefault();
    ouvrir([...etat.selection.values()][0]);
  } else if (e.key === ' ' && curseur >= 0) {
    e.preventDefault();
    choisirSeul(curseur);
  } else if (e.key === ' ') {
    e.preventDefault();
    choisirSeul(0);
  } else if (e.key.length === 1) {
    // Taper une lettre va au prochain nom qui commence ainsi.
    const lettre = simplifier(e.key);
    for (let k = 1; k <= elements.length; k++) {
      const i = (curseur + k + elements.length) % elements.length;
      if (simplifier(elements[i].nom).startsWith(lettre)) { choisirSeul(i); break; }
    }
  }
}

const simplifier = (s) => s.normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

export const viserListe = () => contenu.focus({ preventScroll: true });
