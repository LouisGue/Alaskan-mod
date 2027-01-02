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

func closeWindowDuringPlay() bool { return false }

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
	state := prismStateForGame(game)
	runtime := filepath.Join(filepath.Dir(game), "runtime") + `\`
	prism := ""
	if state != "" {
		prism = prismBinaryDirForState(state) + `\`
		runtime = state + `\`
	}
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		`$ErrorActionPreference='Stop'; $p=$env:ALASKAN_PRISM; $r=$env:ALASKAN_RUNTIME; $cmp=[StringComparison]::OrdinalIgnoreCase
Get-CimInstance Win32_Process -Filter "Name='java.exe' OR Name='javaw.exe' OR Name='prismlauncher.exe'" | Where-Object {
    ($_.ExecutablePath -and $_.ExecutablePath.StartsWith($r, $cmp)) -or
    ($p -and $_.ExecutablePath -and $_.ExecutablePath.StartsWith($p, $cmp)) -or
    ($p -and $_.CommandLine -and $_.CommandLine.IndexOf($p, $cmp) -ge 0)
} | ForEach-Object { $_.ProcessId }`)
	cmd.Env = append(os.Environ(), "ALASKAN_RUNTIME="+runtime, "ALASKAN_PRISM="+prism)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	out, err := cmd.Output()
	if err != nil {
		return errors.New("Impossible de vérifier si Minecraft tourne. La mise à jour a été annulée")
	}
	if len(bytes.TrimSpace(out)) != 0 {
		return errors.New("Prism ou Minecraft est encore ouvert. Ferme-le avant de continuer")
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
