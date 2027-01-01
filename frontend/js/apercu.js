// Aperçu d'un fichier, par-dessus l'explorateur qui garde ainsi son état.
import { api } from './api.js';
import { t, poids, texteErreur } from './textes.js';
import { el, bouton, icones } from './outils.js';
import { ensembleDe } from './etat.js';
import { boutonVersion } from './versions.js';

const zone = document.getElementById('apercu');
const explorateur = document.getElementById('explorateur');
const application = document.getElementById('application');
let ouvert = null; // { element, lecture }

export const apercuOuvert = () => ouvert?.element ?? null;

export async function montrerApercu(element, restaurer) {
  ouvert?.lecture?.cancel?.();
  const ici = { element };
  ouvert = ici;
  const page = el('div', { class: 'page-apercu' });
  const dire = (texte) => page.replaceChildren(el('div', { class: 'message' }, el('p', { texte })));
  zone.replaceChildren(
    el('div', { class: 'tete-apercu' },
      el('button', { type: 'button', class: 'retour', onclick: fermerApercu }, icones.retour(), t('action.retour')),
      el('div', { class: 'titre-apercu' }, el('strong', { texte: element.nom, title: element.nom }),
        el('span', { texte: poids(element.taille) })),
      el('div', { class: 'actions-apercu' }, boutonVersion(() => ensembleDe(element.chemin)), bouton(t('action.restaurer'), () => restaurer([element]), 'principal'))),
    page);
  zone.hidden = false;
  explorateur.inert = true;
  application.classList.add('en-apercu');
  zone.querySelector('.retour').focus();
  dire(t('apercu.chargement'));

  try {
    ici.lecture = api.Preview(element);
    const a = await ici.lecture;
    if (ouvert !== ici) return;
    const titre = t('apercu.titre', { nom: element.nom });
    const echec = () => { if (ouvert === ici) dire(t('erreur.apercu_impossible')); };
    if (a.genre === 'image') page.replaceChildren(el('img', { src: a.url, alt: titre, onerror: echec }));
    else if (a.genre === 'pdf') {
      const cadre = el('iframe', { src: a.url, title: titre });
      cadre.addEventListener('load', () => {
        // Échap doit fonctionner même quand le PDF a pris le clavier.
        try { cadre.contentWindow.addEventListener('keydown', (e) => { if (e.key === 'Escape') fermerApercu(); }); } catch { /* lecteur isolé */ }
      });
      page.replaceChildren(cadre);
    } else {
      const reponse = await fetch(a.url);
      if (!reponse.ok) return echec();
      const texte = await reponse.text();
      if (ouvert !== ici) return;
      page.replaceChildren(...(a.tronque ? [el('p', { class: 'tronque', texte: t('apercu.tronque') })] : []), el('pre', { texte, tabindex: 0 }));
    }
  } catch (e) {
    if (ouvert === ici) dire(texteErreur(e));
  }
}

export function fermerApercu() {
  if (!ouvert) return;
  ouvert.lecture?.cancel?.();
  ouvert = null;
  zone.hidden = true;
  zone.replaceChildren();
  explorateur.inert = false;
  application.classList.remove('en-apercu');
  api.ClosePreview();
  document.querySelector('.contenu').focus({ preventScroll: true });
}
