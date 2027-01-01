// Petites fonctions d'affichage. Les noms de fichiers passent toujours par textContent.
export function el(balise, options = {}, ...enfants) {
  const e = document.createElement(balise);
  for (const [cle, valeur] of Object.entries(options)) {
    if (valeur === undefined || valeur === null || valeur === false) continue;
    if (cle === 'texte') e.textContent = valeur;
    else if (cle === 'style') e.style.cssText = valeur; // setAttribute serait bloqué par la politique de contenu
    else if (cle.startsWith('on')) e.addEventListener(cle.slice(2), valeur);
    else e.setAttribute(cle, valeur === true ? '' : valeur);
  }
  e.append(...enfants.filter((x) => x !== null && x !== undefined));
  return e;
}

export const bouton = (texte, onclick, classe = '') => el('button', { type: 'button', class: `bouton ${classe}`, texte, onclick });

// Zone où l'on reprend quand l'élément qui avait le clavier a disparu. Sans cela, Tab repartirait du début.
export function viserZone() {
  const retour = document.querySelector('#apercu:not([hidden]) .retour');
  (retour ?? document.querySelector('.contenu'))?.focus({ preventScroll: true });
}

export const clavierPerdu = () => !document.activeElement || document.activeElement === document.body;

export function rendreClavier(element) {
  if (element?.isConnected && element !== document.body) element.focus({ preventScroll: true });
  if (clavierPerdu()) viserZone();
}

// Éléments où Tab s'arrête. Un groupe de choix compte pour un seul arrêt, comme dans tout le système.
function arrets(zone) {
  const radios = new Set();
  const tous = [...zone.querySelectorAll('button, input, iframe, [tabindex="0"]')].filter((e) => !e.disabled && !e.closest('[inert]') && e.getClientRects().length);
  return tous.filter((e) => {
    if (e.type !== 'radio' || e.checked) return true;
    if (radios.has(e.name) || tous.some((x) => x.name === e.name && x.checked)) return false;
    return radios.add(e.name);
  });
}

// Après le dernier élément, Tab revient au premier, sans arrêt invisible entre les deux.
export function boucler(e, zone) {
  if (e.key !== 'Tab' || e.ctrlKey || e.metaKey || e.defaultPrevented) return;
  const liste = arrets(zone), ici = liste.indexOf(document.activeElement);
  // ici = -1 : la fenêtre elle-même, ou rien. En avant, le navigateur sait continuer ; en arrière, non.
  if (!liste.length || ici !== (e.shiftKey ? Math.min(ici, 0) : liste.length - 1)) return;
  e.preventDefault();
  liste.at(e.shiftKey ? -1 : 0).focus();
}

const NS = 'http://www.w3.org/2000/svg';

function svg(taille, formes, classe) {
  const [largeur, hauteur] = [].concat(taille);
  const s = document.createElementNS(NS, 'svg');
  s.setAttribute('viewBox', `0 0 ${largeur} ${hauteur ?? largeur}`);
  s.setAttribute('width', largeur);
  s.setAttribute('height', hauteur ?? largeur);
  s.setAttribute('aria-hidden', 'true');
  if (classe) s.setAttribute('class', classe);
  for (const [nom, attributs] of formes) {
    const f = document.createElementNS(NS, nom);
    for (const [cle, valeur] of Object.entries(attributs)) f.setAttribute(cle, valeur);
    s.append(f);
  }
  return s;
}

const trait = (d, epaisseur = 2) => ['path', { d, fill: 'none', stroke: 'currentColor', 'stroke-width': epaisseur, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }];

const cadre = (x, y, width, height, rx) => ['rect', { x, y, width, height, rx, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7 }];

const oeil = [trait('M2 12c2.400-4.300 5.800-6.500 10-6.500s7.600 2.200 10 6.500c-2.400 4.300-5.800 6.500-10 6.500S4.400 16.300 2 12z', 1.7), ['circle', { cx: 12, cy: 12, r: 3, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7 }]];

