# Publier une version d'Ardent Opti

## 1. Préparer
1. Change la version dans `app/core.go` (`appVersion`) **et** `setup/main.go` (`appVersion`).
2. Vérifie le dépôt GitHub dans `app/update.go` (`updateRepo = "pseudo/depot"`).
3. Lance `./build.sh` (Linux/macOS avec Go et Python + Pillow).

`dist/` contient alors :
- `ArdentOpti-Setup.exe` : l'installateur à distribuer
- `ArdentOpti-Setup.exe.sha256` : sa somme de contrôle (obligatoire pour les mises à jour auto)

## 2. Publier sur GitHub
1. Sur le dépôt : **Releases → Draft a new release**.
2. Tag : `v0.7.0` (même numéro que `appVersion`, précédé de `v`).
3. Ajoute **les deux fichiers** de `dist/` en pièces jointes, avec exactement ces noms.
4. Écris le changelog dans la description (il s'affiche dans l'appli).
5. **Publish release** (pas « pre-release » ni brouillon : l'appli lit `releases/latest`).

Les applis installées vérifient au démarrage puis toutes les 6 h. Sans le fichier `.sha256`,
ou si la somme ne correspond pas, la mise à jour est refusée.

## 3. Réduire les alertes antivirus / SmartScreen
- Les exe contiennent déjà nom, éditeur et version (Propriétés → Détails).
- **Signature de code** : le seul vrai remède à « Windows a protégé votre ordinateur ».
  - Certificat OV (~70 à 250 €/an chez Certum, Sectigo…) ou EV (plus cher, réputation immédiate).
  - Certum propose un certificat « Open Source » moins cher si le code est public.
  - Signe les deux exe avec `signtool sign /fd SHA256 /tr http://timestamp.digicert.com /td SHA256 /a ArdentOpti-Setup.exe`
    (signe `dist/ArdentOpti.exe` **avant** de construire le setup, puis le setup).
- **Faux positif Windows Defender** : soumets l'exe sur
  https://www.microsoft.com/wdsi/filesubmission (catégorie « Software developer »).
- Publie toujours depuis le même dépôt et avec le même nom de fichier : la réputation SmartScreen se construit avec le nombre de téléchargements.
