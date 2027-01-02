package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
)

type launcher struct {
	root string
}

func main() {
	root, err := dataRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	data := flag.String("data-dir", root, "dossier des données Alaskan")
	action := flag.String("action", "", "pack pour installer les mods sans ouvrir l'interface")
	flag.Parse()
	absolute, err := filepath.Abs(*data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	l := launcher{root: absolute}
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
	if _, err := installPrism(ctx, l.root, progress); err != nil {
		return err
	}
	game, err := preparePrismInstance(l.root)
	if err != nil {
		return err
	}
	return setupPack(ctx, game, github{}, progress)
}

func (l launcher) runPrism(ctx context.Context, play bool, progress func(string), beforeLaunch func(context.Context) error) error {
	unlock, err := l.workspace()
	if err != nil {
		return err
	}
	defer unlock()
	executable, err := installPrism(ctx, l.root, progress)
	if err != nil {
		return err
	}
	game, err := preparePrismInstance(l.root)
	if err != nil {
		return err
	}
	if err := ensureGameClosed(game.Game); err != nil {
		return err
	}
	if play {
		if err := setupPack(ctx, game, github{}, progress); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	logPath := filepath.Join(l.root, "alaskan-prism.log")
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := prismCommand(l.root, executable, play)
	cmd.Stdout, cmd.Stderr = log, log
	if play {
		progress("Prism prépare Minecraft. Une fenêtre peut s’ouvrir pour la connexion ou les téléchargements.")
	} else {
		progress("Dans Prism, ajoute ton compte Microsoft, puis ferme Prism pour revenir jouer ici.")
	}
	if beforeLaunch != nil {
		if err := beforeLaunch(ctx); err != nil {
			return err
		}
	}
	// Keep the workspace locked until Prism finishes, even during account setup.
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("Prism s’est arrêté (%w). Journal : %s", err, logPath)
	}
	return nil
}
