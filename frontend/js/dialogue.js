// Fenêtres : destination, propriétés, confirmations, listes.
import { api, peser } from './api.js';
import { t, poids, jour, jourHeure, decrire, nommer, texteErreur, infoErreur, nombre } from './textes.js';
import { el, bouton, icones, iconeFichier, grandFichier, miniDossier, miniFichier, extension, rendreClavier, boucler } from './outils.js';
import { etat, estDossier, parent, segments, lisible, ensembleDe, estEnsemble, versionDe, estAncien, origine, trier } from './etat.js';

// Échap ou un clic à côté ferment toutes les fenêtres, comme « Annuler » ou « Fermer », sans rien lancer.
export function dialogue({ classe = '', surFermeture } = {}, ...contenu) {
  const retour = document.activeElement;
  const d = el('dialog', { class: `fenetre ${classe}` }, ...contenu);
  const titre = d.querySelector('h2');
  if (titre) { titre.id = 'titre-fenetre'; d.setAttribute('aria-labelledby', titre.id); }
  d.addEventListener('close', () => {
    d.remove();
    rendreClavier(retour);
    surFermeture?.();
  });
  // Tab fait le tour de la fenêtre sans jamais en sortir.
  d.addEventListener('keydown', (e) => boucler(e, d));
  // Entrée gardée enfoncée en ouvrant la fenêtre ne doit pas la valider.
  d.addEventListener('keydown', (e) => { if (e.repeat && e.key === 'Enter') e.preventDefault(); });
  const dehors = (e) => {
    const r = d.getBoundingClientRect();
    return e.target === d && (e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom);
  };
  // Le clic doit commencer et finir dehors : sélectionner du texte en débordant ne ferme rien.
  let commenceDehors = false;
  d.addEventListener('mousedown', (e) => { commenceDehors = dehors(e); });
  d.addEventListener('click', (e) => { if (commenceDehors && dehors(e)) d.close(); });
  document.body.append(d);
  d.showModal();
  return d;
}

export const fenetreOuverte = () => document.querySelector('dialog[open]') !== null;

export function confirmer({ titre, texte, oui, non, danger, classe = '' }) {
  return new Promise((fini) => {
    let reponse = false;
    const refuser = bouton(non, () => d.close(), danger ? 'principal' : '');
    const accepter = bouton(oui, () => { reponse = true; d.close(); }, danger ? '' : 'principal');
    const d = dialogue({ classe: `question ${classe}`, surFermeture: () => fini(reponse) },
      el('h2', { texte: titre }), el('p', { texte }),
      el('div', { class: 'actions' },
        // Pour une action risquée, le bouton principal, à droite, est celui qui ne change rien.
        ...(danger ? [accepter, refuser] : [refuser, accepter])));
    // Une pression sur Entrée ne doit jamais interrompre une copie.
    if (danger) refuser.focus();
  });
}

// Dit quelle version sera restaurée. Toute la sauvegarde prend toujours la dernière de chaque dossier.
function versionsDe(chemins, dateSeule = false) {
  if (chemins.includes('/')) return t('version.dernieres');
  const ensembles = [...new Set(chemins.map(ensembleDe))];
  if (ensembles.length > 1) return t(ensembles.some(estAncien) ? 'version.choisies' : 'version.dernieres');
  const date = jourHeure(versionDe(ensembles[0]).time);
  return dateSeule ? date : t('version.du', { date });
}

const ICONES_LIEUX = { bureau: icones.bureau, telechargements: icones.telechargements, documents: icones.documents, images: icones.images, disque: icones.disque, reseau: icones.reseau, autre: () => el('span', { class: 'mini' }, miniDossier()) };
const nommerLieu = (l) => (l.genre === 'autre' ? l.nom || l.chemin : t(`destination.${l.genre}`, { nom: l.nom || l.chemin }));
const NOMBRE_TUILES = 4;
const cheminLieu = ({ trajet }) => trajet.avant + (trajet.connu ? t(`destination.${trajet.connu}`) : '') + trajet.apres;
const minuscule = (texte) => texte[0].toLowerCase() + texte.slice(1);

