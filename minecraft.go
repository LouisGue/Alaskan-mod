package main

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

//go:generate javac --release 17 -d bootstrap bootstrap/AlaskanBootstrap.java
//go:embed bootstrap/AlaskanBootstrap.class
var bootstrapClass []byte

var minecraftManifest = blob{
	URL:  "https://piston-meta.mojang.com/v1/packages/9e644161ef390571bf01f72f722d6a428aedbbfd/26.4.1.json",
	SHA1: "9e644161ef390571bf01f72f722d6a428aedbbfd",
}

type launchRule struct {
	Action   string
	OS       struct{ Name, Arch string }
	Features map[string]bool
}

func allowed(rules []launchRule) bool {
	if len(rules) == 0 {
		return true
	}
	allow := false
	for _, rule := range rules {
		if rule.OS.Name != "" && rule.OS.Name != runtime.GOOS {
			continue
		}
		if rule.OS.Arch != "" && rule.OS.Arch != runtime.GOARCH && !(rule.OS.Arch == "x86_64" && runtime.GOARCH == "amd64") {
			continue
		}
		if len(rule.Features) != 0 {
			continue
		}
		allow = rule.Action == "allow"
	}
	return allow
}

type launchArguments struct {
	Game []json.RawMessage
	JVM  []json.RawMessage
}

type vanillaProfile struct {
	ID, Assets string
	AssetIndex struct {
		ID string `json:"id"`
		blob
	}
	Downloads struct{ Client blob }
	Libraries []struct {
		Rules     []launchRule
		Downloads struct{ Artifact blob }
	}
	Arguments launchArguments
}

type fabricProfile struct {
	ID, InheritsFrom, MainClass string
	Libraries                   []struct {
		Name string
		blob
	}
	Arguments launchArguments
}

type installedGame struct {
	vanilla    vanillaProfile
	fabric     fabricProfile
	classpath  []string
	root, java string
}

func prepareMinecraft(ctx context.Context, root string, progress func(string)) (installedGame, error) {
	game := installedGame{root: root}
	progress("Métadonnées de Minecraft et Fabric…")
	manifest, err := getJSON(ctx, minecraftManifest.URL)
	if err != nil {
		return game, err
	}
	digest, want := minecraftManifest.digest()
	digest.Write(manifest)
	if fmt.Sprintf("%x", digest.Sum(nil)) != want || json.Unmarshal(manifest, &game.vanilla) != nil || game.vanilla.ID != minecraftVersion {
		return game, errors.New("Les métadonnées Minecraft ne correspondent pas à la version épinglée")
	}
	fabricURL := "https://meta.fabricmc.net/v2/versions/loader/" + minecraftVersion + "/" + fabricVersion + "/profile/json"
	fabric, err := getJSON(ctx, fabricURL)
	if err != nil {
		return game, err
	}
	if json.Unmarshal(fabric, &game.fabric) != nil || game.fabric.InheritsFrom != minecraftVersion ||
		game.fabric.ID != "fabric-loader-"+fabricVersion+"-"+minecraftVersion ||
		game.fabric.MainClass != "net.fabricmc.loader.impl.launch.knot.KnotClient" {
		return game, errors.New("Le profil Fabric ne correspond pas au pack Alaskan")
	}
	progress("Client Minecraft et bibliothèques…")
	for _, lib := range game.fabric.Libraries {
		group, name, version, err := mavenParts(lib.Name)
		if err != nil || lib.URL != "https://maven.fabricmc.net/" {
			return game, errors.New("Une bibliothèque Fabric ne correspond pas au dépôt officiel")
		}
		rel := group + "/" + name + "/" + version + "/" + name + "-" + version + ".jar"
		file := lib.blob
		// Fabric Meta omits the loader JAR's size and digest.
		if lib.Name == "net.fabricmc:fabric-loader:"+fabricVersion {
			file.Size = 1988880
			file.SHA512 = "3a9ac4c7ff484c0cd962d54f685dd5384f4120b5acb9c377b92d20c08242ad0480a1fa7ddfa7d2a1ba2b4c2d297465e954a900bee8ace57caadc55a17a5657e0"
		}
		file.URL += rel
		if err := game.addLibrary(ctx, rel, file); err != nil {
			return game, err
		}
	}
	for _, lib := range game.vanilla.Libraries {
		if !allowed(lib.Rules) || lib.Downloads.Artifact.URL == "" {
			continue
		}
		file := lib.Downloads.Artifact
		if err := game.addLibrary(ctx, file.Path, file); err != nil {
			return game, err
		}
	}
	client := filepath.Join(root, "versions", minecraftVersion, "client.jar")
	if err := fetchFile(ctx, client, game.vanilla.Downloads.Client); err != nil {
		return game, err
	}
	game.classpath = append(game.classpath, client)
	game.java, err = prepareJava(ctx, root, progress)
	if err != nil {
		return game, err
	}
	return game, nil
}

func mavenParts(coordinate string) (string, string, string, error) {
	parts := strings.Split(coordinate, ":")
	if len(parts) != 3 {
		return "", "", "", errors.New("coordonnée Maven invalide")
	}
	for _, part := range parts {
		if part == "" || strings.ContainsAny(part, `/\%?#`) || strings.Contains(part, "..") {
			return "", "", "", errors.New("coordonnée Maven invalide")
		}
	}
	return strings.ReplaceAll(parts[0], ".", "/"), parts[1], parts[2], nil
}

func getJSON(ctx context.Context, source string) ([]byte, error) {
	resp, err := getFile(ctx, source)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	const maxMetadata = 8 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxMetadata+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxMetadata {
		return nil, errors.New("métadonnées trop volumineuses")
	}
	return raw, nil
}

