# Récupérer mes fichiers

Application de bureau pour ouvrir un dépôt restic chiffré, parcourir ses fichiers en clair et récupérer ce que l'on veut en quelques clics.

Ce fichier est la référence du projet pour Claude Code : il décide du comportement. `docs/captures/` montre l'apparence attendue.

## 1. Objectif

Après une panne ou un sinistre, n'importe qui doit pouvoir récupérer ses fichiers avec trois choses : un ordinateur, le dossier chiffré et le mot de passe. Rien d'autre à installer, aucune commande à taper.

**Parcours principal :**

1. Choisir le dossier chiffré et saisir le mot de passe.
2. Parcourir les fichiers comme dans l'Explorateur Windows ou le Finder.
3. Clic droit > **Récupérer…**
4. Choisir l'emplacement.
5. Suivre la progression, puis ouvrir le dossier récupéré.

### Principes non négociables

- **Lecture seule.** L'application ne modifie, ne verrouille et ne supprime jamais rien dans le dépôt.
- **Rien n'est écrasé.** Chaque restauration va dans un nouveau dossier daté.
- **Le mot de passe n'est jamais enregistré**, ni affiché dans un journal, ni passé en argument de commande.
- **Autonome.** restic est livré avec l'application. Aucun accès à Internet n'est nécessaire.
- **Honnête.** Une restauration partielle n'est jamais présentée comme réussie.

### La sauvegarde et la destination

La fenêtre principale montre **toujours la sauvegarde**. La destination n'apparaît qu'au moment de récupérer, dans sa propre fenêtre et dans le message de fin. Dans cette fenêtre, la sauvegarde est l'en-tête bleu clair `#eaf2fd` et la destination le bloc gris clair `#f4f4f6`.

La destination peut être un disque externe ou un partage réseau : ne jamais écrire « sur cet ordinateur » ni « vers cet ordinateur » à l'écran (vérifié par `TestVocabulary`). Donner le nom de l'emplacement.

Mots interdits dans l'interface : dépôt, snapshot, source, cible.

### Un seul verbe : « récupérer »

- À l'écran, l'action s'appelle toujours **récupérer** (nom : « récupération »), pour un dossier, un fichier, toute la sauvegarde ou un double-clic sans aperçu.
- Mots interdits à l'écran : « restaurer », « restauration », « télécharger », « enregistrer ». Le dossier **Téléchargements** garde son nom.
- La règle vaut pour les boutons, menus, messages, erreurs, confirmations, demandes d'autorisation de macOS, noms des dossiers créés et README. Un test la vérifie (`TestVocabulary`).
- Elle ne concerne ni le code interne, ni les commandes restic, ni les passages techniques de ce document, où « restaurer » désigne la même action.

### Hors périmètre

Créer des sauvegardes, élaguer, supprimer des snapshots, réparer un dépôt, planifier des tâches. Backrest s'en charge.

## 2. Choix techniques

| Élément | Choix |
|---|---|
| Langage | Go |
| Fenêtre et interface | Wails v3, dernière version stable (jamais une « nightly »), version figée dans `go.mod` |
| Front | HTML, CSS et JavaScript simples, sans framework ni bibliothèque d'interface |
| Moteur | Binaire officiel restic 0.20.0 ou plus récent, appelé en ligne de commande avec `--json` |
| Plateformes | macOS (Apple Silicon et Intel) et Windows 10/11 64 bits |
| Langue | Français uniquement en v1, textes regroupés dans un seul fichier |

Avant d'utiliser une fonction de Wails, vérifier la documentation de la version installée : la v3 diffère beaucoup de la v2.

### Pourquoi appeler le binaire restic

Les paquets internes de restic ne sont pas une API publique. La sortie JSON est documentée, et le binaire officiel peut être vérifié et mis à jour sans toucher à notre code.

## 3. Structure du projet

