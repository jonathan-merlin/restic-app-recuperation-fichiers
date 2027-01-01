// Écran d'ouverture : dossier chiffré et mot de passe.
import { api, ecouter } from './api.js';
import { t, texteErreur, infoErreur } from './textes.js';
import { el, bouton, icones, clavierPerdu } from './outils.js';

const ecran = document.getElementById('ouverture');
let champ, cadre, passe, etatDossier, choix, erreur, valider, afficher, liste, demo;
let depot = '';        // dépôt réellement reconnu, éventuellement dans un sous-dossier
let controle = 0, attente;

export function preparerOuverture(surOuverture) {
  champ = el('input', { id: 'dossier', type: 'text', spellcheck: 'false', autocomplete: 'off', autocapitalize: 'off', autocorrect: 'off', list: 'recents', 'aria-describedby': 'etat-dossier' });
  passe = el('input', { id: 'passe', type: 'password', spellcheck: 'false', autocomplete: 'off', autocapitalize: 'off', autocorrect: 'off', 'aria-describedby': 'erreur-ouverture' });
  etatDossier = el('p', { id: 'etat-dossier', class: 'etat-dossier', role: 'status' });
  choix = el('div', { class: 'choix-depot' });
  erreur = el('p', { id: 'erreur-ouverture', class: 'erreur', role: 'alert' });
  valider = el('button', { type: 'submit', class: 'bouton principal large', texte: t('ouverture.ouvrir') });
  afficher = el('button', { type: 'button', class: 'oeil', onclick: () => montrer(passe.type === 'password') });
  montrer(false);
  liste = el('datalist', { id: 'recents' });
  const parcourir = bouton(t('ouverture.parcourir'), async () => {
    try {
      const dossier = await api.PickRepository(t('ouverture.selection'), t('ouverture.choisir'));
      if (dossier) choisir(dossier);
    } catch (e) { erreur.textContent = texteErreur(e); }
  }, 'parcourir');
  cadre = el('div', { class: 'cadre' }, champ, parcourir, liste);
  const formulaire = el('form', { class: 'formulaire-ouverture', novalidate: true },
    el('h1', { texte: t('ouverture.titre') }),
    el('label', { for: 'dossier', texte: t('ouverture.dossier') }),
    cadre, etatDossier, choix,
    el('label', { for: 'passe', texte: t('ouverture.motDePasse') }),
    el('div', { class: 'cadre' }, passe, afficher), erreur, valider);
  demo = el('button', { type: 'button', class: 'demo', texte: t('ouverture.demo'), title: t('ouverture.demoAide'), onclick: ouvrirDemo });
  // L'illustration est décorative : le formulaire vient d'abord pour les lecteurs d'écran.
  ecran.replaceChildren(
    el('div', { class: 'cote-formulaire' }, formulaire, demo),
    el('div', { class: 'cote-illustration' }, el('img', { src: '/img/ouverture.svg', alt: '', draggable: 'false' })));

  champ.addEventListener('input', () => { clearTimeout(attente); depot = ''; controle++; attente = setTimeout(controler, 350); });
  formulaire.addEventListener('submit', async (e) => {
    e.preventDefault();
    if (valider.disabled) return;
    erreur.textContent = '';
    clearTimeout(attente);
    if (!depot) await controler();
    if (!depot) { champ.focus(); return; }
    if (!passe.value) { erreur.textContent = t('ouverture.motDePasseVide'); passe.focus(); return; }
    await tenter(valider, () => api.Open(depot, passe.value));
  });
  // Un seul bouton à la fois : deux ouvertures en même temps se gêneraient.
  async function tenter(origine, ouvrir, estDemo = false) {
    const texte = origine.textContent;
    valider.disabled = demo.disabled = true;
    origine.textContent = t('ouverture.enCours');
    let code;
    try {
      const sources = await ouvrir();
      passe.value = '';
      montrer(false);
      await surOuverture(sources, estDemo);
    } catch (e) {
      erreur.textContent = texteErreur(e);
      code = infoErreur(e).code;
    } finally {
      valider.disabled = demo.disabled = false;
      origine.textContent = texte;
    }
    if (code === 'mot_de_passe') { passe.focus(); passe.select(); } else if (code && clavierPerdu()) origine.focus();
  }
  function ouvrirDemo() {
    erreur.textContent = '';
    return tenter(demo, () => api.OpenDemo(), true);
  }
  ecouter('dossier-depose', (dossier) => { if (!ecran.hidden) choisir(dossier); });
}

function montrer(visible) {
  passe.type = visible ? 'text' : 'password';
  const action = t(visible ? 'ouverture.masquer' : 'ouverture.afficher');
  afficher.replaceChildren(visible ? icones.oeil() : icones.oeilBarre());
  afficher.title = action;
  afficher.setAttribute('aria-label', action);
}

export function montrerOuverture(recents) {
  ecran.hidden = false;
  liste.replaceChildren(...recents.map((r) => el('option', { value: r })));
  if (!champ.value && recents.length) champ.value = recents[0];
  if (champ.value) { controler(); passe.focus(); } else champ.focus();
}

function choisir(dossier) {
  champ.value = dossier;
  erreur.textContent = '';
  passe.focus();
  return controler();
}

async function controler() {
  const numero = ++controle;
  const dossier = champ.value.trim();
  depot = '';
  choix.replaceChildren();
  const dire = (texte, genre, ...icone) => {
    etatDossier.className = `etat-dossier ${genre}`;
    cadre.className = `cadre ${genre}`;
    etatDossier.replaceChildren(...icone, texte);
  };
  if (!dossier) return dire(t('ouverture.dossierVide'), '');
  dire(t('ouverture.controle'), '');
  let trouves;
  try {
    trouves = await api.CheckRepository(dossier);
  } catch (e) {
    if (numero === controle) dire(texteErreur(e), 'mauvais');
    return;
  }
  if (numero !== controle) return;
  const reconnu = () => dire(t('ouverture.reconnue'), 'bon', icones.coche());
  if (trouves.length === 1) { depot = trouves[0]; return reconnu(); }
  dire(t('ouverture.plusieurs'), '');
  choix.append(...trouves.map((chemin) => {
    const radio = el('input', { type: 'radio', name: 'depot', onchange: () => { depot = chemin; reconnu(); } });
    return el('label', {}, radio, el('span', { texte: chemin.split(/[\\/]/).pop(), title: chemin }));
  }));
}