export function choisirDestination(elements, restaurer) {
  let chemins = elements.map((e) => e.chemin);
  const image = el('div', { class: 'image' }), titre = el('h2'), resume = el('p');
  const lieux = el('div', { class: 'lieux', role: 'radiogroup', 'aria-label': t('destination.lieux') });
  const futur = el('div', { class: 'futur', 'aria-live': 'polite' });
  const erreur = el('div', { class: 'erreur', role: 'alert' });
  const valider = bouton(t('destination.ici'), lancer, 'principal');
  let proposees = [];    // de la plus utile à la moins utile
  let tuiles = [];       // celles qui sont affichées
  let ailleurs = null;   // dernier emplacement choisi dans la fenêtre du système
  let voulu = null;      // dernier choix de la personne
  let choisi = null;     // où l'on peut vraiment récupérer ; sinon le bouton est désactivé
  let dossier = '';      // nom du dossier, fixé à l'ouverture
  let contenu = null;    // ce qui sera créé ; null tant que c'est inconnu
  let besoin = null;     // poids à récupérer ; null tant qu'il est inconnu, -1 s'il ne peut pas l'être

  function decrireSelection() {
    const seul = elements.length === 1 ? elements[0] : null;
    image.replaceChildren(seul && !estDossier(seul) ? grandFichier(seul.nom) : elements.some(estDossier) ? icones.grandDossier() : grandFichier(''));
    image.classList.toggle('feuille', !elements.some(estDossier));
    titre.textContent = t('destination.titre', { quoi: nommer(elements, true) });
    const version = minuscule(versionsDe(chemins));
    resume.textContent = besoin === -1 ? version : t('destination.resume', { poids: besoin === null ? t('poids.calcul') : poids(besoin), version });
  }

  const manque = (l) => l.manque ?? (besoin > 0 && l.libre >= 0 ? Math.max(0, besoin - l.libre) : 0);
  const possible = (l) => !l.probleme && !manque(l);

  function creerTuile(lieu) {
    const radio = el('input', { type: 'radio', name: 'destination', disabled: true, onchange: () => { voulu = lieu; erreur.replaceChildren(); evaluer(); } });
    const detail = el('small');
    const noeud = el('label', { class: 'lieu', title: lieu.chemin }, radio, ICONES_LIEUX[lieu.genre](), el('span', {}, el('b', { texte: nommerLieu(lieu) }), detail));
    return { lieu, radio, detail, noeud };
  }

  function montrerTuiles(liste) {
    tuiles = liste;
    lieux.replaceChildren(...tuiles.map((x) => x.noeud));
  }

  // refuse : l'emplacement choisi vient d'être refusé. Ne jamais en prendre un autre en silence.
  function evaluer(refuse = false) {
    const defaut = tuiles.map((x) => x.lieu).find(possible) ?? null;
    if (besoin === null) choisi = null;
    else if (voulu && (possible(voulu) || voulu === ailleurs)) choisi = possible(voulu) ? voulu : null;
    else choisi = refuse ? null : defaut;
    for (const x of tuiles) {
      const absent = besoin === null ? 0 : manque(x.lieu), bloque = absent > 0 || Boolean(x.lieu.probleme);
      x.radio.disabled = besoin === null || bloque;
      x.radio.checked = x.lieu === choisi;
      x.noeud.classList.toggle('indisponible', bloque);
      const libre = x.lieu.libre >= 0 ? t(x.lieu.genre === 'reseau' ? 'destination.libresReseau' : 'destination.libres', { poids: poids(x.lieu.libre) }) : x.lieu.genre === 'reseau' ? t('destination.surReseau') : '';
      x.detail.textContent = absent ? t('destination.manqueCourt', { manque: poids(absent) }) : x.lieu.probleme ? t(`destination.${x.lieu.probleme}`) : libre;
    }
    valider.disabled = !choisi || !contenu;
    // Avant de connaître le poids, montrer déjà l'emplacement qui sera proposé.
    montrerFutur(choisi ?? (voulu === ailleurs ? ailleurs : null) ?? (besoin === null ? voulu ?? defaut : null));
  }

  function montrerFutur(lieu) {
    const ligne = (niveau, ...parts) => el('div', { class: `ligne n${niveau}` }, ...parts);
    const nom = (texte) => el('span', { texte, title: texte });
    const attendus = contenu ? contenu.length : chemins[0] === '/' ? etat.ensembles.length : elements.length;
    const montres = attendus > 3 ? 2 : attendus, reste = attendus - montres;
    const enfants = [];
    for (let i = 0; i < montres; i++) {
      const c = contenu?.[i];
      enfants.push(ligne(3, icones.coude(i < montres - 1 || reste > 0), el('span', { class: 'mini' }, !c || estDossier(c) ? miniDossier() : miniFichier(c.nom)), nom(c ? c.nom : t('poids.attente'))));
    }
    if (reste) enfants.push(ligne(3, icones.coude(false), el('span', { class: 'reste', texte: t('destination.reste', { n: nombre(reste) }) })));
    const unFichier = elements.length === 1 && !estDossier(elements[0]);
    const avertir = alerte(lieu);
    const neuf = el('div', {},
      el('h3', { texte: t(`destination.futur.${unFichier ? 'un' : 'plusieurs'}`) }),
      ligne(1, ...(lieu ? [ICONES_LIEUX[lieu.genre](), nom(cheminLieu(lieu))] : [nom(t(tuiles.length ? 'destination.aucun' : 'poids.attente'))])),
      ligne(2, icones.coude(false), el('span', { class: 'mini' }, miniDossier()), nom(lieu?.dossier || dossier || t('poids.attente')), el('span', { class: 'nouveau', texte: t('destination.nouveau') })),
      ...enfants, avertir ? el('p', { class: 'manque', texte: avertir }) : null);
    // Ne redessiner que si quelque chose change, pour ne pas faire répéter les lecteurs d'écran.
    if (futur.firstChild?.isEqualNode(neuf)) return;
    futur.replaceChildren(neuf);
  }

  function alerte(lieu) {
    if (besoin === null) return '';
    if (lieu) {
      if (lieu.probleme) return t(`destination.${lieu.probleme}`);
      return manque(lieu) ? t('destination.manque', { manque: poids(manque(lieu)) }) : '';
    }
    const manques = tuiles.map((x) => x.lieu).filter((l) => !l.probleme).map(manque);
    return manques.length && manques.every(Boolean) ? t('destination.aucuneCapacite', { manque: poids(Math.min(...manques)) }) : '';
  }

  const autre = el('button', { type: 'button', class: 'autre', texte: t('destination.autre'), onclick: async () => {
    try {
      const lieu = await api.PickDestination(t('destination.choisir'), t('destination.selectionner'), dossier);
      if (!lieu || !d.open) return;
      let tuile = tuiles.find((x) => x.lieu.chemin === lieu.chemin);
      if (tuile) Object.assign(tuile.lieu, { libre: lieu.libre, dossier: lieu.dossier, probleme: lieu.probleme, manque: undefined });
      else {
        // L'emplacement choisi passe en premier ; la proposition la moins utile, la dernière, sort.
        tuile = creerTuile(lieu);
        montrerTuiles([tuile, ...proposees].slice(0, NOMBRE_TUILES));
      }
      voulu = ailleurs = tuile.lieu;
      erreur.replaceChildren();
      evaluer();
      if (choisi) valider.focus({ preventScroll: true });
    } catch (e) { erreur.textContent = texteErreur(e); }
  } });

  const annuler = bouton(t('action.annuler'), () => d.close());
  decrireSelection();
  evaluer();
  const d = dialogue({ classe: 'destination' },
    el('div', { class: 'entete-destination' }, image, el('div', {}, titre, resume)),
    el('div', { class: 'corps-destination' }, lieux, autre, futur, erreur, el('div', { class: 'actions' }, annuler, valider)));
  const viser = () => {
    const ici = document.activeElement;
    if (!valider.disabled && (ici === d || ici === annuler || ici === autre || !d.contains(ici))) valider.focus({ preventScroll: true });
  };

  let lecture = 0;
  async function lireSelection() {
    const numero = ++lecture;
    besoin = contenu = null;
    decrireSelection();
    evaluer();
    const montrer = (suite) => (valeur) => { if (numero === lecture) { suite(valeur); decrireSelection(); evaluer(); viser(); } };
    const inconnu = () => elements.map((e) => ({ nom: e.nom || t('touteLaSauvegarde'), type: e.type }));
    await Promise.all([
      api.Layout(chemins).catch(inconnu).then(montrer((liste) => { contenu = trier(liste); })),
      peser(chemins).catch(() => null).then(montrer((p) => { besoin = p?.connu ? p.octets : -1; })),
    ]);
  }
  api.Locations().then((reponse) => {
    dossier = reponse.dossier;
    proposees = reponse.lieux.map(creerTuile);
    // Un emplacement a pu être choisi pendant le chargement.
    montrerTuiles([...tuiles, ...proposees.filter((x) => x.lieu.chemin !== tuiles[0]?.lieu.chemin)].slice(0, NOMBRE_TUILES));
    evaluer();
    viser();
  }, (e) => { erreur.textContent = texteErreur(e); });
  lireSelection();

  async function lancer() {
    if (!choisi || valider.disabled) return;
    const lieu = choisi;
    valider.disabled = true;
    valider.textContent = t('destination.controle');
    erreur.replaceChildren();
    try {
      await restaurer(chemins, elements, { chemin: lieu.chemin, dossier: lieu.dossier, affiche: nommerLieu(lieu) });
      // Fenêtre fermée pendant les derniers contrôles : la personne a renoncé.
      if (d.open) d.close(); else api.Cancel();
    } catch (e) {
      const info = infoErreur(e);
      // L'emplacement a changé depuis l'affichage.
      if (info.code === 'place_insuffisante') lieu.manque = Number(info.valeurs.manque);
      else if (info.code === 'dossier_existe') lieu.dossier = info.valeurs.dossier;
      else if (info.code.startsWith('destination_')) lieu.probleme = info.code;
      voulu = lieu;
      evaluer(true);
      erreur.replaceChildren(texteErreur(e));
      const chemin = info.valeurs?.parent;
      if (chemin) {
        // Nom impossible à transmettre à restic : proposer son dossier.
        const nomDossier = segments(chemin).pop();
        erreur.append(bouton(nomDossier ? t('destination.parent', { nom: nomDossier }) : t('touteLaSauvegarde'), async () => {
          elements = [{ nom: nomDossier ?? '', chemin, type: 'dir', taille: 0 }];
          chemins = [chemin];
          erreur.replaceChildren();
          await lireSelection();
          // Le dossier est plus gros que le fichier : l'emplacement choisi doit convenir aussi.
          if (d.open && choisi === lieu) lancer();
        }));
      }
    } finally {
      valider.textContent = t('destination.ici');
    }
  }
}

