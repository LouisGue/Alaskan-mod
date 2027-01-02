# Alaskan Launcher

Application de bureau Alaskan pour **Linux et Windows x86-64**. Elle prépare uniquement l’instance Alaskan : Minecraft Java 26.4.1, Fabric Loader 0.20.1 et 30 mods. Prism Launcher portable gère le compte Microsoft, Java et le lancement du jeu.

## Installation

Téléchargements : [Linux](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v3.0.0-beta.1/alaskan-launcher-linux-x86_64.tar.gz) · [Windows](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v3.0.0-beta.1/alaskan-launcher-windows-x86_64.zip).

1. Extrais l’archive et lance `./alaskan-launcher` sous Linux ou `AlaskanLauncher.exe` sous Windows.
2. La première fois, clique sur **Gérer le compte Microsoft**. Alaskan télécharge et vérifie la version portable officielle de Prism. Termine son assistant de première ouverture si celui-ci s’affiche. Dans Prism, ouvre le menu **Comptes**, ajoute ton compte Microsoft et termine la connexion. Ferme ensuite Prism pour revenir à Alaskan.
3. Clique sur **Jouer**. Alaskan installe les mods du pack et vérifie la dernière release stable sur GitHub. Prism prépare Minecraft et Java au premier démarrage, puis lance l’instance Alaskan.

L’accès à Internet est nécessaire pour l’installation et la vérification des mises à jour. Sous Linux, la fenêtre Alaskan utilise les bibliothèques système EGL, Wayland et X11, et l’extraction de Prism requiert `tar`.

Les données sont dans `~/.local/share/AlaskanLauncher` sous Linux (ou `$XDG_DATA_HOME/AlaskanLauncher`) et `%LOCALAPPDATA%\AlaskanLauncher` sous Windows. Le chemin de jeu relatif est `prism/instances/alaskan/minecraft`. Si tu as utilisé l’ancienne bêta native, son dossier `game` est déplacé ici à la première préparation, si le nouveau dossier de jeu n’existe pas encore. Ferme Minecraft avant cette opération. Une autre installation de Prism conserve ses propres instances et comptes.

Les anciens JAR Alaskan sont conservés dans `prism/instances/alaskan/alaskan-mod-backups`. Les 29 mods tiers sont téléchargés depuis Modrinth aux versions inscrites dans `pack/mods.json` et vérifiés par SHA-512.

## Maintenance

- Alaskan télécharge les binaires officiels [Prism Launcher 12.0.0](https://github.com/PrismLauncher/PrismLauncher/releases/tag/12.0.0) à la première utilisation. La taille et le SHA-256 sont épinglés dans `prism.go`. La [CLI de Prism](https://prismlauncher.org/wiki/getting-started/command-line-interface/) isole les données avec `--dir` et lance l’instance `alaskan` avec `--launch`. Alaskan ne lit pas les comptes de Prism.
- Publie chaque mise à jour du mod comme release stable `vX.Y.Z` avec exactement un asset `alaskan-mod-<version>.jar`. Les préversions du launcher sont séparées pour que `/releases/latest` désigne la dernière version stable du mod.
- `-data-dir` permet d’utiliser un dossier de données distinct. Sous Linux, `-action pack` installe le pack sans ouvrir la fenêtre.

## Compiler

Go 1.24 ou plus récent. La compilation Linux nécessite les bibliothèques de développement X11, Wayland, EGL, Vulkan et xkbcommon utilisées par [Gio](https://gioui.org/doc/install/linux).

```bash
go test ./...
go vet ./...
go build -trimpath -o alaskan-launcher .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags '-H=windowsgui' -o AlaskanLauncher.exe .
```
