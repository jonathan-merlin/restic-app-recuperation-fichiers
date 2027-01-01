# Signaler une faille

N'ouvre pas de ticket public. Dans l'onglet **Security** du dépôt GitHub, clique sur **Report a vulnerability** : le message reste privé.

Indique la version, le système et les étapes pour reproduire le problème. N'envoie jamais de mot de passe ni de vraie sauvegarde : `testdata/creer-depot.sh` en fabrique une fausse.

## Ce que l'application protège

- Elle ne modifie jamais la sauvegarde et n'ouvre qu'un dossier, jamais une adresse distante.
- Elle n'affiche ni n'exécute le HTML, le SVG ou les scripts contenus dans une sauvegarde.
- Ses fichiers temporaires sont dans un dossier privé, effacé à la fermeture.

## Limites connues

- Le mot de passe est transmis à restic par une variable d'environnement : un programme lancé par le même compte, ou par un administrateur, peut la lire pendant que restic travaille.
- L'application n'a pas de signature payante : macOS et Windows ne peuvent pas garantir son origine.
- Les fichiers récupérés sont copiés tels quels. S'ils contenaient un virus, ils le contiennent toujours.
