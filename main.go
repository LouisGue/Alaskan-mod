package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

type launcher struct {
	root, prism string
	remote      source
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	root := flag.String("prism-dir", prismRoot(), "dossier des données de PrismLauncher")
	prism := flag.String("prism", "", "chemin de l'exécutable PrismLauncher")
	id := flag.String("instance", "", "identifiant d'instance PrismLauncher")
	action := flag.String("action", "", "check, update, play ou offline ; vide pour l'interface")
	noBrowser := flag.Bool("no-browser", false, "afficher l'URL de l'interface sans ouvrir le navigateur")
	flag.Parse()
	absolute, err := filepath.Abs(*root)
	if err != nil {
		return err
	}
	if resolved, err := filepath.EvalSymlinks(absolute); err == nil {
		absolute = resolved
	}
	app := launcher{root: absolute, prism: *prism, remote: github{}}
	if *action == "" {
		return serveLauncher(app, *id, *noBrowser)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	message, err := app.perform(ctx, *id, *action)
	if err != nil {
		return err
	}
	fmt.Println(message)
	return nil
}

func (app launcher) perform(ctx context.Context, id, action string) (string, error) {
	all, err := instances(app.root)
	if err != nil {
		return "", err
	}
	game, err := findInstance(all, id)
	if err != nil {
		return "", err
	}
	switch action {
	case "check":
		local, err := getInstalled(game)
		if err != nil {
			return "", err
		}
		available, err := app.remote.latest(ctx)
		if err != nil {
			return "", err
		}
		version := local.Version
		if version == "" {
			version = "non installé"
		}
		return fmt.Sprintf("Local : %s · GitHub : %s", version, available.tag), nil
	case "update":
		return update(ctx, app.remote, game)
	case "play", "offline":
		message := "Version locale"
		if action == "play" {
			message, err = update(ctx, app.remote, game)
			if err != nil {
				return "", err
			}
		}
		if err := ensureGameClosed(game.Game); err != nil {
			return "", err
		}
		current, err := getInstalled(game)
		if err != nil {
			return "", err
		}
		if current.Path == "" {
			return "", errors.New("Installe Alaskan avant de jouer")
		}
		if err := manifestCompatible(current.modManifest, game); err != nil {
			return "", err
		}
		if err := launchPrism(app.root, app.prism, game); err != nil {
			return "", err
		}
		return message + ". Lancement demandé à PrismLauncher", nil
	default:
		return "", errors.New("Action inconnue : utilise check, update, play ou offline")
	}
}