export const icones = {
  chevronBas: () => svg(12, [trait('M3 4.5l3 3 3-3', 1.8)]),
  chevronDroite: () => svg(12, [trait('M4.5 3l3 3-3 3', 1.8)]),
  horloge: () => svg(16, [trait('M8 1.800a6.200 6.200 0 1 0 0 12.400a6.200 6.200 0 1 0 0-12.400M8 4.600V8l2.300 1.500', 1.5)]),
  retour: () => svg(18, [trait('M11.5 4L6.5 9l5 5', 2)]),
  coche: () => svg(14, [trait('M2.5 7.5l3 3 6-7', 2.2)]),
  grille: () => svg(18, [2, 10.5].flatMap((x) => [2, 10.5].map((y) => ['rect', { x: x + 0.4, y: y + 0.4, width: 5, height: 5, rx: 1.2, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7 }]))),
  lignes: () => svg(18, [trait('M2.5 4h13M2.5 9h13M2.5 14h13', 1.8)]),
  ejecter: () => svg(16, [trait('M8 2.700l5.700 6.500H2.300zM2.300 12.800h11.400', 1.6)]),
  panneau: () => svg(18, [trait('M2.5 3h13v12h-13zM11 3v12', 1.6)]),
  succes: () => svg(26, [['circle', { cx: 13, cy: 13, r: 13, fill: 'var(--succes)' }], ['path', { d: 'M7.5 13.5l3.7 3.7 7.3-8', fill: 'none', stroke: '#fff', 'stroke-width': 2.4, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }]]),
  alerte: () => svg(26, [['circle', { cx: 13, cy: 13, r: 13, fill: 'var(--erreur)' }], ['path', { d: 'M13 7v7.5M13 18.6v.2', fill: 'none', stroke: '#fff', 'stroke-width': 2.6, 'stroke-linecap': 'round' }]]),
  info: () => svg(26, [['circle', { cx: 13, cy: 13, r: 13, fill: 'var(--texte-secondaire)' }], ['path', { d: 'M8 13h10', fill: 'none', stroke: '#fff', 'stroke-width': 2.6, 'stroke-linecap': 'round' }]]),
  bureau: () => svg(22, [cadre(3.5, 4, 15, 10.5, 1.5), trait('M1.5 18h19', 1.7)]),
  telechargements: () => svg(22, [trait('M11 3v10.5M6.5 9.5 11 14l4.5-4.5M4 18.5h14', 1.7)]),
  documents: () => svg(22, [trait('M5 4a1.5 1.5 0 0 1 1.500-1.500H13l4.500 4.500v11a1.500 1.500 0 0 1-1.500 1.500H6.500A1.500 1.500 0 0 1 5 18zM8.500 11h5.500M8.500 14.500h5.500', 1.7)]),
  images: () => svg(22, [cadre(3, 4, 16, 14, 2), trait('M3.500 15l4.500-4.500 4 4 2.500-2.500 4 4M14 8h.1', 1.7)]),
  disque: () => svg(22, [cadre(2.5, 6, 17, 10, 2), trait('M15.5 11h.5M6 11h5', 1.7)]),
  reseau: () => svg(22, [cadre(4, 2.5, 14, 5, 1.5), cadre(4, 9.5, 14, 5, 1.5), trait('M7 5h.1M7 12h.1M11 14.5v4M5.5 18.5h11', 1.7)]),
  coude: (suite) => svg([18, 30], [trait(suite ? 'M1.5 0v30M1.5 15H16' : 'M1.5 0v11a4 4 0 0 0 4 4H16', 1.5)], 'coude'),
  oeil: () => svg(24, oeil),
  oeilBarre: () => svg(24, [...oeil, trait('M4.500 20L19.500 4', 1.7)]),
  dossier: () => svg([60, 48], [
    ['path', { d: 'M0 5a5 5 0 0 1 5-5h16l6 6h28a5 5 0 0 1 5 5v20H0z', fill: 'var(--dossier-arriere)' }],
    ['path', { d: 'M0 15a4 4 0 0 1 4-4h52a4 4 0 0 1 4 4v28a5 5 0 0 1-5 5H5a5 5 0 0 1-5-5z', fill: 'var(--dossier-avant)' }],
  ]),
  grandDossier: () => svg([67, 54], [
    ['path', { d: 'M0 6a6 6 0 0 1 6-6h17.500l7 6.500H61a6 6 0 0 1 6 6V34H0z', fill: 'var(--grand-dossier-arriere)' }],
    ['path', { d: 'M0 18.500a6 6 0 0 1 6-6h55a6 6 0 0 1 6 6V48a6 6 0 0 1-6 6H6a6 6 0 0 1-6-6z', fill: 'var(--grand-dossier-avant)' }],
  ]),
  petitDossier: () => svg([17, 14], [['path', { d: 'M0 2a2 2 0 0 1 2-2h4.2L8 1.8h7a2 2 0 0 1 2 2V12a2 2 0 0 1-2 2H2a2 2 0 0 1-2-2z', fill: 'var(--dossier-petit)' }]]),
};