```
restaurateur-restic/
├── main.go                       # démarrage, fenêtre et menu
├── binaire_darwin.go, _windows.go   # où trouver restic sur chaque système
├── ressources_windows_amd64.syso    # icône et manifeste Windows, générés ; Go les veut à la racine
├── internal/
│   ├── restic/                   # seul endroit qui lance le binaire restic
│   ├── system/                   # code propre à chaque système (_darwin.go, _windows.go)
│   └── app/                      # service exposé à l'interface, et la démo (demo.zip)
├── frontend/                     # interface : un module JavaScript par zone, textes dans textes.json
├── ressources/                   # icônes, Info.plist, manifeste Windows
├── scripts/                      # construire, vérifier restic, refaire la démo et la liste des licences
├── testdata/                     # script qui fabrique une fausse sauvegarde
├── third_party/                  # binaires officiels de restic, et toutes les licences
├── docs/captures/                # captures de l'application, faites avec la démo
└── build/                        # résultat des constructions, jamais publié
```

## 4. Écrans

### 4.1 Ouverture

Référence visuelle : `docs/captures/ouverture.png`.

- Deux moitiés : à gauche, l'illustration (`frontend/img/ouverture.svg`) sur fond `#e0ecfd` ; à droite, le titre « Ouvrir une sauvegarde » (44 px) et le formulaire sur fond blanc. Champs et bouton : 60 px de haut, arrondis 13 px.
- L'illustration reste **toujours à gauche**, même à la taille minimale de la fenêtre : c'est un logiciel pour ordinateur. Le titre et les marges se réduisent, la disposition ne change pas.
- Pas de texte d'aide ni de message « Lecture seule » sur cet écran.
- Champ **Dossier chiffré** : bouton « Parcourir… » (fenêtre du système), saisie manuelle et glisser-déposer.
- Dès qu'un dossier est choisi, le contrôler et afficher « Sauvegarde reconnue » avec une bordure verte, ou une erreur précise avec une bordure rouge.
- Accepter aussi le dossier **parent** : s'il contient un seul dépôt, l'utiliser. S'il en contient plusieurs, demander lequel.
- Champ **Mot de passe** masqué par défaut, avec un œil dans le champ pour l'afficher ou le masquer (œil barré = masqué). Touche Entrée pour valider.
- Pendant l'ouverture, bouton désactivé avec le texte « Ouverture… ».
- Mot de passe incorrect : garder le dossier saisi, replacer le curseur dans le champ mot de passe.
- Petit bouton discret **Démo**, en bas à droite : ouvre en un clic la fausse sauvegarde livrée avec l'application (`internal/app/demo.zip`, fabriquée par `scripts/creer-demo.sh`), sans rien saisir. Elle contient les dossiers habituels de Windows (Bureau, Documents, Images, Musique, Téléchargements, Vidéos), avec trois versions chacun et de vrais fichiers qui s'ouvrent. Elle est extraite dans le dossier temporaire privé, n'entre pas dans les derniers chemins, et un message signale que ses fichiers sont fictifs.
- Mémoriser uniquement les 5 derniers **chemins** de dépôts, jamais les mots de passe.

Un dépôt valide contient un fichier `config` et les dossiers `data`, `keys` et `snapshots`.

### 4.2 Explorateur

Référence visuelle : `docs/captures/explorateur.png`. Pas de bandeau au-dessus de la barre d'outils.

**Une seule arborescence :** la racine s'appelle « Sauvegarde ». Ses enfants directs sont les dossiers sauvegardés (immich, syncthing, pbs…), un par ensemble machine + chemins.

**À gauche, zone principale :** le contenu du dossier courant.

- Affichage en icônes (par défaut) ou en liste (nom, taille, date), choix mémorisé.
- Dossiers d'abord, puis fichiers. Tri naturel en français (« photo 2 » avant « photo 10 »).
- Clic : sélectionner.
- **Double-clic sur un dossier** : y entrer. **Double-clic sur un fichier** : aperçu, ou fenêtre **Récupérer…** si l'aperçu est impossible (voir 4.7).
- **Sélection à la souris** : clic gauche maintenu depuis une zone vide, puis déplacement. Un rectangle bleu apparaît et sélectionne tout ce qu'il touche. Défilement automatique près des bords. Avec Cmd/Ctrl, ajouter à la sélection existante.
- **Ctrl + clic (Windows) ou Cmd + clic (Mac)** : ajouter ou retirer un élément de la sélection. Sur Mac, Ctrl + clic reste un clic droit, comme partout dans le système.
- **Maj + clic** : sélectionner tous les éléments entre le dernier cliqué et celui-ci. Clic dans le vide : désélectionner.

**À droite, arborescence :** uniquement les dossiers.

