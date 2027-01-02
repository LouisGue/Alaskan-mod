package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const jreRelease = "https://github.com/adoptium/temurin25-binaries/releases/download/jdk-25.0.5.1%2B2/"

var runtimes = map[string]blob{
	"linux": {URL: jreRelease + "OpenJDK25U-jre_x64_linux_hotspot_25.0.5.1_2.tar.gz",
		SHA256: "2edef9e4f81ec5ee426d023336d4cfbd7b4644e99884e7a73a6a867b70b17acf", Size: 61751939},
	"windows": {URL: jreRelease + "OpenJDK25U-jre_x64_windows_hotspot_25.0.5.1_2.zip",
		SHA256: "3260a1b9899f30ac80d737daafc053042c525249f52d066101fbf81d78d73f25", Size: 58599439},
}

func prepareJava(ctx context.Context, root string, progress func(string)) (string, error) {
	java := "java"
	if runtime.GOOS == "windows" {
		java += ".exe"
	}
	dir := filepath.Join(root, "runtime", "temurin-25.0.5.1")
	path := filepath.Join(dir, "bin", java)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return path, nil
	}
	progress("Installation de Java 25…")
	if err := os.MkdirAll(filepath.Dir(dir), 0755); err != nil {
		return "", err
	}
	file, ok := runtimes[runtime.GOOS]
	if !ok || runtime.GOARCH != "amd64" {
		return "", errors.New("Le runtime embarqué nécessite Linux ou Windows x86-64")
	}
	archive := filepath.Join(filepath.Dir(dir), filepath.Base(file.URL))
	if err := fetchFile(ctx, archive, file); err != nil {
		return "", err
	}
	temp, err := os.MkdirTemp(filepath.Dir(dir), ".temurin-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(temp)
	if err := extractJava(archive, temp); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	verify := exec.CommandContext(ctx, filepath.Join(temp, "bin", java), "-version")
	configureSubprocess(verify)
	if err := verify.Run(); err != nil {
		return "", errors.New("Java 25 n'a pas démarré après son installation")
	}
	if err := os.Rename(temp, dir); err != nil {
		return "", err
	}
	_ = os.Remove(archive)
	return path, nil
}

func extractJava(archive, root string) error {
	var total int64
	extract := func(name string, mode os.FileMode, size int64, src io.Reader) error {
		folder, relative, ok := strings.Cut(name, "/")
		if !ok || !strings.HasPrefix(folder, "jdk-25.") || relative == "" {
			return nil
		}
		total += size
		if size < 0 || total > 350<<20 {
			return errors.New("Archive Java trop volumineuse")
		}
		path, err := joined(root, relative)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644|mode.Perm()&0111)
		if err != nil {
			return err
		}
		_, readErr := io.CopyN(file, src, size)
		return errors.Join(readErr, file.Close())
	}
	if strings.HasSuffix(archive, ".zip") {
		z, err := zip.OpenReader(archive)
		if err != nil {
			return err
		}
		defer z.Close()
		for _, file := range z.File {
			if !file.Mode().IsRegular() {
				continue
			}
			reader, err := file.Open()
			if err != nil {
				return err
			}
			err = extract(file.Name, file.Mode(), int64(file.UncompressedSize64), reader)
			reader.Close()
			if err != nil {
				return err
			}
		}
		return nil
	}
	file, err := os.Open(archive)
	if err != nil {
		return err
	}
	defer file.Close()
	compressed, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer compressed.Close()
	reader := tar.NewReader(compressed)
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("archive Java : %w", err)
		}
		if header.Typeflag == tar.TypeReg {
			if err := extract(header.Name, os.FileMode(header.Mode), header.Size, reader); err != nil {
				return err
			}
		}
	}
}