const couleurs = {
  '#1b7a41': 'xls xlsx ods csv tsv numbers',
  '#2460b9': 'doc docx odt rtf pages',
  '#b3261e': 'pdf',
  '#b4500f': 'ppt pptx odp key',
  '#7a3fa8': 'jpg jpeg png gif webp heic tif tiff bmp svg raw cr2 nef psd',
  '#b0458a': 'mp4 mov avi mkv m4v webm mp3 wav m4a flac ogg',
};
const couleurParType = Object.fromEntries(Object.entries(couleurs).flatMap(([c, types]) => types.split(' ').map((x) => [x, c])));

export function extension(nom) {
  const i = nom.lastIndexOf('.');
  return i > 0 && nom.length - i <= 6 ? nom.slice(i + 1) : '';
}

export function iconeFichier(nom) {
  const s = svg([36, 54], [
    ['path', { d: 'M5 1h18.5L35 12.500V48a5 5 0 0 1-5 5H5a4 4 0 0 1-4-4V5a4 4 0 0 1 4-4z', fill: 'var(--fond)', stroke: 'var(--trait-fichier)', 'stroke-width': 1.6 }],
    ['path', { d: 'M23.500 1v7.500a4 4 0 0 0 4 4H35z', fill: 'var(--pli-fichier)', stroke: 'var(--trait-fichier)', 'stroke-width': 1.2, 'stroke-linejoin': 'round' }],
  ]);
  const ext = extension(nom);
  if (!ext) return s;
  const badge = document.createElementNS(NS, 'rect');
  const texte = document.createElementNS(NS, 'text');
  const poser = (e, a) => Object.entries(a).forEach(([k, v]) => e.setAttribute(k, v));
  poser(badge, { x: 5, y: 31, width: 26, height: 14, rx: 3, fill: couleurParType[ext.toLowerCase()] ?? 'var(--texte-secondaire)' });
  poser(texte, { x: 18, y: 41.200, 'text-anchor': 'middle', fill: '#fff', 'font-size': ext.length > 4 ? 7 : 9, 'font-weight': 600 });
  if (ext.length === 4) poser(texte, { textLength: 24, lengthAdjust: 'spacingAndGlyphs' });
  texte.textContent = ext.toUpperCase();
  s.append(badge, texte);
  return s;
}

const couleurDe = (nom) => couleurParType[extension(nom).toLowerCase()] ?? 'var(--texte-secondaire)';

// Grande feuille de la fenêtre de destination.
export function grandFichier(nom) {
  const ext = extension(nom), bord = { stroke: 'var(--trait-grand-fichier)', 'stroke-width': 1.2 };
  const s = svg([38, 50], [
    ['path', { d: 'M2 6a4 4 0 0 1 4-4h18l12 12v30a4 4 0 0 1-4 4H6a4 4 0 0 1-4-4z', fill: 'var(--fond)', ...bord }],
    ['path', { d: 'M24 2v8a4 4 0 0 0 4 4h8', fill: 'var(--pli-grand-fichier)', ...bord }],
    ...(ext ? [['rect', { x: 6, y: 28, width: 26, height: 13, rx: 3, fill: couleurDe(nom) }],
      ['text', { x: 19, y: 37.5, 'text-anchor': 'middle', 'font-size': ext.length > 4 ? 6.5 : 8.5, 'font-weight': 600, fill: '#fff', ...(ext.length === 4 ? { textLength: 22, lengthAdjust: 'spacingAndGlyphs' } : {}) }]] : []),
  ]);
  if (ext) s.querySelector('text').textContent = ext.toUpperCase();
  s.setAttribute('width', 58);
  s.setAttribute('height', 76);
  return s;
}

export function miniDossier() {
  const s = icones.grandDossier();
  s.setAttribute('width', 21);
  s.setAttribute('height', 17);
  return s;
}

export const miniFichier = (nom) => svg([24, 22], [
  ['path', { d: 'M5 3a2 2 0 0 1 2-2h7l5 5v13a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2z', fill: 'var(--fond)', stroke: 'var(--trait-mini)', 'stroke-width': 1.3 }],
  ['path', { d: 'M14 1v4a1 1 0 0 0 1 1h4', fill: 'none', stroke: 'var(--trait-mini)', 'stroke-width': 1.3 }],
  ...(extension(nom) ? [['rect', { x: 7.5, y: 12, width: 9, height: 5, rx: 1.3, fill: couleurDe(nom) }]] : []),
]);
