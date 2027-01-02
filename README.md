# Alaskan Launcher

Application de bureau Alaskan pour **Linux et Windows x86-64**. Elle prépare uniquement l’instance Alaskan : Minecraft Java 26.4.1, Fabric Loader 0.20.1 et 30 mods. Prism Launcher portable gère le compte Microsoft, Java et le lancement du jeu.

## Installation

Téléchargements : [Linux](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v3.0.0-beta.4/alaskan-launcher-linux-x86_64.tar.gz) · [Windows](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v3.0.0-beta.4/alaskan-launcher-windows-x86_64.zip).

1. Extrais l’archive et lance `./alaskan-launcher` sous Linux ou `AlaskanLauncher.exe` sous Windows.
2. La première fois, clique sur **Gérer le compte Microsoft**. Alaskan télécharge et vérifie la version portable officielle de Prism. Termine son assistant de première ouverture si celui-ci s’affiche. Dans Prism, ouvre le menu **Comptes**, ajoute ton compte Microsoft et termine la connexion. Ferme ensuite Prism pour revenir à Alaskan.
3. Clique sur **Jouer**. Alaskan installe les mods du pack et vérifie la dernière release stable sur GitHub. Prism prépare Minecraft et Java au premier démarrage, puis lance l’instance Alaskan.

L’accès à Internet est nécessaire pour l’installation et la vérification des mises à jour. Sous Linux, la fenêtre Alaskan utilise les bibliothèques système EGL, Wayland et X11, et l’extraction de Prism requiert `tar`.

Sous Hyprland, après la préparation du pack, Alaskan ferme sa fenêtre avant de lancer Prism. La fenêtre revient quand Prism se ferme. Cela évite de laisser la fenêtre Alaskan active sur un bureau qui ne l’affiche plus.

Les données sont dans `~/.local/share/AlaskanLauncher` sous Linux (ou `$XDG_DATA_HOME/AlaskanLauncher`) et `%LOCALAPPDATA%\AlaskanLauncher` sous Windows. Le chemin de jeu relatif est `prism-12.0.0/UserData/instances/alaskan/minecraft`. Lors de la mise à jour depuis la bêta 1, le dossier `prism` d’Alaskan est déplacé vers `prism-12.0.0/UserData` pour conserver les mondes, comptes et réglages. Pour les anciennes bêtas natives, le dossier `game` est repris si le nouveau dossier de jeu n’existe pas. Ferme Prism portable et Minecraft avant la mise à jour. Une autre installation de Prism conserve ses propres instances et comptes.

Les anciens JAR Alaskan sont conservés dans `prism-12.0.0/UserData/instances/alaskan/alaskan-mod-backups`. Les 29 mods tiers sont téléchargés depuis Modrinth ou les releases officielles indiquées dans `pack/mods.json` et vérifiés par SHA-512.

Depuis la bêta 4, Refurbished Furniture et Framework remplacent DecoCraft et ses extensions. Lors de la première mise à jour, le launcher copie les mondes et archive les JAR DecoCraft dans `alaskan-decocraft-backup-*`, à côté du dossier `minecraft`. Les meubles déjà placés ne sont pas convertis. Pour rouvrir le monde d’origine avec ses meubles, utilise la copie de `saves` et les JAR archivés avec un pack qui charge encore DecoCraft.

## Maintenance

- Alaskan télécharge les binaires officiels [Prism Launcher 12.0.0](https://github.com/PrismLauncher/PrismLauncher/releases/tag/12.0.0) à la première utilisation. La taille et le SHA-256 sont épinglés dans `prism.go`. Prism détecte son dossier `UserData` en mode portable et reçoit le retour Microsoft localement. Alaskan utilise [`--launch alaskan`](https://prismlauncher.org/wiki/getting-started/command-line-interface/) pour démarrer le jeu.
- Publie chaque mise à jour du mod comme release stable `vX.Y.Z` avec exactement un asset `alaskan-mod-<version>.jar`. Les préversions du launcher sont séparées pour que `/releases/latest` désigne la dernière version stable du mod.
- `-data-dir` permet d’utiliser un dossier de données distinct. Sous Linux, `-action pack` prépare Prism portable et installe le pack sans ouvrir de fenêtre.

## Compiler

Go 1.24 ou plus récent. La compilation Linux nécessite les bibliothèques de développement X11, Wayland, EGL, Vulkan et xkbcommon utilisées par [Gio](https://gioui.org/doc/install/linux).

```bash
go test ./...
go vet ./...
go build -trimpath -o alaskan-launcher .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags '-H=windowsgui' -o AlaskanLauncher.exe .
```
