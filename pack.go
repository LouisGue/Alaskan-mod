package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const minecraftVersion = "26.4.1"
const fabricVersion = "0.20.1"

//go:embed pack/mods.json
var packJSON []byte

type instance struct {
	ID        string
	Minecraft string
	Loader    string
	Game      string
}

type packMod struct {
	Name string `json:"name"`
	blob
}

func packMods() ([]packMod, error) {
	var pack struct {
		Minecraft string    `json:"minecraft"`
		Fabric    string    `json:"fabric"`
		Files     []packMod `json:"files"`
	}
	if json.Unmarshal(packJSON, &pack) != nil || pack.Minecraft != minecraftVersion || pack.Fabric != fabricVersion || len(pack.Files) == 0 {
		return nil, errors.New("Le manifeste du pack Alaskan est invalide")
	}
	seen := map[string]bool{}
	for _, file := range pack.Files {
		name := strings.ToLower(file.Name)
		if filepath.Base(file.Name) != file.Name || strings.ContainsAny(file.Name, `/\:`) || !strings.HasSuffix(name, ".jar") ||
			seen[name] || !packURL(file.URL) || len(file.SHA512) != 128 {
			return nil, fmt.Errorf("Entrée de pack invalide : %s", file.Name)
		}
		seen[name] = true
	}
	return pack.Files, nil
}

func packURL(address string) bool {
	return downloadURL(address) && (strings.HasPrefix(address, "https://cdn.modrinth.com/") ||
		strings.HasPrefix(address, "https://github.com/MrCrayfish/Framework/releases/download/") ||
		strings.HasPrefix(address, "https://github.com/MrCrayfish/MrCrayfishFurnitureMod-Refurbished/releases/download/"))
}

func setupPack(ctx context.Context, game instance, remote source, progress func(string)) error {
	if err := ensureGameClosed(game.Game); err != nil {
		return err
	}
	mods := filepath.Join(game.Game, "mods")
	if info, err := os.Lstat(mods); err == nil && !info.IsDir() {
		return errors.New("Le dossier mods n'est pas un dossier local normal")
	}
	files, err := packMods()
	if err != nil {
		return err
	}
	for i, file := range files {
		progress(fmt.Sprintf("Mods %d/%d : %s", i+1, len(files)+1, file.Name))
		target := filepath.Join(mods, file.Name)
		if err := fetchFile(ctx, target, file.blob); err != nil {
			return fmt.Errorf("%s : %w", file.Name, err)
		}
	}
	progress("Vérification de la dernière version d’Alaskan sur GitHub…")
	if _, err := update(ctx, remote, game); err != nil {
		return err
	}
	return retireDecocraft(game.Game, progress)
}

func retireDecocraft(game string, progress func(string)) error {
	mods := filepath.Join(game, "mods")
	entries, err := os.ReadDir(mods)
	if err != nil {
		return err
	}
	var retired []string
	for _, entry := range entries {
		name := strings.ToLower(entry.Name())
		jar := strings.TrimSuffix(strings.TrimSuffix(name, ".disabled"), ".jar")
		if (jar == "decocraft" || strings.HasPrefix(jar, "decocraft-") || strings.HasPrefix(jar, "decocraft_")) &&
			(strings.HasSuffix(name, ".jar") || strings.HasSuffix(name, ".jar.disabled")) {
			if !entry.Type().IsRegular() {
				return fmt.Errorf("Impossible d'archiver %s : ce n'est pas un fichier normal", entry.Name())
			}
			retired = append(retired, entry.Name())
		}
	}
	if len(retired) == 0 {
		return nil
	}
	if err := ensureGameClosed(game); err != nil {
		return err
	}
	progress("Sauvegarde des mondes avant le retrait de DecoCraft…")
	backup, err := os.MkdirTemp(filepath.Dir(game), "alaskan-decocraft-backup-")
	if err != nil {
		return fmt.Errorf("Création de la sauvegarde DecoCraft : %w", err)
	}
	saves := filepath.Join(game, "saves")
	if _, err := os.Stat(saves); err == nil {
		if err := os.CopyFS(filepath.Join(backup, "saves"), os.DirFS(saves)); err != nil {
			return fmt.Errorf("Copie des mondes dans %s : %w", backup, err)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := ensureGameClosed(game); err != nil {
		return err
	}
	archivedMods := filepath.Join(backup, "mods")
	if err := os.Mkdir(archivedMods, 0700); err != nil {
		return err
	}
	for _, name := range retired {
		if err := os.Rename(filepath.Join(mods, name), filepath.Join(archivedMods, name)); err != nil {
			return fmt.Errorf("Archivage de %s dans %s : %w", name, backup, err)
		}
	}
	progress("DecoCraft retiré. Sauvegarde : " + backup)
	return nil
}
