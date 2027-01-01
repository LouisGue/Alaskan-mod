package main

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

var versionPattern = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)(?:[-+][.A-Za-z0-9_+-]+)?$`)

func parseVersion(s string) ([3]int, bool) {
	var version [3]int
	match := versionPattern.FindStringSubmatch(s)
	if match == nil {
		return version, false
	}
	for i := range version {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return version, false
		}
		version[i] = n
	}
	return version, true
}

type modManifest struct {
	ID      string
	Version string
	Depends map[string]string
}

type installedMod struct {
	Path string
	modManifest
}

func jarManifest(path string) (modManifest, error) {
	var manifest modManifest
	info, err := os.Lstat(path)
	if err != nil {
		return manifest, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxJar {
		return manifest, errors.New("le JAR doit être un fichier normal")
	}
	z, err := zip.OpenReader(path)
	if err != nil {
		return manifest, err
	}
	defer z.Close()
	file, err := z.Open("fabric.mod.json")
	if err != nil {
		return manifest, err
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, 64<<10))
	if err != nil || json.Unmarshal(raw, &manifest) != nil || manifest.ID != "alaskan" {
		return manifest, errors.New("le manifeste Fabric n'identifie pas le mod Alaskan")
	}
	if _, ok := parseVersion(manifest.Version); !ok {
		return manifest, errors.New("la version indiquée dans le JAR est invalide")
	}
	return manifest, nil
}

func getInstalled(game instance) (installedMod, error) {
	mods := filepath.Join(game.Game, "mods")
	if info, err := os.Lstat(mods); err == nil && !info.IsDir() {
		return installedMod{}, errors.New("Le dossier mods n'est pas un dossier local normal")
	}
	files, err := os.ReadDir(mods)
	if errors.Is(err, os.ErrNotExist) {
		return installedMod{}, nil
	}
	if err != nil {
		return installedMod{}, err
	}
	var result installedMod
	for _, file := range files {
		if !jarName.MatchString(file.Name()) {
			continue
		}
		if result.Path != "" {
			return installedMod{}, errors.New("Plusieurs JAR Alaskan actifs : garde une seule version dans mods avant de continuer")
		}
		path := filepath.Join(mods, file.Name())
		manifest, err := jarManifest(path)
		if err != nil {
			return installedMod{}, fmt.Errorf("JAR local %s illisible : %w", file.Name(), err)
		}
		result = installedMod{path, manifest}
	}
	return result, nil
}

func manifestCompatible(manifest modManifest, game instance) error {
	requirement := manifest.Depends["minecraft"]
	minecraft := strings.TrimPrefix(requirement, "~")
	if game.Minecraft != minecraft && !(strings.HasPrefix(requirement, "~") && strings.Count(minecraft, ".") == 1 &&
		strings.HasPrefix(game.Minecraft, minecraft+".")) {
		return fmt.Errorf("Alaskan %s attend Minecraft %s ; l'instance utilise %s", manifest.Version, requirement, game.Minecraft)
	}
	if required := manifest.Depends["fabricloader"]; strings.HasPrefix(required, ">=") {
		minimum, validMin := parseVersion(strings.TrimPrefix(required, ">="))
		found, valid := parseVersion(game.Loader)
		if !validMin || !valid || slices.Compare(found[:], minimum[:]) < 0 {
			return fmt.Errorf("Alaskan %s attend Fabric Loader %s ; l'instance utilise %s", manifest.Version, required, game.Loader)
		}
	} else if required != "" && game.Loader != required {
		return fmt.Errorf("Fabric Loader %s est requis", required)
	}
	return nil
}

func fileHash(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

func update(ctx context.Context, remote source, game instance) (string, error) {
	file, err := remote.latest(ctx)
	if err != nil {
		return "", err
	}
	unlock, err := acquireLock(filepath.Join(filepath.Dir(game.Game), ".alaskan-launcher.lock"))
	if err != nil {
		return "", err
	}
	defer unlock()
	current, err := getInstalled(game)
	if err != nil {
		return "", err
	}
	targetVersion := strings.TrimSuffix(strings.TrimPrefix(file.Name, "alaskan-mod-"), ".jar")
	newVersion, ok := parseVersion(targetVersion)
	tagVersion, tagOK := parseVersion(strings.TrimPrefix(file.tag, "v"))
	if !ok || !tagOK || newVersion != tagVersion {
		return "", errors.New("La version du fichier GitHub ne correspond pas au tag de la release")
	}
	var currentHash string
	if current.Path != "" {
		oldVersion, _ := parseVersion(current.Version)
		if slices.Compare(oldVersion[:], newVersion[:]) > 0 {
			return "", fmt.Errorf("Alaskan %s est plus récent que la release publique ; aucun retour en arrière", current.Version)
		}
		currentHash, err = fileHash(current.Path)
		if err != nil {
			return "", err
		}
		if currentHash == file.Digest {
			return "Alaskan " + current.Version + " est à jour", manifestCompatible(current.modManifest, game)
		}
	}
	if err := ensureGameClosed(game.Game); err != nil {
		return "", err
	}
	mods := filepath.Join(game.Game, "mods")
	if err := os.MkdirAll(mods, 0755); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(mods, ".alaskan-download-*.tmp")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	digest := sha256.New()
	transferErr := remote.download(ctx, file, io.MultiWriter(tmp, digest))
	syncErr := tmp.Sync()
	closeErr := tmp.Close()
	if err := errors.Join(transferErr, syncErr, closeErr); err != nil {
		return "", err
	}
	if hex.EncodeToString(digest.Sum(nil)) != file.Digest {
		return "", errors.New("L'empreinte SHA-256 du JAR ne correspond pas à GitHub")
	}
	manifest, err := jarManifest(tmp.Name())
	if err != nil {
		return "", fmt.Errorf("JAR téléchargé invalide : %w", err)
	}
	if manifest.Version != targetVersion {
		return "", errors.New("La version du JAR téléchargé ne correspond pas à son nom")
	}
	if err := manifestCompatible(manifest, game); err != nil {
		return "", err
	}
	target := current.Path
	if target == "" {
		target = filepath.Join(mods, "alaskan-mod-managed.jar")
	} else if err := backupMod(current, currentHash, filepath.Dir(game.Game)); err != nil {
		return "", err
	}
	if err := ensureGameClosed(game.Game); err != nil {
		return "", err
	}
	if err := replaceFile(tmp.Name(), target); err != nil {
		return "", fmt.Errorf("le JAR n'a pas pu être remplacé : %w", err)
	}
	return "Alaskan " + manifest.Version + " a été installé", nil
}

func backupMod(current installedMod, digest, instanceDir string) error {
	dir := filepath.Join(instanceDir, "alaskan-mod-backups")
	if err := os.MkdirAll(dir, 0755); err != nil {
		return err
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("Le dossier de sauvegarde Alaskan est invalide")
	}
	to := filepath.Join(dir, "alaskan-"+current.Version+"-"+digest+".jar")
	if info, err := os.Lstat(to); err == nil {
		if info.Mode().IsRegular() {
			if hash, err := fileHash(to); err == nil && hash == digest {
				return nil
			}
		}
		return errors.New("Une sauvegarde Alaskan existante est invalide")
	}
	temp, err := os.CreateTemp(dir, ".alaskan-backup-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	input, err := os.Open(current.Path)
	if err != nil {
		_ = temp.Close()
		return err
	}
	defer input.Close()
	hash := sha256.New()
	_, copyErr := io.Copy(io.MultiWriter(temp, hash), input)
	syncErr := temp.Sync()
	closeErr := temp.Close()
	if err := errors.Join(copyErr, syncErr, closeErr); err != nil {
		return err
	}
	if hex.EncodeToString(hash.Sum(nil)) != digest {
		return errors.New("Le JAR local a changé pendant la sauvegarde")
	}
	return replaceFile(temp.Name(), to)
}