const cheminLisible = (chemin) => lisible(chemin, t('racine'));

function typeLisible(e) {
  if (e.type === 'symlink') return t('proprietes.lien');
  if (e.type !== 'file') return t('proprietes.special');
  return extension(e.nom).toUpperCase() || t('proprietes.fichier');
}

const imageDe = (e) => (estDossier(e) ? icones.grandDossier() : iconeFichier(e.nom));

// Un dossier, un fichier ou plusieurs éléments : même mise en page, seuls les chiffres changent.
export function proprietes(elements, recuperer) {
  const seul = elements.length === 1 ? elements[0] : null;
  const chemins = elements.map((e) => e.chemin);
  const parents = [...new Set(chemins.map(parent))];
  const ensemble = seul && estEnsemble(seul.chemin) ? ensembleDe(seul.chemin) : null;
  const tout = seul?.chemin === '/';
  const ligne = (cle, valeur) => {
    const dd = el('dd', { texte: valeur, title: valeur });
    return [dd, el('div', {}, el('dt', { texte: t(`proprietes.${cle}`) }), dd)];
  };
  const attente = t('poids.attente');
  const [taille, blocTaille] = ligne('taille', attente);
  const [dossiers, blocDossiers] = ligne('dossiers', attente);
  const [fichiers, blocFichiers] = ligne('fichiers', attente);
  const chiffres = [blocTaille, ...(seul && !estDossier(seul) ? [ligne('type', typeLisible(seul))[1]] : [blocDossiers, blocFichiers])];

  const details = [];
  if (ensemble) details.push(ligne('origine', origine(ensemble))[1]);
  else if (seul && !tout) details.push(ligne('modifie', jour(seul.modifie) || t('proprietes.indisponible'))[1]);
  const uneVersion = !tout && new Set(chemins.map(ensembleDe)).size === 1;
  details.push(ligne(uneVersion ? 'sauvegarde' : 'versions', versionsDe(chemins, true))[1]);

  const nom = seul ? seul.nom || t('racine') : decrire(elements);
  const ou = tout ? t('touteLaSauvegarde') : parents.length === 1 ? cheminLisible(parents[0]) : t('proprietes.divers');
  // Plusieurs éléments : deux images superposées, un dossier s'il y en a un.
  const modele = elements.find(estDossier) ?? { nom: '', type: 'file' };
  const image = seul ? el('div', { class: 'image' }, imageDe(seul)) : el('div', { class: 'image pile' }, imageDe(modele), imageDe(modele));

  const d = dialogue({ classe: 'proprietes' },
    el('div', { class: 'entete-proprietes' }, image,
      el('div', { class: 'titres' }, el('h2', { texte: nom, title: nom }), el('p', { texte: ou, title: ou }))),
    el('div', { class: 'corps-proprietes' },
      el('dl', { class: 'chiffres' }, ...chiffres), el('dl', { class: 'details-proprietes' }, ...details),
      el('div', { class: 'actions' }, bouton(t('action.fermer'), () => d.close()),
        bouton(t('action.restaurer'), () => { d.close(); recuperer(elements); }, 'principal'))));

  const ecrire = (dd, texte) => { dd.textContent = dd.title = texte; };
  const inconnu = () => [taille, dossiers, fichiers].forEach((dd) => { dd.textContent = '–'; dd.title = t('proprietes.indisponible'); });
  peser(chemins).then((p) => {
    if (!p.connu) return inconnu();
    // Les dossiers sélectionnés comptent aussi, sauf s'ils sont déjà dans un autre.
    const dessus = seul ? 0 : elements.filter((e) => estDossier(e) && !elements.some((a) => estDossier(a) && e.chemin.startsWith(`${a.chemin}/`))).length;
    ecrire(taille, poids(p.octets));
    ecrire(dossiers, nombre(p.dossiers + dessus));
    ecrire(fichiers, nombre(p.fichiers));
  }, inconnu);
}

export function listeAvertissements(avertissements) {
  const d = dialogue({ classe: 'destination' },
    el('h2', { texte: t('fin.listeTitre') }), el('p', { class: 'aide', texte: t('fin.listeAide') }),
    el('ul', { class: 'avertissements' }, ...avertissements.map((a) => el('li', { title: a.details },
      el('strong', { texte: a.element }), el('small', { texte: texteErreur(a) })))),
    el('div', { class: 'actions' }, bouton(t('action.fermer'), () => d.close())));
}

export function detailsErreur(erreur, titre = t('avis.titreErreur')) {
  const info = infoErreur(erreur);
  const d = dialogue({ classe: 'petite' },
    el('h2', { texte: titre }), el('p', { texte: texteErreur(info) }),
    info.details ? el('details', {}, el('summary', { texte: t('fin.detailsTechniques') }), el('pre', { texte: info.details })) : null,
    el('div', { class: 'actions' }, bouton(t('action.fermer'), () => d.close())));
}
