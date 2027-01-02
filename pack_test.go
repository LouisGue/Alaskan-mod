package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAlaskanPackIsPinned(t *testing.T) {
	files, err := packMods()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 29 {
		t.Fatalf("%d mods tiers au lieu de 29", len(files))
	}
	for _, file := range files {
		if !packURL(file.URL) || file.Size <= 0 || strings.Contains(strings.ToLower(file.Name), "decocraft") {
			t.Fatalf("métadonnées invalides : %s", file.Name)
		}
	}
}

func TestRetireDecocraftBacksUpWorldsAndMods(t *testing.T) {
	instance := t.TempDir()
	game := filepath.Join(instance, "minecraft")
	files := []string{
		"mods/decocraft-4.0.6.jar",
		"mods/DecoCraft-Collection.jar.disabled",
		"mods/refurbished_furniture.jar",
		"saves/Atelier des structures/level.dat",
	}
	for _, file := range files {
		path := filepath.Join(game, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(file), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := retireDecocraft(game, func(string) {}); err != nil {
			t.Fatal(err)
		}
	}
	backups, err := filepath.Glob(filepath.Join(instance, "alaskan-decocraft-backup-*"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("une seule sauvegarde attendue, obtenu %v (%v)", backups, err)
	}
	assertFile := func(root, file string) {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil || string(data) != file {
			t.Fatalf("%s : contenu incorrect (%v)", file, err)
		}
	}
	for _, file := range files[:2] {
		assertFile(backups[0], file)
		if _, err := os.Stat(filepath.Join(game, filepath.FromSlash(file))); !os.IsNotExist(err) {
			t.Fatalf("%s est encore dans mods", file)
		}
	}
	assertFile(game, files[2])
	assertFile(game, files[3])
	assertFile(backups[0], files[3])
}
