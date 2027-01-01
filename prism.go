package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

type instance struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Minecraft string `json:"minecraft"`
	Loader    string `json:"-"`
	Game      string `json:"-"`
}

func prismRoot() string {
	var roots []string
	if runtime.GOOS == "windows" {
		roots = append(roots, filepath.Join(os.Getenv("APPDATA"), "PrismLauncher"))
	} else {
		home, _ := os.UserHomeDir()
		data := os.Getenv("XDG_DATA_HOME")
		if data == "" {
			data = filepath.Join(home, ".local", "share")
		}
		roots = append(roots, filepath.Join(data, "PrismLauncher"),
			filepath.Join(home, ".var", "app", "org.prismlauncher.PrismLauncher", "data", "PrismLauncher"))
	}
	if executable, err := os.Executable(); err == nil {
		roots = append(roots, filepath.Dir(executable))
	}
	for _, root := range roots {
		if info, err := os.Stat(filepath.Join(root, "instances")); err == nil && info.IsDir() {
			return root
		}
	}
	return roots[0]
}

func instances(root string) ([]instance, error) {
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, errors.New("Dossier PrismLauncher introuvable. Indique son emplacement avec -prism-dir")
	}
	parent := filepath.Join(root, "instances")
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, errors.New("Aucun dossier instances dans ce profil PrismLauncher")
	}
	out := make([]instance, 0)
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(parent, entry.Name())
		cfg, err := os.ReadFile(filepath.Join(dir, "instance.cfg"))
		if err != nil {
			continue
		}
		pack, err := os.ReadFile(filepath.Join(dir, "mmc-pack.json"))
		if err != nil {
			continue
		}
		var manifest struct {
			Components []struct{ UID, Version string }
		}
		if json.Unmarshal(pack, &manifest) != nil {
			continue
		}
		game := instance{ID: entry.Name(), Name: entry.Name()}
		for _, line := range strings.Split(string(cfg), "\n") {
			if title, ok := strings.CutPrefix(line, "name="); ok && strings.TrimSpace(title) != "" {
				game.Name = strings.TrimSpace(title)
				break
			}
		}
		for _, component := range manifest.Components {
			switch component.UID {
			case "net.minecraft":
				game.Minecraft = component.Version
			case "net.fabricmc.fabric-loader":
				game.Loader = component.Version
			}
		}
		if game.Loader == "" || game.Minecraft == "" {
			continue
		}
		for _, sub := range []string{"minecraft", ".minecraft"} {
			child := filepath.Join(dir, sub)
			if info, err := os.Lstat(child); err == nil && info.IsDir() {
				game.Game = child
				break
			}
		}
		if game.Game != "" {
			out = append(out, game)
		}
	}
	return out, nil
}

func findInstance(all []instance, id string) (instance, error) {
	if id == "" {
		for _, game := range all {
			if strings.Contains(strings.ToLower(game.ID), "alaskan") {
				return game, nil
			}
		}
		if len(all) == 1 {
			return all[0], nil
		}
	}
	for _, game := range all {
		if game.ID == id {
			return game, nil
		}
	}
	return instance{}, errors.New("Choisis une instance Fabric existante dans PrismLauncher")
}

func launchPrism(root, binary string, game instance) error {
	var cmd *exec.Cmd
	args := []string{"--dir", root, "--launch", game.ID}
	if binary != "" {
		cmd = exec.Command(binary, args...)
	} else if path, err := exec.LookPath("prismlauncher"); err == nil {
		cmd = exec.Command(path, args...)
	} else if runtime.GOOS == "windows" {
		locations := []string{root, filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "PrismLauncher"),
			filepath.Join(os.Getenv("ProgramFiles"), "PrismLauncher")}
		for _, dir := range locations {
			path := filepath.Join(dir, "prismlauncher.exe")
			if info, err := os.Stat(path); err == nil && !info.IsDir() {
				cmd = exec.Command(path, args...)
				break
			}
		}
	} else if strings.Contains(root, "/.var/app/org.prismlauncher.PrismLauncher/") {
		cmd = exec.Command("flatpak", slices.Concat([]string{"run", "org.prismlauncher.PrismLauncher"}, args)...)
	}
	if cmd == nil {
		return errors.New("PrismLauncher est introuvable. Indique son exécutable avec -prism")
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("impossible de lancer PrismLauncher : %w", err)
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
