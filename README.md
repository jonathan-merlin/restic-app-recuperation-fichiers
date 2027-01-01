# Récupérer mes fichiers

**Déchiffre tes sauvegardes [restic](https://restic.net) et récupère tes fichiers en quelques clics, sans taper une seule commande.**

<p align="center">
  <a href="https://github.com/jonathan-merlin/restic-app-recuperation-fichiers/releases/latest/download/Recuperer-mes-fichiers-mac.zip"><img src="docs/boutons/mac.svg" alt="Obtenir pour Mac" width="290"></a>
  &nbsp;&nbsp;
  <a href="https://github.com/jonathan-merlin/restic-app-recuperation-fichiers/releases/latest/download/Recuperer-mes-fichiers-windows.zip"><img src="docs/boutons/windows.svg" alt="Obtenir pour Windows" width="290"></a>
</p>

<p align="center">Gratuit, sans installation : ouvre le zip et lance l'application. Un avertissement s'affiche <a href="#premier-lancement">au premier lancement</a>.</p>

restic protège très bien les sauvegardes, mais les relire demande un terminal et de bonnes commandes. Le jour d'une panne, c'est le pire moment pour les apprendre. Cette application pour macOS et Windows s'en charge : choisis le dossier chiffré, saisis ton mot de passe, et tes fichiers apparaissent en clair, comme dans le Finder ou l'Explorateur.

![Les fichiers déchiffrés, affichés comme dans un explorateur](docs/captures/explorateur.png)

## Ce qu'elle fait

- 🔓 **Déchiffre et affiche** le contenu d'une sauvegarde restic, avec ton mot de passe.
- 🗂️ **Parcourt** dossiers et fichiers, avec recherche et aperçu des images, des PDF et des textes.
- 🕐 **Remonte le temps** : chaque dossier garde ses anciennes versions.
- 📥 **Récupère** un fichier, un dossier ou toute la sauvegarde, puis vérifie la copie.
- 🔒 **Ne modifie jamais** la sauvegarde et ne remplace aucun fichier existant.
- 💾 **Fonctionne seule** : restic est inclus. Ni installation, ni Internet, ni droits administrateur.

| Ouvrir la sauvegarde | Choisir où récupérer |
|---|---|
| ![Écran d'ouverture : dossier chiffré et mot de passe](docs/captures/ouverture.png) | ![Fenêtre de destination](docs/captures/destination.png) |
| **Voir un fichier sans le copier** | **Copie terminée et vérifiée** |
| ![Aperçu d'une image](docs/captures/apercu.png) | ![Récupération terminée](docs/captures/fin.png) |

> Le mot de passe est indispensable. L'application ne contourne pas le chiffrement : sans lui, personne ne peut lire une sauvegarde restic.

Projet indépendant, sans lien avec l'équipe de [restic](https://restic.net).

## Systèmes

| Système | État |
|---|---|
| macOS 13 ou plus récent, Apple Silicon | Testé |
| macOS 13 ou plus récent, Intel | Inclus dans la même application, pas encore testé |
| Windows 10 ou 11, 64 bits | Fonctionne ; WebView2 est nécessaire |
| Linux | Pas prévu |

L'interface est en français. L'application ne crée pas de sauvegarde : elle ouvre celles faites avec restic ou un outil qui l'utilise, comme Backrest.

## Utiliser

1. Choisis le dossier chiffré et saisis le mot de passe.
2. Parcours les fichiers. Un double-clic ouvre un dossier ou affiche une image, un PDF ou un texte. Pour les autres fichiers, il propose de les récupérer.
3. Sélectionne ce que tu veux, clique sur **Récupérer…** et choisis l'emplacement.

Pour essayer sans sauvegarde, clique sur **Démo**, en bas à droite de l'écran d'ouverture : ses fichiers sont fictifs.

Chaque récupération crée un nouveau dossier, par exemple « Fichiers récupérés 2026-12-31 16h04 ». Pour ouvrir une autre sauvegarde, clique sur **Fermer la sauvegarde**, en haut à droite, ou utilise Cmd + O (Mac) ou Ctrl + O (Windows).

## Premier lancement

L'application n'a pas de signature payante : le système affiche un avertissement la première fois.

- **macOS 13 ou plus récent :** ouvre l'application, ferme l'avertissement, puis va dans Réglages Système › Confidentialité et sécurité et clique sur **Ouvrir quand même**. macOS peut ensuite demander l'accès au Bureau, aux disques externes ou au réseau : accepte pour les emplacements que tu utilises.
- **Windows 10 ou 11 (64 bits) :** dans la fenêtre bleue, clique sur **Informations complémentaires**, puis sur **Exécuter quand même**. Si un message signale l'absence de WebView2, installe « Microsoft Edge WebView2 Runtime » depuis le site de Microsoft.

## Sécurité

- Le mot de passe n'est ni gardé après la fermeture, ni écrit dans un journal, ni passé en argument de commande.
- L'application n'utilise que quatre commandes de restic, toutes en lecture : `snapshots`, `ls`, `dump` et `restore`.
- Aucun appel à Internet, aucune statistique.
- Les 5 derniers dossiers chiffrés ouverts et les 20 derniers emplacements de récupération sont mémorisés, sans mot de passe.

Pour signaler une faille : voir [SECURITY.md](SECURITY.md).

## Construire

Il faut Go 1.27 et, pour la version Mac, un Mac avec les outils Xcode.

```
scripts/construire-mac.sh        # build/Récupérer mes fichiers.app
scripts/construire-windows.sh    # build/Récupérer mes fichiers.exe
```

Les empreintes SHA-256 des binaires restic sont vérifiées à chaque construction.

## Tester

```
scripts/preparer-restic.sh
go test ./internal/...
```

Les tests fabriquent leur propre sauvegarde dans un dossier temporaire. Pour en créer une à essayer à la main (mot de passe : `test`) :

```
testdata/creer-depot.sh build/restic/restic /chemin/vers/un/dossier/neuf
```

La démo livrée avec l'application se refabrique avec `scripts/creer-demo.sh`, sur un Mac.

## Organisation

| Dossier | Contenu |
|---|---|
| `internal/restic` | Seul code qui lance restic |
| `internal/app` | Ce que l'interface peut demander |
| `internal/system` | Ce qui change entre macOS et Windows |
| `frontend` | Interface en HTML, CSS et JavaScript, sans framework |
| `scripts` | Construction et contrôles |
| `third_party` | Binaires officiels de restic et licences |

Les règles détaillées du projet sont dans [CLAUDE.md](CLAUDE.md).

## Licence

Licence [MIT](LICENSE) : tu peux utiliser, modifier et redistribuer ce code, même dans un produit payant, en gardant le texte de la licence. L'application est fournie telle quelle, sans garantie : son auteur n'est pas responsable des problèmes liés à son utilisation.

### Composants tiers

L'application contient restic (BSD 2 clauses), Wails (MIT) et quelques composants Go. Leurs licences sont réunies dans [third_party/LICENCES.txt](third_party/LICENCES.txt).