- Flèche pour déplier, clic sur le nom pour ouvrir le dossier à gauche.
- Le dossier courant est surligné et ses parents sont dépliés automatiquement.
- Les deux zones restent toujours synchronisées.
- Panneau redimensionnable et masquable. Masqué par défaut sous 800 px de large.

**En haut :** précédent, chemin cliquable, version (voir 4.3), icônes/liste, recherche, bouton pour masquer l'arborescence, puis, après un trait, **Fermer la sauvegarde**.

**Fermer la sauvegarde** :

- Revient à l'écran d'ouverture : dossier conservé, mot de passe oublié. Même action que Cmd/Ctrl + O.
- Sous 1100 px de large, seule l'icône reste, avec son nom en infobulle.
- Pendant une récupération, demander d'abord : **Annuler et fermer** (secondaire) ou **Continuer la récupération** (principal, choisi par défaut au clavier). Si la récupération se termine pendant la question, la fenêtre se ferme et le résultat s'affiche.

**En bas, à gauche :** le détail de la sélection, dossiers puis fichiers, accordé correctement.

| Sélection | Texte |
|---|---|
| Aucune, dans un dossier | « « Documents » : 8 éléments (4,2 Mo) » |
| Aucune, dans « Sauvegarde » | « Toute la sauvegarde, dernières versions (29 Go) » |
| Aucune, pendant une recherche | « 2 résultats » |
| Un dossier | « 1 dossier sélectionné (2,9 Mo) » |
| Un fichier | « 1 fichier sélectionné (92 Ko) » |
| Mélange | « 2 dossiers et 1 fichier sélectionnés (7,1 Mo) » |
| Racine de l'arborescence | « Toute la sauvegarde sélectionnée, dernières versions (29 Go) » |

Ne jamais afficher « Clic droit pour récupérer. » ni une autre consigne de clic droit (vérifié par `TestVocabulary`).

Un dossier visé par un clic droit dans l'arborescence compte comme une sélection.

Le poids est la somme des fichiers sélectionnés, sous-dossiers compris. Tant que la taille d'un dossier n'est pas connue, afficher « calcul… » à la place du poids, sans bloquer la navigation. La fenêtre de destination affiche le même poids.

**En bas, à droite :** bouton **Récupérer…**, **toujours présent**. Il restaure la sélection, sinon le dossier affiché, surligné dans l'arborescence ; dans « Sauvegarde », c'est toute la sauvegarde. Pendant une recherche sans sélection, il est grisé. Pendant une copie, il laisse la place à la progression. Il double volontairement le clic droit, que tout le monde ne pense pas à essayer.

### 4.3 Versions

- Chaque dossier sauvegardé a ses propres versions (les snapshots). La plus récente est affichée par défaut.
- Bouton **Version du…** en haut, visible dès qu'un dossier sauvegardé est ouvert ou sélectionné, aussi pendant l'aperçu. Il ouvre la liste, de la plus récente à la plus ancienne. Même liste par clic droit > **Choisir une version…**
- Changer la version d'un dossier ne change pas celle des autres. Une ancienne version est signalée : « Ancienne version : … » et date dans l'arborescence.
- Récupérer **« Sauvegarde »** prend toujours la **dernière version** de chaque dossier, même si une ancienne est affichée. Chaque dossier va dans son propre sous-dossier. Si l'un échoue, les autres sont restaurés et l'échec est signalé.
- À l'ouverture, afficher « Sauvegarde », ou directement le contenu s'il n'y a qu'un dossier sauvegardé. Les dossiers techniques au-dessus (`/data/sources/…`) sont masqués ; le chemin d'origine est dans Propriétés.
- Au changement de version, rester dans le même dossier s'il existe, sinon remonter au parent le plus proche et le signaler. Pendant un aperçu, afficher le fichier dans cette version, ou fermer l'aperçu en le signalant s'il n'y existe pas.

### 4.4 Menu clic droit

Un vrai menu contextuel, sobre et compact, comme celui du système : lignes de 30 px, texte normal, sans icône. Seule la ligne **survolée** devient bleue. Rien n'est mis en avant à l'ouverture du menu.

