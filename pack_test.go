package main

import "testing"

func TestAlaskanPackIsPinned(t *testing.T) {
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
