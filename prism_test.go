package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestPrismInstanceKeepsPreviousBetaWorlds(t *testing.T) {
	root := t.TempDir()
	oldWorld := filepath.Join(root, "game", "saves", "a-world", "level.dat")
	if err := os.MkdirAll(filepath.Dir(oldWorld), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(oldWorld, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	game, err := preparePrismInstance(root)
	if err != nil {
		t.Fatal(err)
	}
	if game.ID != "alaskan" || game.Game != filepath.Join(root, "prism-"+prismVersion, "UserData", "instances", "alaskan", "minecraft") {
		t.Fatalf("instance incorrecte : %+v", game)
	}
	world := filepath.Join(game.Game, "saves", "a-world", "level.dat")
	if data, err := os.ReadFile(world); err != nil || string(data) != "fixture" {
		t.Fatalf("monde absent ou différent : %v", err)
	}
	for _, file := range []string{"instance.cfg", "mmc-pack.json"} {
		if _, err := os.Stat(filepath.Join(filepath.Dir(game.Game), file)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := preparePrismInstance(root); err != nil {
		t.Fatal(err)
	}
}

func TestPrismPlayTargetsOnlyAlaskan(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PRISMLAUNCHER_DATA_DIR", "external-profile")
	cmd := prismCommand(root, "prism", true)
	want := []string{"prism", "--launch", "alaskan"}
	if !reflect.DeepEqual(cmd.Args, want) || cmd.Dir != filepath.Join(root, "prism-"+prismVersion, "UserData") {
		t.Fatalf("lancement inattendu : %v dans %s", cmd.Args, cmd.Dir)
	}
	for _, entry := range cmd.Env {
		if strings.HasPrefix(entry, "PRISMLAUNCHER_DATA_DIR=") {
			t.Fatal("une variable héritée peut rediriger le profil Prism")
		}
	}
}

func TestPreviousPrismDataMovesIntoPortableUserData(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "prism", "instances", prismInstanceID, "minecraft", "saves")
	if err := os.MkdirAll(old, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "fixture"), []byte("save"), 0600); err != nil {
		t.Fatal(err)
	}
	game, err := preparePrismInstance(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(game.Game, "saves", "fixture")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("les données doivent être reprises dans le vrai dossier portable")
	}
}
