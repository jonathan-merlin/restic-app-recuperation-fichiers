// Choix de la version : un bouton et un menu, propres à chaque dossier sauvegardé.
import { t, jourHeure, moisAnnee } from './textes.js';
import { el, icones } from './outils.js';
import { etat, ensembleDe, versionDe, estAncien, quand } from './etat.js';
import { ouvrirMenu, menuOuvert } from './menu.js';

let changer;
export function preparerVersions(changerVersion) { changer = changerVersion; }

export function ouvrirVersions(ensemble, x, y) {
  const lignes = [];
  const parMois = ensemble.dates.length > 8;
  let mois = '';
  ensemble.dates.forEach((d, i) => {
    const m = moisAnnee(d.time);
    if (parMois && m !== mois) lignes.push(...(i ? [null] : []), { titre: m });
    mois = m;
    lignes.push({
      texte: i ? jourHeure(d.time) : t('version.derniere', { date: jourHeure(d.time) }),
      coche: d.id === ensemble.actuelle, action: () => changer(ensemble, d),
    });
  });
  ouvrirMenu(x, y, lignes, { classe: 'menu-dates' });
}

// viser() donne l'ensemble concerné, ou rien : le bouton disparaît alors.
export function boutonVersion(viser) {
  const texte = el('span', { class: 'long' }), court = el('span', { class: 'court' });
  let etaitOuvert = false;
  const b = el('button', {
    type: 'button', class: 'version', 'aria-haspopup': 'menu',
    onmousedown: () => { etaitOuvert = menuOuvert(); },
    onclick: () => {
      if (etaitOuvert) { etaitOuvert = false; return; }
      const place = b.getBoundingClientRect();
      ouvrirVersions(viser(), place.left, place.bottom + 4);
    },
  }, icones.horloge(), texte, court, icones.chevronBas());
  b.actualiser = () => {
    const ensemble = viser();
    b.hidden = !ensemble;
    if (!ensemble) return;
    const ancien = estAncien(ensemble);
    const date = jourHeure(versionDe(ensemble).time);
    texte.textContent = t(ancien ? 'version.ancienne' : 'version.du', { date });
    court.textContent = ancien ? t('version.ancienneCourte', { date }) : date;
    b.classList.toggle('ancienne', ancien);
    b.title = t('version.changer', { nom: ensemble.nom });
  };
  b.actualiser();
  return b;
}

// Le dossier visé dans l'arborescence d'abord, puis celui affiché, puis le seul sélectionné.
function ensembleVise() {
  if (etat.cibleArbre) return ensembleDe(etat.cibleArbre.chemin);
  if (etat.dossier !== '/') return ensembleDe(etat.dossier);
  const vises = new Set([...etat.selection.keys()].map(ensembleDe));
  return vises.size === 1 ? [...vises][0] : null;
}

export function preparerBoutonVersion() {
  const b = boutonVersion(ensembleVise);
  for (const nom of ['selection', 'dossier', 'version']) quand(nom, b.actualiser);
  return b;
}