| Clic droit sur | Ouvrir | Récupérer… | Propriétés |
|---|---|---|---|
| Un dossier | y entrer | ce dossier | oui |
| Un fichier | comme le double-clic (4.7) | ce fichier | oui |
| Plusieurs éléments | absent | toute la sélection | total de la sélection |
| Une zone vide | absent | la sélection, sinon le dossier courant | oui |
| Un dossier de l'arborescence | l'afficher à gauche | ce dossier et son contenu | oui |
| La racine de l'arborescence | l'afficher à gauche | toute la sauvegarde | oui |

Ordre : Ouvrir, Récupérer…, Choisir une version… (dossier sauvegardé ayant plusieurs versions), séparateur, Propriétés. Une action impossible est absente, pas grisée.

**Propriétés** ouvre une fenêtre de 460 px. Référence visuelle : `docs/captures/proprietes.png`.

- En-tête bleu clair : grande icône, nom, emplacement. Puis les chiffres en grand, les détails, et les boutons **Fermer** et **Récupérer…**.

| Cas | Chiffres | Détails |
|---|---|---|
| Un dossier | Taille, Dossiers, Fichiers (sous-dossiers compris) | Modifié le, Version sauvegardée le |
| Un fichier | Taille, Type | Modifié le, Version sauvegardée le |
| Plusieurs éléments | Taille, Dossiers, Fichiers (total) ; icône double ; nom « 2 dossiers et 1 fichier » | Version sauvegardée le |
| Un dossier sauvegardé (immich, pbs…) | comme un dossier | Origine (machine et chemin), Version sauvegardée le |
| « Sauvegarde » | comme un dossier | Versions : « Dernières versions » |

- **Récupérer…** ferme la fenêtre et ouvre la destination avec la même sélection.
- Tant qu'une valeur n'est pas calculée : « … ». Les hauteurs sont fixes, la fenêtre ne change pas de taille.
- Échap, **Fermer** ou un clic à l'extérieur ferment la fenêtre, comme toutes les fenêtres (voir « Fenêtres », section 5).

- Dans l'arborescence, le clic droit surligne le dossier visé **sans changer** le dossier affiché à gauche.
- Clic droit sur un élément non sélectionné : il devient la seule sélection. Sur un élément déjà sélectionné : toute la sélection est conservée.
- Le menu reste toujours entièrement visible dans la fenêtre. Échap ou un clic ailleurs le ferme.
- Désactiver le menu contextuel par défaut du navigateur intégré.

### 4.5 Destination

Référence visuelle : `docs/captures/destination.png`.

**En-tête**

- Titre : « Récupérer « Berceuse.m4a » », « Récupérer 2 dossiers et 1 fichier » ou « Récupérer toute la sauvegarde ». Compter seulement les éléments sélectionnés, pas leur contenu.
- Dessous : « 23 Ko, version du 29 déc. 2026, 04:00 ». Aucun message sur l'aperçu impossible.

**Emplacements**

- **Toujours 4 tuiles**, avec l'espace libre. Par priorité : l'emplacement choisi à la main, les derniers utilisés (du plus récent au plus ancien), puis les plus courants : Bureau, Téléchargements, disques externes, partages réseau (« Réseau, 6,3 To libres »), Documents, Images, dossier de l'utilisateur. Les moins utiles sortent ; si tout a déjà servi, garder les 4 derniers utilisés.
- Ne pas afficher les emplacements protégés, ni le volume de la sauvegarde ouverte.
- **Choisir un autre emplacement…** ouvre la fenêtre de sélection du système, au dernier emplacement utilisé. L'emplacement choisi devient la première tuile, sélectionnée, avec son nom (« salut » pour Bureau/salut), et la dernière tuile sort. S'il a déjà sa tuile, elle est sélectionnée sans bouger.
- Cliquer sur une tuile ne change pas l'ordre. Un emplacement compte comme utilisé quand une récupération y est lancée.
- **Ne jamais sélectionner une tuile où la récupération est impossible.** S'il manque de la place, la tuile est désactivée et dit combien, en rouge. Le premier emplacement utilisable est choisi par défaut ; s'il n'y en a aucun, « Récupérer » est désactivé.
- Annuler la fenêtre du système n'est **jamais** une erreur, ici comme pour « Parcourir… ». Sous Windows, Wails signale l'annulation par une erreur : toujours passer par `pickFolder` dans `service.go`.
- Un autre emplacement sans assez de place, protégé ou situé dans la sauvegarde est affiché dans sa tuile, désactivée, et dans le bloc, avec la raison en rouge, et « Récupérer » est désactivé.
- Le poids doit être connu avant de choisir : en attendant, les tuiles et le bouton sont désactivés. S'il ne peut pas être calculé, le choix reste possible.

