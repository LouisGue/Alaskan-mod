package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type launcher struct {
	root, clientID string
	memory         int
}

func main() {
	root, err := dataRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data := flag.String("data-dir", root, "dossier des données Alaskan")
	client := flag.String("client-id", msaClientID, "identifiant Microsoft public autorisé pour Alaskan")
	memory := flag.Int("memory", 5, "mémoire du jeu, en Gio")
	action := flag.String("action", "", "pack pour installer les mods sans ouvrir l'interface")
	flag.Parse()
	absolute, err := filepath.Abs(*data)
	if err != nil || *memory < 2 || *memory > 32 {
		fmt.Fprintln(os.Stderr, "Dossier invalide ou mémoire hors de l'intervalle de 2 à 32 Gio")
		os.Exit(1)
	}
	l := launcher{root: absolute, clientID: *client, memory: *memory}
	if *action == "" {
		runDesktop(l)
		return
	}
	if *action != "pack" {
		fmt.Fprintln(os.Stderr, "Action inconnue")
		os.Exit(1)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	if err := l.install(ctx, func(message string) { fmt.Println(message) }); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("Pack Alaskan installé")
}

func dataRoot() (string, error) {
	if runtime.GOOS == "windows" {
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			return filepath.Join(local, "AlaskanLauncher"), nil
		}
		conf, err := os.UserConfigDir()
		return filepath.Join(conf, "AlaskanLauncher"), err
	}
	if data := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(data) {
		return filepath.Join(data, "AlaskanLauncher"), nil
	}
	home, err := os.UserHomeDir()
	return filepath.Join(home, ".local", "share", "AlaskanLauncher"), err
}

func (l launcher) workspace() (func(), error) {
	if err := os.MkdirAll(l.root, 0700); err != nil {
		return nil, err
	}
	return acquireLock(filepath.Join(l.root, ".alaskan-pack.lock"))
}

func (l launcher) install(ctx context.Context, progress func(string)) error {
	unlock, err := l.workspace()
	if err != nil {
		return err
	}
	defer unlock()
	return setupPack(ctx, packInstance(l.root), github{}, progress)
}

func (l launcher) play(ctx context.Context, account gameAccount, progress func(string)) error {
	if account.AccessToken == "" {
		return errors.New("Connecte ton compte Minecraft Java avant de jouer")
	}
	unlock, err := l.workspace()
	if err != nil {
		return err
	}
	defer unlock()
	game := packInstance(l.root)
	if err := setupPack(ctx, game, github{}, progress); err != nil {
		return err
	}
	prepared, err := prepareMinecraft(ctx, l.root, progress)
	if err != nil {
		return err
	}
	if err := prepared.installAssets(ctx, progress); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := ensureGameClosed(game.Game); err != nil {
		return err
	}
	cmd, err := prepared.command(game, account, l.memory)
	if err != nil {
		return err
	}
	gameLog, err := os.OpenFile(filepath.Join(l.root, "minecraft.log"), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	cmd.Stdout, cmd.Stderr = gameLog, gameLog
	if err := cmd.Start(); err != nil {
		gameLog.Close()
		return err
	}
	go func() {
		_ = cmd.Wait()
		_ = gameLog.Close()
	}()
	return nil
}
