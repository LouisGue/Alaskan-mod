package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const prismVersion = "12.0.0"
const prismRelease = "https://github.com/PrismLauncher/PrismLauncher/releases/download/" + prismVersion + "/"
const prismInstanceID = "alaskan"

func prismBinaryDir(root string) string {
	return filepath.Join(root, "prism-"+prismVersion)
}

func prismDataDir(root string) string {
	return filepath.Join(prismBinaryDir(root), "UserData")
}

var prismArchives = map[string]blob{
	"linux": {
		URL:    prismRelease + "PrismLauncher-Linux-Qt6-Portable-" + prismVersion + ".tar.gz",
		SHA256: "2a3e849fa41c1b19721c13d8b9a4058eb883ba75bcd8986982811fbb5b4390bb", Size: 54091075,
	},
	"windows": {
		URL:    prismRelease + "PrismLauncher-Windows-MinGW-w64-Portable-" + prismVersion + ".zip",
		SHA256: "5bbcca31731ec5e267e8492899f51f983b4ee2ba79e220d1ba467c651073e593", Size: 24776780,
	},
}

func installPrism(ctx context.Context, root string, progress func(string)) (string, error) {
	file, supported := prismArchives[runtime.GOOS]
	if !supported || runtime.GOARCH != "amd64" {
		return "", errors.New("Prism portable nécessite Linux ou Windows x86-64")
	}
	dir := prismBinaryDir(root)
	entry := "PrismLauncher"
	if runtime.GOOS == "windows" {
		entry = "prismlauncher.exe"
	}
	binary := filepath.Join(dir, entry)
	if info, err := os.Lstat(binary); err == nil && info.Mode().IsRegular() {
		return binary, nil
	}
	progress("Téléchargement de Prism portable depuis sa release officielle…")
	archive := filepath.Join(root, filepath.Base(file.URL))
	if err := fetchFile(ctx, archive, file); err != nil {
		return "", fmt.Errorf("Téléchargement de Prism : %w", err)
	}
	temp, err := os.MkdirTemp(root, ".prism-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	progress("Installation de Prism portable…")
	if runtime.GOOS == "linux" {
		// The pinned official tar contains symlinks and hardlinks needed at runtime.
		cmd := exec.CommandContext(ctx, "tar", "-xzf", archive, "-C", temp, "--no-same-owner")
		if output, err := cmd.CombinedOutput(); err != nil {
			return "", fmt.Errorf("Extraction de Prism : %w : %s", err, strings.TrimSpace(string(output)))
		}
	} else if err := extractPrismZIP(ctx, archive, temp); err != nil {
		return "", fmt.Errorf("Extraction de Prism : %w", err)
	}
	if info, err := os.Lstat(filepath.Join(temp, entry)); err != nil || !info.Mode().IsRegular() {
		return "", errors.New("L’archive officielle ne contient pas l’exécutable Prism attendu")
	}
	if err := os.Rename(temp, dir); err != nil {
		return "", err
	}
	_ = os.Remove(archive)
	return binary, nil
}

func extractPrismZIP(ctx context.Context, archive, root string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	for _, file := range z.File {
		if err := ctx.Err(); err != nil {
			return err
		}
		if file.FileInfo().IsDir() {
			continue
		}
		path, err := joined(root, file.Name)
		if err != nil || !file.Mode().IsRegular() {
			return fmt.Errorf("Entrée Prism invalide : %s", file.Name)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		in, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			_ = in.Close()
			return err
		}
		_, err = io.Copy(out, in)
		if err := errors.Join(err, in.Close(), out.Close()); err != nil {
			return err
		}
	}
	return nil
}

// Let Prism discover UserData itself: --dir and PRISMLAUNCHER_DATA_DIR both
// bypass portable detection and select the system-wide OAuth URL scheme.
// https://github.com/PrismLauncher/PrismLauncher/blob/12.0.0/launcher/Application.cpp
func prismCommand(root, executable string, play bool) *exec.Cmd {
	var args []string
	if play {
		args = []string{"--launch", prismInstanceID}
	}
	cmd := exec.Command(executable, args...)
	cmd.Dir = prismDataDir(root)
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if !strings.EqualFold(name, "PRISMLAUNCHER_DATA_DIR") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	return cmd
}

func prismBinaryDirForState(state string) string {
	if filepath.Base(state) == "UserData" {
		return filepath.Dir(state)
	}
	return prismBinaryDir(filepath.Dir(state))
}

func prismStateForGame(game string) string {
	instanceDir := filepath.Dir(game)
	instancesDir := filepath.Dir(instanceDir)
	if filepath.Base(game) == "minecraft" && filepath.Base(instanceDir) == prismInstanceID && filepath.Base(instancesDir) == "instances" {
		return filepath.Dir(instancesDir)
	}
	return ""
}

func preparePrismInstance(root string) (instance, error) {
	state := prismDataDir(root)
	dir := filepath.Join(state, "instances", prismInstanceID)
	game := instance{ID: prismInstanceID, Minecraft: minecraftVersion, Loader: fabricVersion, Game: filepath.Join(dir, "minecraft")}
	previous := filepath.Join(root, "prism")
	if _, err := os.Lstat(state); errors.Is(err, os.ErrNotExist) {
		if info, err := os.Lstat(previous); err == nil && info.IsDir() {
			if err := ensureGameClosed(filepath.Join(previous, "instances", prismInstanceID, "minecraft")); err != nil {
				return game, err
			}
			if err := os.MkdirAll(filepath.Dir(state), 0700); err != nil {
				return game, err
			}
			if err := os.Rename(previous, state); err != nil {
				return game, fmt.Errorf("Déplacement des données de Prism portable : %w", err)
			}
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return game, err
	}
	// Reuse worlds, mods and settings from the previous native beta on the same volume.
	legacy := filepath.Join(root, "game")
	if _, err := os.Lstat(game.Game); errors.Is(err, os.ErrNotExist) {
		if info, err := os.Lstat(legacy); err == nil && info.IsDir() {
			if err := ensureGameClosed(legacy); err != nil {
				return game, err
			}
			if err := os.Rename(legacy, game.Game); err != nil {
				return game, fmt.Errorf("Déplacement des données de l’ancienne bêta : %w", err)
			}
		}
	}
	if err := os.MkdirAll(game.Game, 0700); err != nil {
		return game, err
	}
	settings := "Language=fr\nApplicationTheme=system\nIconTheme=flat_white\nAutomaticJavaSwitch=true\nAutomaticJavaDownload=true\nCloseAfterLaunch=false\nQuitAfterGameStop=true\n"
	if err := writePrismDefault(filepath.Join(state, "prismlauncher.cfg"), settings); err != nil {
		return game, err
	}
	config := "InstanceType=OneSix\nname=Alaskan\niconKey=default\nOverrideMemory=true\nMinMemAlloc=1024\nMaxMemAlloc=5120\n"
	if err := writePrismDefault(filepath.Join(dir, "instance.cfg"), config); err != nil {
		return game, err
	}
	profile := fmt.Sprintf(`{"formatVersion":1,"components":[
  {"uid":"org.lwjgl3","version":"3.4.3-mojang"},
  {"uid":"net.minecraft","version":%q,"important":true},
  {"uid":"net.fabricmc.intermediary","version":%q},
  {"uid":"net.fabricmc.fabric-loader","version":%q}
]}`+"\n", minecraftVersion, minecraftVersion, fabricVersion)
	if err := writePrismDefault(filepath.Join(dir, "mmc-pack.json"), profile); err != nil {
		return game, err
	}
	content, err := os.ReadFile(filepath.Join(dir, "mmc-pack.json"))
	if err != nil {
		return game, err
	}
	var pack struct {
		Components []struct{ UID, Version string }
	}
	if err := json.Unmarshal(content, &pack); err != nil {
		return game, err
	}
	versions := make(map[string]string)
	for _, component := range pack.Components {
		versions[component.UID] = component.Version
	}
	if versions["net.minecraft"] != minecraftVersion || versions["net.fabricmc.fabric-loader"] != fabricVersion {
		return game, fmt.Errorf("L’instance Alaskan doit utiliser Minecraft %s et Fabric %s", minecraftVersion, fabricVersion)
	}
	return game, nil
}

func writePrismDefault(path, data string) error {
	if _, err := os.Lstat(path); err == nil {
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(path), ".alaskan-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, writeErr := temp.WriteString(data)
	if err := errors.Join(writeErr, temp.Close()); err != nil {
		return err
	}
	return replaceFile(temp.Name(), path)
}