**Bloc « Ton fichier sera ici » / « Tes fichiers seront ici »**

- Il montre exactement ce qui sera créé et change à chaque choix : emplacement, dossier daté, éléments. « Ton fichier » seulement pour un fichier unique.
- L'emplacement est montré avec son chemin complet, à partir du dossier de l'utilisateur (« camille/Bureau/salut »), sinon depuis le début (« D:/Photos », « /Volumes/Disque externe »). Un chemin long passe à la ligne, il n'est jamais coupé.
- Plus de 3 éléments : les 2 premiers, puis « et X autres éléments ».
- Les éléments viennent de `Layout`, qui suit la même logique que la copie : toute la sauvegarde donne un dossier par dossier sauvegardé ; des résultats de recherche pris dans plusieurs dossiers sont rangés dans leurs dossiers d'origine.
- Nom du dossier : `Fichiers récupérés 2026-12-31 16h04`, fixé à l'ouverture de la fenêtre. S'il existe déjà à cet emplacement, afficher et utiliser ` (2)`. S'il est pris entre-temps, ne rien copier, afficher le nouveau nom et attendre un nouveau clic.

Contrôles refaits juste avant de lancer : dossier existant, écriture possible, destination hors du dépôt, espace suffisant. En cas de refus, ne jamais basculer seul vers un autre emplacement.

### 4.6 Progression et fin

- Barre en bas : « Récupération de « Impôts »… », pourcentage, volume récupéré et total, bouton **Annuler**. La navigation reste possible.
- Une seule restauration à la fois.
- Quatre fins possibles :

