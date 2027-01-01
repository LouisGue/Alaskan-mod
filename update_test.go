package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

type testRelease struct {
	file asset
	data []byte
	err  error
}

func (r testRelease) latest(context.Context) (asset, error) { return r.file, nil }
func (r testRelease) download(_ context.Context, _ asset, w io.Writer) error {
	if _, err := w.Write(r.data); err != nil {
		return err
	}
	return r.err
}

func makeRelease(t *testing.T, version string) testRelease {
	t.Helper()
	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	entry, err := writer.Create("fabric.mod.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.NewEncoder(entry).Encode(modManifest{"alaskan", version,
		map[string]string{"minecraft": "~26.4.1", "fabricloader": ">=0.20.1"}}); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	data := buffer.Bytes()
	hash := sha256.Sum256(data)
	return testRelease{asset{ID: 1, Name: "alaskan-mod-" + version + ".jar", Digest: hex.EncodeToString(hash[:]),
		Size: int64(len(data)), tag: "v" + version}, data, nil}
}

func TestUpdatePreservesModsAndBacksUpOldJar(t *testing.T) {
	dir := t.TempDir()
	mods := filepath.Join(dir, "minecraft", "mods")
	if err := os.MkdirAll(mods, 0755); err != nil {
		t.Fatal(err)
	}
	game := instance{ID: "alaskan", Minecraft: "26.4.1", Loader: "0.20.1", Game: filepath.Dir(mods)}
	old := makeRelease(t, "0.49.4")
	next := makeRelease(t, "0.49.5")
	target := filepath.Join(mods, old.file.Name)
	other := filepath.Join(mods, "offgrid.jar")
	for path, content := range map[string][]byte{target: old.data, other: []byte("untouched")} {
		if err := os.WriteFile(path, content, 0644); err != nil {
			t.Fatal(err)
		}
	}
	assertContents := func(path string, want []byte) {
		t.Helper()
		if raw, err := os.ReadFile(path); err != nil || !bytes.Equal(raw, want) {
			t.Fatalf("contenu inattendu : %s (%v)", path, err)
		}
	}
	broken := next
	broken.err = errors.New("liaison interrompue")
	if _, err := update(context.Background(), broken, game); err == nil {
		t.Fatal("mise à jour interrompue acceptée")
	}
	assertContents(target, old.data)
	corrupt := next
	corrupt.data = []byte("invalid")
	if _, err := update(context.Background(), corrupt, game); err == nil {
		t.Fatal("empreinte invalide acceptée")
	}
	assertContents(target, old.data)
	if _, err := update(context.Background(), next, game); err != nil {
		t.Fatal(err)
	}
	assertContents(target, next.data)
	assertContents(other, []byte("untouched"))
	assertContents(filepath.Join(dir, "alaskan-mod-backups", "alaskan-0.49.4-"+old.file.Digest+".jar"), old.data)
	if _, err := update(context.Background(), next, game); err != nil {
		t.Fatal(err)
	}
	if _, err := update(context.Background(), old, game); err == nil {
		t.Fatal("retour automatique à une ancienne version")
	}
	assertContents(target, next.data)
}

func TestRejectMismatchedMinecraftVersion(t *testing.T) {
	release := makeRelease(t, "0.49.5")
	game := instance{Game: filepath.Join(t.TempDir(), "minecraft"), Minecraft: "26.3", Loader: "0.20.1"}
	if err := os.Mkdir(game.Game, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := update(context.Background(), release, game); err == nil {
		t.Fatal("instance Minecraft incompatible acceptée")
	}
	if _, err := os.Stat(filepath.Join(game.Game, "mods", "alaskan-mod-managed.jar")); !os.IsNotExist(err) {
		t.Fatal("le mod a été installé dans une instance incompatible")
	}
}

func TestInstanceUpdateLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	unlock, err := acquireLock(path)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if second, err := acquireLock(path); err == nil {
		second()
		t.Fatal("deux mises à jour concurrentes ont pu prendre le verrou")
	}
}
