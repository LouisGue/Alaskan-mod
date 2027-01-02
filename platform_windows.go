package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
	"unsafe"
)

var windowsKernel = syscall.NewLazyDLL("kernel32.dll")
var lockFile = windowsKernel.NewProc("LockFileEx")
var moveFile = windowsKernel.NewProc("MoveFileExW")

func acquireLock(path string) (func(), error) {
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return nil, errors.New("Le verrou d'instance n'est pas un fichier normal")
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	var overlapped syscall.Overlapped
	const exclusiveAndImmediate = 3
	result, _, _ := lockFile.Call(file.Fd(), exclusiveAndImmediate, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if result == 0 {
		file.Close()
		return nil, errors.New("Une mise à jour Alaskan est déjà en cours pour cette instance")
	}
	return func() { _ = file.Close() }, nil
}

func ensureGameClosed(game string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop'; Get-CimInstance Win32_Process -Filter "Name='java.exe'" | Where-Object { $_.ExecutablePath -and $_.ExecutablePath.StartsWith($env:ALASKAN_RUNTIME_PREFIX, [StringComparison]::OrdinalIgnoreCase) -and $_.CommandLine -match 'AlaskanBootstrap$' } | ForEach-Object { $_.ProcessId }`)
	cmd.Env = append(os.Environ(), "ALASKAN_RUNTIME_PREFIX="+filepath.Join(filepath.Dir(game), "runtime")+`\`)
	configureSubprocess(cmd)
	out, err := cmd.Output()
	if err != nil {
		return errors.New("Impossible de vérifier si Minecraft tourne. La mise à jour a été annulée")
	}
	if len(bytes.TrimSpace(out)) != 0 {
		return errors.New("Minecraft est encore ouvert. Ferme le jeu avant la mise à jour")
	}
	return nil
}

func replaceFile(from, to string) error {
	source, err := syscall.UTF16PtrFromString(from)
	if err != nil {
		return err
	}
	dest, err := syscall.UTF16PtrFromString(to)
	if err != nil {
		return err
	}
	const replaceAndFlush = 9
	result, _, err := moveFile.Call(uintptr(unsafe.Pointer(source)), uintptr(unsafe.Pointer(dest)), replaceAndFlush)
	if result == 0 {
		return err
	}
	return nil
}

func configureSubprocess(cmd *exec.Cmd) {
	const createNoWindow = 0x08000000
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
}

func openBrowser(address string) error {
	shell := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	operation, _ := syscall.UTF16PtrFromString("open")
	target, err := syscall.UTF16PtrFromString(address)
	if err != nil {
		return err
	}
	result, _, _ := shell.Call(0, uintptr(unsafe.Pointer(operation)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if result <= 32 {
		return errors.New("Impossible d'ouvrir le navigateur")
	}
	return nil
}
