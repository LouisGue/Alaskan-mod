# Alaskan Launcher

Application de bureau autonome pour **Linux et Windows x86-64**. Elle n’utilise ni PrismLauncher ni une interface web. Le pack installe Minecraft Java 26.4.1, Fabric Loader 0.20.1, Java 25 et les **29 mods tiers de l’instance Alaskan** aux versions exactes, plus la dernière release stable du mod Alaskan sur GitHub.

## Préversion native

Téléchargements : [Linux](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v2.0.0-beta.2/alaskan-launcher-native-linux-x86_64.tar.gz) · [Windows](https://github.com/LouisGue/Alaskan-mod/releases/download/launcher-v2.0.0-beta.2/alaskan-launcher-native-windows-x86_64.zip).

1. Extrais l’archive. Lance `./alaskan-launcher` sous Linux ou `AlaskanLauncher.exe` sous Windows.
2. **Installer les mods** prépare le dossier Alaskan sans toucher à tes anciennes instances. Les fichiers tiers sont téléchargés depuis Modrinth et vérifiés avec les empreintes exactes du pack ; ils ne sont pas redistribués dans l’archive.
3. **Connecter Minecraft** nécessite un Client ID Microsoft propre à Alaskan, approuvé par Minecraft Services. Dès que Microsoft renvoie le code, la fenêtre l’affiche et ouvre la page officielle dans ton navigateur. Si la page ne s’ouvre pas, utilise le bouton pour la rouvrir ou ouvre le lien affiché.
4. **Mettre à jour et jouer** prépare Java, Minecraft et Fabric au premier démarrage, vérifie le mod sur GitHub, puis lance directement Minecraft.

Prévois environ 1 Gio pour l’installation initiale, hors mondes. Sous Linux, la fenêtre utilise les bibliothèques système EGL, Wayland et X11 ; les noms des paquets dépendent de la distribution.

**La connexion publique du launcher n’est pas encore validée.** Cette préversion ne contient aucun identifiant Microsoft approuvé. Si tu en disposes déjà, tu peux saisir cet identifiant public dans la fenêtre. Un mot de passe, un secret d’application et un jeton Microsoft ne doivent jamais être fournis au launcher. La session obtenue après connexion est gardée en mémoire et transmise au jeu sans apparaître dans ses arguments de processus.

Le dossier de jeu est `~/.local/share/AlaskanLauncher/game` sous Linux (ou `$XDG_DATA_HOME/AlaskanLauncher/game`) et `%LOCALAPPDATA%\AlaskanLauncher\game` sous Windows. Les anciens JAR Alaskan sont conservés dans le dossier `alaskan-mod-backups`. L’installation utilise un nouveau dossier et ne copie pas les mondes, comptes, options ou shaders de Prism.

## Mainteneurs

- Microsoft : enregistrer une application publique pour les comptes Microsoft personnels, activer les flux clients publics et soumettre son **Application (client) ID** au [formulaire officiel AppID Review de Minecraft](https://aka.ms/mce-reviewappid). Ne pas créer de secret d’application. Le flux de connexion est documenté par [Microsoft](https://learn.microsoft.com/entra/identity-platform/v2-oauth2-device-code).
- Publier les nouvelles versions du mod comme releases stables `vX.Y.Z` avec exactement un asset `alaskan-mod-<version>.jar`. Les releases du launcher restent séparées pour que `/releases/latest` désigne la dernière version du mod.
- `pack/mods.json` associe les fichiers exacts de l’instance à leur URL officielle et à leur empreinte SHA-512. Les mods tiers restent épinglés jusqu’à une nouvelle distribution du launcher.

## Compiler

Go 1.24 ou plus récent. La compilation Linux nécessite les bibliothèques de développement X11, Wayland, EGL, Vulkan et xkbcommon utilisées par [Gio](https://gioui.org/doc/install/linux). Le fichier Java compilé peut être régénéré avec un JDK installé via `go generate ./...`.

```bash
go test ./...
go vet ./...
go build -trimpath -o alaskan-launcher .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath \
  -ldflags '-H=windowsgui' -o AlaskanLauncher.exe .
```

Le Client ID autorisé peut être fourni au lancement avec `-client-id` ou intégré au build avec `-ldflags "-X main.msaClientID=ID_PUBLIC"`. `-data-dir` permet d’utiliser un dossier distinct et `-memory` règle la mémoire du jeu en Gio. Sous Linux, `-action pack` effectue uniquement l’installation des mods dans le terminal.
