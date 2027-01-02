package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNativePackIsPinned(t *testing.T) {
	files, err := packMods()
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 29 {
		t.Fatalf("%d mods tiers au lieu de 29", len(files))
	}
	for _, file := range files {
		if !downloadURL(file.URL) || file.Size <= 0 {
			t.Fatalf("métadonnées invalides : %s", file.Name)
		}
	}
}

func TestLaunchArgumentsExcludeSecretsFromCommandLine(t *testing.T) {
	root := t.TempDir()
	profile := installedGame{root: root, java: "java", classpath: []string{filepath.Join(root, "fabric.jar")}}
	profile.fabric.MainClass = "net.fabricmc.loader.impl.launch.knot.KnotClient"
	profile.fabric.ID = "fabric-loader-0.20.1-26.4.1"
	profile.vanilla.AssetIndex.ID = "36"
	if err := json.Unmarshal([]byte(`{"jvm":["-cp","${classpath}"],"game":["--username","${auth_player_name}","--accessToken","${auth_access_token}"]}`),
		&profile.vanilla.Arguments); err != nil {
		t.Fatal(err)
	}
	cmd, err := profile.command(packInstance(root), gameAccount{Name: "AlaskanTest", AccessToken: "fixture-session"}, 5)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "fixture-session") || cmd.Args[len(cmd.Args)-1] != "AlaskanBootstrap" {
		t.Fatal("le jeton ne doit pas figurer dans la ligne de commande")
	}
	input, _ := io.ReadAll(cmd.Stdin)
	if !strings.Contains(string(input), "fixture-session") {
		t.Fatal("le jeu ne reçoit pas la session")
	}
	if _, err := os.Stat(filepath.Join(root, "bootstrap", "AlaskanBootstrap.class")); err != nil {
		t.Fatal(err)
	}
}

func TestMojangRulesSkipOptionalQuickPlay(t *testing.T) {
	var raw []json.RawMessage
	if err := json.Unmarshal([]byte(`["--version", "26.4.1", {"rules":[{"action":"allow","features":{"has_quick_plays_support":true}}],"value":["--quickPlayPath","${quickPlayPath}"]}]`), &raw); err != nil {
		t.Fatal(err)
	}
	got, err := arguments(raw)
	if err != nil || !reflect.DeepEqual(got, []string{"--version", "26.4.1"}) {
		t.Fatalf("arguments inattendus : %v, %v", got, err)
	}
}

func TestNoLoginWithoutAnAuthorizedClientID(t *testing.T) {
	if _, err := signIn(context.Background(), "", func(deviceCode) { t.Fatal("connexion inattendue") }); err == nil {
		t.Fatal("la connexion devrait indiquer que le client ID est requis")
	}
}
