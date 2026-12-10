<p align="center"><img src="docs/banner.png" alt="Ardent Opti" width="100%"></p>

<p align="center">
  <a href="https://github.com/insomniac31/ardent-opti/releases/latest"><img src="https://img.shields.io/github/v/release/insomniac31/ardent-opti?include_prereleases&label=version&color=white&labelColor=black" alt="Version"></a>
  <img src="https://img.shields.io/badge/Windows-10%20%7C%2011-white?labelColor=black" alt="Windows 10 | 11">
  <img src="https://img.shields.io/badge/prix-gratuit-white?labelColor=black" alt="Gratuit">
  <a href="LICENSE"><img src="https://img.shields.io/badge/licence-MIT-white?labelColor=black" alt="MIT"></a>
</p>

<p align="center"><b>L'optimiseur PC gratuit pour les joueurs : plus de FPS, moins de lag, un PC au frais.</b><br>
<a href="#english">English below</a></p>

<p align="center">
  <a href="https://github.com/insomniac31/ardent-opti/releases/latest/download/ArdentOpti-Setup.exe"><b>⬇ Télécharger Ardent Opti</b></a>
</p>

---

## Ce que fait Ardent Opti

| | |
|---|---|
| ⚡ **Optimisation en un clic** | Profils **Performance**, **Équilibré** et **Frais**, ou 18 réglages Windows un par un (plan d'alimentation, Mode Jeu, HAGS, timer 0,5 ms, Nagle, télémétrie…). |
| 🎮 **Mode Jeu automatique** | Détecte FiveM / GTA V, Fortnite, Valorant, CS2, Roblox et Minecraft : profil Performance, RAM libérée, priorité CPU, GPU dédié et overlay au lancement. Tout revient comme avant à la fermeture. |
| 💡 **Conseils selon ta config** | Écran réglé sous sa fréquence max, disque plein, surchauffe, double GPU, pilote trop ancien… avec un bouton pour corriger. |
| 📊 **Overlay en jeu** | FPS, 1% low, frametime, ping, CPU/GPU, VRAM, températures, par-dessus tes parties. |
| 🌐 **Réseau** | Test et choix du DNS le plus rapide, latence vers les régions de serveurs de jeu. |
| 🧪 **Benchmark** | Score CPU, mémoire et disque, comparaison avant/après optimisation. |
| 🕒 **Historique** | Chaque session de jeu : FPS moyen, 1% low, températures, rapport à coller sur Discord. |
| 🧹 **Nettoyage** | Fichiers temporaires, cache shaders, corbeille, caches des jeux, applis au démarrage. |
| 📦 **Applications** | Toutes les applis installées avec leur taille et un avis : **à supprimer**, **sans risque** ou **indispensable**. Choisis un disque (C:, D:…) pour ne voir et ne supprimer que ce qui est dessus. Coche, puis désinstalle tout d'un coup. Les applis indispensables à Windows ne peuvent pas être cochées. |
| 🔒 **100 % réversible** | Les réglages d'origine sont sauvegardés avant toute modification. « Tout restaurer » remet Windows comme avant. |

## Aperçu

<table>
<tr><td><img src="docs/screens/dash.png" alt="Tableau de bord"></td><td><img src="docs/screens/games.png" alt="Jeux"></td></tr>
<tr><td align="center">Tableau de bord</td><td align="center">Mode Jeu et profils par jeu</td></tr>
<tr><td><img src="docs/screens/opti.png" alt="Optimisations"></td><td><img src="docs/screens/recos.png" alt="Recommandations"></td></tr>
<tr><td align="center">Optimisations</td><td align="center">Recommandations</td></tr>
<tr><td><img src="docs/screens/bench.png" alt="Benchmark"></td><td><img src="docs/screens/history.png" alt="Historique"></td></tr>
<tr><td align="center">Benchmark avant / après</td><td align="center">Historique des sessions</td></tr>
<tr><td><img src="docs/screens/network.png" alt="Réseau"></td><td><img src="docs/screens/overlay.png" alt="Overlay"></td></tr>
<tr><td align="center">DNS et latence</td><td align="center">Overlay en jeu</td></tr>
<tr><td colspan="2"><img src="docs/screens/apps.png" alt="Applications"></td></tr>
<tr><td colspan="2" align="center">Gestionnaire d'applications, par disque</td></tr>
</table>

## Installation

1. Télécharge **[ArdentOpti-Setup.exe](https://github.com/insomniac31/ardent-opti/releases/latest/download/ArdentOpti-Setup.exe)**.
2. Lance-le. Si Windows SmartScreen s'affiche : **Informations complémentaires → Exécuter quand même** (l'exe n'est pas encore signé).
3. L'installation se fait pour ton compte, sans droits administrateur.
4. Au lancement d'Ardent Opti, Windows demande l'autorisation administrateur : elle sert à appliquer les optimisations et à mesurer les FPS.

Les mises à jour suivantes s'installent depuis l'appli (Paramètres → Mises à jour), avec vérification SHA-256.

**Température CPU :** lance [LibreHardwareMonitor](https://github.com/LibreHardwareMonitor/LibreHardwareMonitor) avec *Options → Remote Web Server* activé (port 8085).

## Bêta : ce qu'il faut savoir

- Version **0.7 bêta** : signale les bugs dans les [Issues](https://github.com/insomniac31/ardent-opti/issues).
- Le compteur FPS fonctionne avec les jeux **DirectX 9, 11 et 12** (pas Vulkan / OpenGL pour l'instant).
- L'overlay ne s'affiche pas en **plein écran exclusif** : utilise le mode « fenêtré sans bordure ».
- Les gains dépendent du PC : sur une machine déjà propre, attends surtout des FPS **plus stables** et moins de micro-saccades, pas des miracles.

## Compiler depuis les sources

Prérequis : Go 1.24+, Python 3 avec Pillow (pour l'icône et les infos de version).

```sh
./build.sh          # tests + dist/ArdentOpti.exe + dist/ArdentOpti-Setup.exe + .sha256
```

| Dossier | Contenu |
|---|---|
| `app/` | L'appli : optimisations, Mode Jeu, overlay, pages de l'interface |
| `ngui/` | Mini toolkit d'interface native (dessin GDI+, sans navigateur) |
| `setup/` | L'installateur personnalisé |
| `tools/` | Icône, ressources Windows, bannière, aperçus |

Publier une version : voir [RELEASE.md](RELEASE.md).

---

<a id="english"></a>
## English

**Ardent Opti** is a free Windows 10/11 optimizer for gamers: one-click profiles (Performance, Balanced, Cool), automatic Game Mode for FiveM/GTA V, Fortnite, Valorant, CS2, Roblox and Minecraft, hardware-aware recommendations, in-game overlay (FPS, 1% low, ping, temperatures), DNS and latency tests, a before/after benchmark, session history, cleanup tools and an installed-apps manager (size, verdict, per-drive filter, bulk uninstall). Every change is backed up and can be undone in one click. The interface is available in French and English (follows the Windows language).

**[Download ArdentOpti-Setup.exe](https://github.com/insomniac31/ardent-opti/releases/latest/download/ArdentOpti-Setup.exe)** · beta 0.7 · [report a bug](https://github.com/insomniac31/ardent-opti/issues)

## Licence

[MIT](LICENSE) © 2026 Ardent