func (g *installedGame) addLibrary(ctx context.Context, rel string, file blob) error {
	path, err := joined(filepath.Join(g.root, "libraries"), rel)
	if err != nil {
		return err
	}
	if err := fetchFile(ctx, path, file); err != nil {
		return fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	g.classpath = append(g.classpath, path)
	return nil
}

func (g installedGame) installAssets(ctx context.Context, progress func(string)) error {
	profile := g.vanilla.AssetIndex
	if _, err := strconv.Atoi(profile.ID); err != nil {
		return errors.New("identifiant des ressources Minecraft invalide")
	}
	root := filepath.Join(g.root, "assets")
	index := filepath.Join(root, "indexes", profile.ID+".json")
	if err := fetchFile(ctx, index, profile.blob); err != nil {
		return err
	}
	raw, err := os.ReadFile(index)
	if err != nil {
		return err
	}
	var data struct {
		Objects map[string]struct {
			Hash string
			Size int64
		}
	}
	if json.Unmarshal(raw, &data) != nil || len(data.Objects) == 0 {
		return errors.New("l'index des ressources Minecraft est illisible")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	queue := make(chan blob)
	var workers sync.WaitGroup
	var completed atomic.Int64
	var firstErr error
	var first sync.Once
	progress(fmt.Sprintf("Ressources Minecraft : 0/%d", len(data.Objects)))
	for range 8 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for file := range queue {
				if err := fetchFile(ctx, filepath.Join(root, "objects", file.Path), file); err != nil {
					first.Do(func() { firstErr = err; cancel() })
					return
				}
				count := completed.Add(1)
				if count%100 == 0 {
					progress(fmt.Sprintf("Ressources Minecraft : %d/%d", count, len(data.Objects)))
				}
			}
		}()
	}
send:
	for _, entry := range data.Objects {
		if len(entry.Hash) != 40 || strings.Trim(entry.Hash, "0123456789abcdef") != "" {
			first.Do(func() { firstErr = errors.New("empreinte de ressource invalide"); cancel() })
			break
		}
		rel := entry.Hash[:2] + "/" + entry.Hash
		select {
		case queue <- blob{Path: rel, SHA1: entry.Hash, Size: entry.Size, URL: "https://resources.download.minecraft.net/" + rel}:
		case <-ctx.Done():
			break send
		}
	}
	close(queue)
	workers.Wait()
	if firstErr != nil {
		return firstErr
	}
	return ctx.Err()
}

func arguments(raw []json.RawMessage) ([]string, error) {
	var out []string
	for _, option := range raw {
		var direct string
		if json.Unmarshal(option, &direct) == nil {
			out = append(out, direct)
			continue
		}
		var choice struct {
			Rules []launchRule
			Value json.RawMessage
		}
		if err := json.Unmarshal(option, &choice); err != nil {
			return nil, err
		}
		if allowed(choice.Rules) {
			var values []string
			if json.Unmarshal(choice.Value, &direct) == nil {
				out = append(out, direct)
			} else if err := json.Unmarshal(choice.Value, &values); err != nil {
				return nil, err
			} else {
				out = append(out, values...)
			}
		}
	}
	return out, nil
}

func (g installedGame) command(game instance, player gameAccount, memory int) (*exec.Cmd, error) {
	jvm, err := arguments(append(g.vanilla.Arguments.JVM, g.fabric.Arguments.JVM...))
	if err != nil {
		return nil, err
	}
	gameArgs, err := arguments(append(g.vanilla.Arguments.Game, g.fabric.Arguments.Game...))
	if err != nil {
		return nil, err
	}
	natives := filepath.Join(g.root, "natives")
	if err := os.MkdirAll(natives, 0755); err != nil {
		return nil, err
	}
	bootstrap := filepath.Join(g.root, "bootstrap")
	if err := os.MkdirAll(bootstrap, 0755); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(bootstrap, "AlaskanBootstrap.class"), bootstrapClass, 0644); err != nil {
		return nil, err
	}
	replace := strings.NewReplacer(
		"${natives_directory}", natives,
		"${launcher_name}", "AlaskanLauncher", "${launcher_version}", "2.0",
		"${classpath}", strings.Join(append([]string{bootstrap}, g.classpath...), string(os.PathListSeparator)),
		"${auth_player_name}", player.Name, "${auth_uuid}", player.UUID,
		"${auth_access_token}", player.AccessToken, "${clientid}", player.ClientID, "${auth_xuid}", player.XUID,
		"${version_name}", g.fabric.ID, "${version_type}", "release",
		"${game_directory}", game.Game, "${assets_root}", filepath.Join(g.root, "assets"),
		"${assets_index_name}", g.vanilla.AssetIndex.ID,
	)
	args := append([]string{fmt.Sprintf("-Xmx%dG", memory)}, jvm...)
	args = append(args, "AlaskanBootstrap")
	for i := range args {
		args[i] = replace.Replace(args[i])
		if strings.Contains(args[i], "${") {
			return nil, errors.New("une option Minecraft n'a pas pu être résolue")
		}
	}
	cmd := exec.Command(g.java, args...)
	var input bytes.Buffer
	if err := binary.Write(&input, binary.BigEndian, int32(len(gameArgs))); err != nil {
		return nil, err
	}
	for _, raw := range gameArgs {
		arg := replace.Replace(raw)
		if strings.Contains(arg, "${") || len(arg) > 65536 {
			return nil, errors.New("un argument Minecraft n'a pas pu être résolu")
		}
		if err := binary.Write(&input, binary.BigEndian, int32(len(arg))); err != nil {
			return nil, err
		}
		input.WriteString(arg)
	}
	cmd.Stdin = &input
	cmd.Dir = game.Game
	configureSubprocess(cmd)
	return cmd, nil
}
