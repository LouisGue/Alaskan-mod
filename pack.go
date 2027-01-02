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

func packInstance(root string) instance {
	return instance{ID: "alaskan", Minecraft: minecraftVersion, Loader: fabricVersion, Game: filepath.Join(root, "game")}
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
			seen[name] || !strings.HasPrefix(file.URL, "https://cdn.modrinth.com/") || len(file.SHA512) != 128 {
			return nil, fmt.Errorf("Entrée de pack invalide : %s", file.Name)
		}
		seen[name] = true
	}
	return pack.Files, nil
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
	_, err = update(ctx, remote, game)
	return err
}
