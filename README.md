# Alaskan Launcher

Launcher pour **Linux et Windows 64 bits**. Il vérifie et installe la dernière version publique du mod Alaskan depuis GitHub, puis lance l’instance choisie dans PrismLauncher. Aucun compte GitHub ni jeton n’est nécessaire pour jouer.

## Utilisation

1. Installe [PrismLauncher](https://prismlauncher.org/download/) et connecte ton compte Minecraft. Crée ou importe une instance Fabric avec Minecraft 26.4.1, Fabric Loader 0.20.1 ou ultérieur, Java 25 et Fabric API.
2. Prends le launcher dans la [release GitHub](https://github.com/LouisGue/Alaskan-mod/releases/tag/v0.49.5) et extrais l’archive. Sous Linux, lance `./alaskan-launcher` ; sous Windows, ouvre `AlaskanLauncher.exe`.
3. Sélectionne ton instance, puis clique sur **Mettre à jour et jouer**. La fenêtre du launcher s’ouvre dans le navigateur sur la machine locale.

**Jouer avec la version installée** ignore la recherche GitHub. PrismLauncher continuera d’utiliser son propre compte et son mode de connexion habituel.

Le launcher ne met à jour que le JAR Alaskan. Il vérifie sa taille, son empreinte SHA-256, le manifeste Fabric et la version de Minecraft. En cas de remplacement, l’ancien JAR est conservé dans `alaskan-mod-backups`, à côté du dossier Minecraft de l’instance. Le fichier actif garde son nom pour permettre le remplacement atomique ; la version affichée vient du manifeste interne. Les mondes, les réglages et les autres mods ne sont pas modifiés.

Pour une installation de PrismLauncher dans un dossier personnalisé :

```text
alaskan-launcher -prism-dir "<dossier contenant instances>" -prism "<chemin de PrismLauncher>"
```

Le programme accepte aussi `-instance "alaskan(1)" -action check`, ainsi que les actions `update`, `play` et `offline`. `-no-browser` affiche seulement l’adresse locale.

## Publier une mise à jour du mod

Publie une GitHub Release stable et marque-la comme dernière version. Le tag doit correspondre aux trois nombres de version du JAR ; la release doit contenir exactement un fichier `alaskan-mod-<version>.jar`. GitHub fournit son empreinte SHA-256.

```bash
gh release create v0.49.6 livraisons/alaskan-mod-0.49.6-gpt_6.2-Sol.jar \
  --repo LouisGue/Alaskan-mod --title "Alaskan 0.49.6" --latest --notes "Notes de version"
```

Les joueurs récupèrent cette mise à jour avec le launcher existant. Les binaires du launcher n’ont pas à être republiés avec chaque version du mod.

## Compiler

Avec Go 1.24 ou plus récent :

```bash
go test ./...
go vet ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -buildvcs=false -trimpath -o alaskan-launcher .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -buildvcs=false -trimpath -o AlaskanLauncher.exe .
```