| État | Message |
|---|---|
| Réussie | « Récupération terminée et vérifiée » + élément et emplacement + **Ouvrir dans le Finder** (« dans l'Explorateur » sous Windows) |
| Avec avertissements | Nombre d'éléments concernés + liste consultable |
| Annulée | « Récupération annulée. Les fichiers déjà copiés sont incomplets. » |
| Échouée | « La récupération a échoué. » + cause en français + détails techniques repliés |

- Fermer la fenêtre pendant une restauration demande une confirmation.

### 4.7 Fonctions complémentaires

- **Recherche** dans toute la sauvegarde affichée, sans tenir compte des majuscules ni des accents. Chaque résultat indique son dossier et se restaure par clic droit.

#### Aperçu au double-clic

**Rien n'est jamais copié sans un clic sur « Récupérer » dans la fenêtre de destination**. C'est le seul chemin de copie de l'application.

| Type de fichier | Action |
|---|---|
| Images (JPG, PNG, GIF, WebP), PDF, textes, Markdown, code, configuration | Aperçu dans l'application |
| Tout le reste (Word, Excel, vidéos, archives, programmes…) | Fenêtre de destination (4.5) |
| Fichier affichable de plus de 50 Mo | Fenêtre de destination (4.5) |

- **Rester léger** : n'afficher que ce que le moteur web intégré affiche sans rien ajouter à l'application. Pas de lecteur audio ou vidéo, pas de visionneuse Word ou Excel. Si un aperçu est lourd ou gêne l'utilisation, le retirer.
- L'aperçu occupe toute la fenêtre, avec **Retour** (ou Échap), la version et **Récupérer…**. Au retour, dossier, sélection et défilement sont conservés.
- Lire le fichier avec `restic dump` et l'afficher avec le moteur web intégré. Si l'affichage échoue, le dire ; **Récupérer…** reste en haut.
- HTML et SVG s'affichent comme du **texte**, pour ne jamais exécuter leur contenu.
- Quand l'aperçu est impossible, la fenêtre de destination s'ouvre sans message particulier. Ne jamais ouvrir ni lancer le fichier automatiquement.
- Entrée gardée enfoncée ne valide jamais une fenêtre qui vient de s'ouvrir.

## 5. Design

Style Apple sobre d'avant l'effet « verre » : fond blanc, panneau latéral gris très clair, contrastes doux, une seule couleur d'accent. Pas de dégradé, pas de transparence floue, pas de titre répété.

### Couleurs

| Rôle | Valeur |
|---|---|
| Fond principal | `#ffffff` |
| Panneau latéral | `#f6f6f7` |
| La sauvegarde : fond / bordure / texte | `#eaf2fd` / `#cfe0f7` / `#0a3f86` |
| Bloc « Tes fichiers seront ici » | `#f4f4f6` |
| Étiquette « Nouveau » : fond / texte | `#d9efdf` / `#14602f` |
| Bordures | `#e4e4e8` |
| Bordures des champs et boutons | `#d3d3d9` |
| Texte | `#1d1d1f` |
| Texte secondaire | `#63636a` |
| Accent | `#0a64d8` |
| Sélection : fond / bordure | `#e3eefc` / `#a9cbf5` |
| Dossier courant dans l'arbre | `#e1e1e6` |
| Dossiers : arrière / avant | `#5aa2ee` / `#83bdf7` |
| Succès | `#1b7a41` |
| Erreur | `#b3261e` |

Déclarer ces valeurs en variables CSS dès le départ, pour pouvoir ajouter un mode sombre plus tard.

### Mesures

- Police du système : `-apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif`. Texte 14 px, champs 15 px, secondaire 12 à 13 px, titres 20 à 26 px (44 px à l'ouverture).
- Arrondis : 9 px (boutons, champs), 11 px (menus, tuiles), 15 px (fenêtres).
- Tuiles : 136 px de large minimum, espacées de 8 px. Arbre : 280 px, décalage de 16 px par niveau.
- Fenêtre : 1280 × 800 par défaut, 760 × 560 minimum.

### Boutons

Un seul style partagé, la classe `.bouton` de `style.css`, créée par `bouton()` dans `outils.js`. Ne jamais le recopier ni le redéfinir dans une fenêtre.

| Bouton | Fond | Survol | Appuyé | Texte |
|---|---|---|---|---|
| Secondaire (par défaut) : Annuler, Fermer… | `#eeeef1` | `#e3e3e8` | `#d7d7dd` | `#1d1d1f` |
| Principal (`.principal`) | `#0a64d8` | `#0958be` | `#084ca5` | blanc |

- Sans bordure. Au clavier : contour `#0a64d8` de 2 px.
- **Un seul bouton principal par fenêtre.** Une fenêtre qui ne fait qu'informer peut n'en avoir aucun.
- Exceptions, avec leur propre style : barre d'outils, choix de la version, « Parcourir… », l'œil du mot de passe et « Démo ».

### Fenêtres

Toutes passent par `dialogue()` dans `dialogue.js` :

- Un clic en dehors ou Échap ferme la fenêtre, comme **Annuler** ou **Fermer**, sans rien lancer.
- Le clic doit commencer **et** finir en dehors.
- « Une récupération est en cours » : un clic en dehors ou Échap continue la récupération, jamais l'inverse.

### Clavier et accessibilité

| Touche | Action |
|---|---|
| Tab, Maj + Tab | Passer d'un élément à l'autre, en boucle |
| Flèches | Se déplacer |
| Entrée | Ouvrir (comme le double-clic) |
| Retour arrière | Dossier précédent |
| Cmd/Ctrl + A | Tout sélectionner |
| Cmd/Ctrl + F | Rechercher |
| Cmd/Ctrl + O | Fermer la sauvegarde |
| Cmd/Ctrl + R | Récupérer la sélection, sinon le dossier affiché |
| Échap | Fermer le menu, l'aperçu ou la fenêtre |
| Alt + Entrée (Windows), Cmd + I (Mac) | Propriétés |
| Flèches et Entrée dans le menu | Choisir une action |

**Navigation avec Tab :**

- Tab atteint tous les boutons et champs. Sur Mac, cela exige `TabFocusesLinks` dans `main.go` : sans ce réglage, macOS ne s'arrête que sur les champs.
- La liste, l'arborescence et un groupe de choix comptent chacun pour un seul arrêt ; on s'y déplace avec les flèches.
- Dans une fenêtre, Tab n'en sort pas. À sa fermeture, on revient où l'on était.
- Le clavier n'est jamais perdu : si l'élément utilisé disparaît, reprendre dans la liste. Ne jamais le placer seul sur **Annuler** pendant une copie.

Vrais boutons et champs HTML, focus visible, contraste de texte d'au moins 4,5:1, aucune information donnée par la couleur seule, animations coupées si le système le demande.

## 6. Utilisation de restic

### Règles communes

- Options sur chaque commande : `--json --no-lock --cache-dir <dossier temporaire de l'application>`.
- Mot de passe et dépôt transmis par les variables d'environnement `RESTIC_PASSWORD` et `RESTIC_REPOSITORY` du processus enfant. Retirer d'abord toutes les variables `RESTIC_*` héritées.
- Lancer avec une liste d'arguments, jamais à travers un shell.
- Sous Windows, masquer la fenêtre de console.
- Chaque commande est liée à un `context` pour pouvoir être annulée.

### Commandes

| Besoin | Commande |
|---|---|
| Ouvrir et lister les dates | `restic snapshots` |
| Contenu d'un dossier | `restic ls <id> <dossier>` |
| Contenu complet (tailles, recherche) | `restic ls <id>` |
| Restaurer | `restic restore <id>:<dossier parent> --target <destination> --include-file <fichier> --verify` |
| Aperçu au double-clic | `restic dump <id> <fichier>` |

### Codes de sortie

| Code | Message |
|---|---|
| 10 | Ce dossier n'est pas une sauvegarde restic. |
| 12 | Mot de passe incorrect. |
| Autre | Message restic traduit si connu, sinon affiché dans les détails |

### Pièges à traiter

1. **Sélection multiple :** écrire les noms dans un fichier pour `--include-file`. La ligne de commande a une longueur limitée sous Windows.
2. **Caractères spéciaux :** `*`, `?` et `[` sont interprétés par restic. Les écrire `[*]`, `[?]` et `[[]`. Hors Windows, doubler aussi `\`.
3. **Symbole `$` :** restic remplace les variables dans ce fichier. Écrire `$$` pour un `$`.
4. **Ancrage :** chaque nom commence par `/`, sinon un fichier du même nom dans un sous-dossier serait aussi restauré.
5. **Retour à la ligne dans un nom :** impossible dans ce fichier. Proposer de restaurer le dossier parent.
6. **Dossier entier sélectionné :** ne passer aucun filtre.
7. **Chemins :** ceux du dépôt utilisent toujours `/`, même sous Windows. Ne jamais les manipuler avec `filepath`, utiliser `path`.
8. **`ls` renvoie aussi le dossier demandé :** ne garder que ses enfants directs.
9. **Lignes JSON longues :** augmenter la taille du tampon de lecture.
10. **Noms invalides sous Windows** (`:`, `?`, `CON`…) : signaler les fichiers concernés, ne pas échouer en silence.

### Performances

- Charger un dossier à la demande et garder le résultat en mémoire.
- restic ne donne pas la taille des dossiers. La calculer en arrière-plan avec une lecture complète, et afficher « … » en attendant. La navigation ne doit jamais l'attendre.
- Utiliser cette même lecture pour la recherche.
- N'afficher que les éléments visibles au-delà de 500 éléments dans un dossier.
- Objectif : interface fluide avec 200 000 fichiers.

## 7. Sécurité

- Garder le mot de passe en mémoire uniquement tant que le dépôt est ouvert, puis abandonner toute référence.
- Aucun journal ne contient le mot de passe ni le contenu des fichiers.
- Dossier temporaire privé, supprimé à la fermeture. Au démarrage, supprimer les restes d'un arrêt brutal.
- Afficher les noms de fichiers avec `textContent`, jamais `innerHTML` : un nom peut contenir du HTML.
- Refuser une destination située dans le dépôt, liens symboliques compris.
- Aucune télémétrie, aucun appel réseau.
- N'ouvrir qu'un vrai dossier reconnu : restic accepterait aussi une adresse (`sftp:`, `rest:`…).
- Ne pas croire ce qu'annonce une sauvegarde : un aperçu s'arrête à 50 Mo réellement lus, et les noms `.` et `..` sont remplacés.
- Le dossier créé par une récupération n'est lisible que par son propriétaire.
- Politique de contenu stricte (`policy.go`) : ni script ni style en ligne. Passer par `el()` pour un attribut `style`.
- macOS : signature avec l'option `runtime`, contre l'injection de code.
- Vérifier l'empreinte SHA-256 des binaires restic avant chaque compilation.

## 8. Distribution

- **macOS :** un `.app` universel, avec restic dans `Contents/MacOS/`. Signature locale (ad hoc). Prévoir dans `Info.plist` les textes d'autorisation pour les volumes réseau, les disques externes, le Bureau, Documents et Téléchargements.
- **Windows :** un seul `.exe`, avec restic intégré puis extrait dans le dossier temporaire privé. L'interface repose sur WebView2, présent sur Windows 11 : prévoir un message clair s'il manque.
- Inclure les licences de restic et de tous les composants compilés (`third_party/LICENCES.txt`).
- Sans signature payante, macOS et Windows affichent un avertissement au premier lancement. Expliquer la marche à suivre dans le README.
- La version macOS se compile sur un Mac.

### Portable et sans droits administrateur

- Aucune installation : l'application se lance depuis le disque, une clé USB ou un partage réseau.
- Ne **jamais** demander de droits administrateur. Sous Windows, le manifeste indique `asInvoker`.
- Aucun service, aucune clé de registre, aucun fichier écrit à côté de l'application : la clé USB peut être en lecture seule.
- Les préférences (affichage, derniers chemins, emplacements utilisés) vont dans le dossier de configuration de l'utilisateur. Si elles ne peuvent pas être écrites, l'application fonctionne sans.
- Destination protégée par le système : expliquer le refus et proposer un autre emplacement, sans demander d'élévation.
- Les fichiers restaurés appartiennent à l'utilisateur qui lance l'application. Ne pas compter comme erreur l'impossibilité de rétablir le propriétaire d'origine.

## 9. Tests

`testdata/` contient un script qui crée un dépôt avec deux snapshots et des noms pièges :

```
photo[1]*.jpg      photo1x.jpg       prix $HOME.txt
#note.txt          !important.txt    « espace au début ».txt
back\slash.txt     <img src=x>.txt   impôts.pdf (2 versions)
```

Vérifications obligatoires :

- [ ] Chaque nom piège se restaure seul, sans entraîner son voisin.
- [ ] Un dossier restauré est identique à l'original, octet par octet.
- [ ] L'ancienne version d'un fichier est bien l'ancienne.
- [ ] Les empreintes de tous les fichiers du dépôt sont identiques avant et après.
- [ ] L'application fonctionne avec un dépôt en lecture seule.
- [ ] Mauvais mot de passe, mauvais dossier, disque plein, réseau coupé : message clair, pas de plantage.
- [ ] Clic droit dans l'arborescence : le bon dossier est restauré, l'affichage à gauche ne change pas.
- [ ] Double-clic sur un programme ou un script : la fenêtre de destination s'ouvre, rien n'est copié ni exécuté.
- [ ] Annuler arrête bien le processus restic.
- [ ] Le mot de passe n'apparaît ni dans les journaux ni dans la liste des processus.
- [ ] L'application fonctionne depuis une clé USB en lecture seule, avec un compte sans droits administrateur.
- [ ] Fermer l'application ne laisse aucun fichier temporaire.

## 10. Avant de livrer

1. `go vet ./...` et `GOOS=windows go vet ./...`
2. `go test ./internal/...`, mais pas pendant une construction : le binaire restic y est remplacé.
3. `scripts/rassembler-licences.sh` si une dépendance a changé.
4. `scripts/construire-mac.sh` et `scripts/construire-windows.sh`, puis lancer l'application.

Le dépôt est public : aucun nom, chemin ou contenu réel dans les fichiers, les tests et les captures.

## 11. Règles pour Claude Code

- Ne jamais lancer sur un dépôt réel une commande qui écrit : `forget`, `prune`, `unlock`, `repair`, `migrate`, `init`, `backup`, `key`, `tag`, `rewrite`. Les tests utilisent uniquement un dépôt créé dans un dossier temporaire.
- Ne pas ajouter de dépendance sans expliquer pourquoi et demander l'accord.
- Une étape à la fois. Ne pas anticiper les suivantes.
- Code, noms et commentaires simples. Commenter le pourquoi, pas le quoi.
- Textes d'interface en français, courts, sans jargon. Toujours « la sauvegarde », jamais « sur cet ordinateur », et un seul verbe : « récupérer » (voir section 1).
- Toute erreur affichée dit ce qui s'est passé et quoi faire ensuite.
- Dire clairement ce qui n'a pas pu être testé.
