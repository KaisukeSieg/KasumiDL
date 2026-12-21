<p align="center"><img src="docs/banniere.jpg" alt="KasumiDL et KasumiTunes" width="100%"></p>

<p align="center">
  <a href="../../releases"><img alt="Télécharger" src="https://img.shields.io/badge/T%C3%A9l%C3%A9charger-Releases-7B3FC4?style=for-the-badge"></a>
  <img alt="Windows" src="https://img.shields.io/badge/Windows-10%20%2F%2011-F07A1E?style=for-the-badge">
  <img alt="Android" src="https://img.shields.io/badge/Android-10%2B-7B3FC4?style=for-the-badge">
</p>

Deux applis maison, avec Kasumi et Béatrix comme compagnes :

- **KasumiDL** télécharge vidéos, GIF, images et musiques depuis X, Instagram, TikTok, Pixiv, YouTube, Reddit, Bluesky… en un geste. Il existe sur PC, sur Android et en extension Chrome/Edge.
- **KasumiTunes** est YouTube Music en appli PC, avec paroles, mini-lecteur, Discord et compagnons.

---

## Installer

Tout se trouve sur la page **[Releases](../../releases)** :

| Appli | Fichier | Version |
|---|---|---|
| KasumiDL pour Windows | `ClipDL-Setup.exe` | `windows-v…` |
| KasumiDL pour Android | `ClipDL-Android.apk` | `android-v…` |
| KasumiTunes pour Windows | `KasumiTunes-Setup.exe` | `tunes-v…` |

Les installateurs Windows s'installent pour ton compte, sans droits administrateur. Sur Android, autorise l'installation depuis cette source la première fois.

Ensuite, tout se met à jour tout seul : les applis vérifient cette page au lancement puis toutes les heures, et proposent « Mettre à jour ». L'extension du navigateur est fournie et mise à jour par KasumiDL.

---

## KasumiDL

**Télécharger**
- Copie un lien sur PC, ou utilise « Partager → KasumiDL » sur Android : le téléchargement démarre tout seul.
- Formats Auto, MP4, MKV, GIF et MP3. Les GIF de X et les ugoira de Pixiv deviennent de vrais `.gif`.
- Pour les posts à plusieurs images (Pixiv, X, Bluesky, Reddit, Tumblr), tu choisis : tout le post, juste une image, ou une sélection case par case.
- Connexion Pixiv, Instagram et X pour les contenus réservés aux comptes connectés.
- Moteur accéléré pour les gros fichiers : jusqu'à 32 connexions, et reprise après une coupure ou un plantage.
- Ajout en lot (`image[001-120].jpg`) et file de nuit, avec plage horaire et extinction du PC à la fin.

**Ranger**
- Rangement automatique par type ou par site, dans `Téléchargements/KasumiDL` ou dans les dossiers Images, Vidéos et Musique de Windows.
- Les images d'un même post vont dans leur propre dossier (« Auteur - Titre (id) »).
- « Ranger les anciennes séries » regroupe aussi les téléchargements passés, et peut être annulé.
- Modèles IA : les liens Hugging Face et Civitai vont directement dans ComfyUI (checkpoints, loras, vae…) ou LM Studio, avec vérification SHA-256.

**Retrouver**
- Galerie intégrée : regroupement par jour, albums, filtres, recherche, et visionneuse avec zoom.
- Interface façon Prism : liste ou vignettes, panneau de détails, statistiques et thèmes.

**Extension Chrome / Edge**
- Un bouton discret sur les médias, qui reste caché sur Netflix, Disney+, Crunchyroll et les vidéos protégées.
- Une popup qui affiche le téléchargement en cours, le choix des images d'un post et les réglages par site.

---

## KasumiTunes

- YouTube Music dans sa propre fenêtre, avec des thèmes Kasumi et Béatrix.
- Paroles synchronisées (LRCLIB), qui suivent le morceau.
- Volume égal entre les morceaux : les titres trop forts sont adoucis, les trop calmes remontés.
- Mini-lecteur près de l'horloge : progression fluide, lecture aléatoire, répétition et volume.
- Discord Rich Presence, touches média et overlay OBS pour les streams.
- Minuteur de sommeil, historique d'écoute, notifications et progression dans la barre des tâches.
- Envoi du morceau en cours à KasumiDL pour le télécharger.

## Les compagnes

Kasumi et Béatrix réagissent à ce qui se passe : téléchargement fini, série de téléchargements, mise à jour installée, morceau suivant, fin de la file, volume… Elles réagissent seules ou à deux, sous forme de bulle par-dessus les fenêtres. Tu peux les désactiver dans les réglages.

---

## Code

```
windows/            KasumiDL PC (Go, une seule .exe) + installateur
  window/           fenêtre native (Tauri)
  extension/        extension Chrome / Edge (intégrée à l'exe)
android/            KasumiDL Android (Kotlin, youtubedl-android)
tunes/              KasumiTunes (Rust, Tauri 2)
docs/               images de cette page
.github/workflows/  compilation et publication automatiques
```

GitHub Actions compile tout à chaque modification. Pour publier une version, il suffit d'augmenter son numéro :

| Appli | Où changer la version |
|---|---|
| KasumiDL Windows | `appVersion` dans `windows/main.go` et `windows/setup/main.go`, `version` dans `windows/window/tauri.conf.json` et `Cargo.toml` |
| KasumiDL Android | `versionName` dans `android/app/build.gradle.kts` |
| KasumiTunes | `version` dans `tunes/Cargo.toml` et `tunes/tauri.conf.json` |
| Extension | `version` dans `windows/extension/manifest.json` (publiée avec KasumiDL) |

## Remerciements

KasumiDL s'appuie sur [yt-dlp](https://github.com/yt-dlp/yt-dlp) et [ffmpeg](https://ffmpeg.org). Son moteur est inspiré de [Prism Download Manager](https://github.com/FortoGraphy/prism-download-manager) (MIT) et réécrit en Go. La version Android utilise [youtubedl-android](https://github.com/yausername/youtubedl-android). Les paroles viennent de [LRCLIB](https://lrclib.net).

Projet perso, fait avec amour par Kasumi & Béatrix 🦊
