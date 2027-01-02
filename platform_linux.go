package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

func closeWindowDuringPlay() bool {
	return (os.Getenv("WAYLAND_DISPLAY") != "" || os.Getenv("WAYLAND_SOCKET") != "") &&
		strings.Contains(":"+strings.ToLower(os.Getenv("XDG_CURRENT_DESKTOP"))+":", ":hyprland:")
}

func acquireLock(path string) (func(), error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		return nil, errors.New("Une mise à jour Alaskan est déjà en cours pour cette instance")
	}
	return func() { _ = file.Close() }, nil
}

func ensureGameClosed(game string) error {
	processes, err := os.ReadDir("/proc")
	if err != nil {
		return err
	}
	prismState := prismStateForGame(game)
	for _, process := range processes {
		if _, err := strconv.Atoi(process.Name()); err != nil {
			continue
		}
		pid := filepath.Join("/proc", process.Name())
		cwd, err := os.Readlink(filepath.Join(pid, "cwd"))
		if err == nil && prismState != "" && cwd == prismState {
			exe, err := os.Readlink(filepath.Join(pid, "exe"))
			if err == nil && strings.HasPrefix(exe, prismBinaryDirForState(prismState)+"/") {
				return errors.New("Prism est encore ouvert. Ferme sa fenêtre avant de continuer")
			}
		}
		if err != nil || cwd != game && !strings.HasPrefix(cwd, game+string(filepath.Separator)) {
			continue
		}
		exe, err := os.Readlink(filepath.Join(pid, "exe"))
		if err == nil && filepath.Base(exe) == "java" {
			return errors.New("Minecraft est encore ouvert dans cette instance. Ferme-le avant la mise à jour")
		}
	}
	return nil
}

func replaceFile(from, to string) error {
	if err := os.Rename(from, to); err != nil {
		return err
	}
	if dir, err := os.Open(filepath.Dir(to)); err == nil {
		defer dir.Close()
		_ = dir.Sync()
	}
	return nil
}
