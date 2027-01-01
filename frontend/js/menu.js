// Menu contextuel sobre, aussi utilisé pour le choix de la date.
import { el, rendreClavier } from './outils.js';

let ouvert = null;

export const menuOuvert = () => ouvert !== null;

export function fermerMenu() {
  if (!ouvert) return;
  const { boite, retour, surFermeture } = ouvert;
  ouvert = null;
  boite.remove();
  surFermeture?.();
  rendreClavier(retour);
}

// lignes : { texte, action, coche } , { titre } ou null pour un séparateur.
export function ouvrirMenu(x, y, lignes, { classe = '', surFermeture } = {}) {
  fermerMenu();
  const retour = document.activeElement;
  const boite = el('div', { class: `menu ${classe}`, role: 'menu', tabindex: -1 });
  for (const ligne of lignes) {
    if (!ligne) boite.append(el('div', { class: 'separateur', role: 'separator' }));
    else if (ligne.titre) boite.append(el('div', { class: 'titre-menu', texte: ligne.titre }));
    else {
      const b = el('button', {
        type: 'button', class: 'ligne-menu', tabindex: -1, texte: ligne.texte, title: ligne.infobulle,
        role: ligne.coche === undefined ? 'menuitem' : 'menuitemradio',
        'aria-checked': ligne.coche === undefined ? null : String(ligne.coche),
        onclick: () => { fermerMenu(); ligne.action(); },
        onmousemove: () => b.focus({ preventScroll: true }),
      });
      boite.append(b);
    }
  }
  boite.addEventListener('mouseleave', () => boite.focus({ preventScroll: true }));
  boite.addEventListener('keydown', (e) => {
    const boutons = [...boite.querySelectorAll('button')];
    const i = boutons.indexOf(document.activeElement);
    const viser = { ArrowDown: i + 1, ArrowUp: i < 0 ? boutons.length - 1 : i - 1, Home: 0, End: boutons.length - 1 }[e.key];
    if (viser !== undefined) boutons[(viser + boutons.length) % boutons.length].focus();
    else if (e.key === 'Escape' || e.key === 'Tab') fermerMenu();
    else if (e.key === 'Enter' || e.key === ' ') document.activeElement.click();
    else return;
    e.preventDefault();
    e.stopPropagation();
  });
  document.body.append(boite);
  const { width, height } = boite.getBoundingClientRect();
  boite.style.left = `${Math.max(6, Math.min(x, innerWidth - width - 6))}px`;
  boite.style.top = `${Math.max(6, Math.min(y, innerHeight - height - 6))}px`;
  ouvert = { boite, retour, surFermeture };
  const coche = boite.querySelector('[aria-checked=true]');
  // À la souris, rien n'est mis en avant ; au clavier, il faut voir où l'on est.
  const auClavier = document.documentElement.classList.contains('clavier');
  ((auClavier && (coche ?? boite.querySelector('button'))) || boite).focus({ preventScroll: true });
  coche?.scrollIntoView({ block: 'nearest' });
}

document.addEventListener('mousedown', (e) => { if (ouvert && !ouvert.boite.contains(e.target)) fermerMenu(); }, true);
addEventListener('resize', fermerMenu);
addEventListener('blur', () => { if (document.activeElement?.tagName !== 'IFRAME') fermerMenu(); });
