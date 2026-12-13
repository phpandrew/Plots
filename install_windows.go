//go:build windows

package main

import (
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"plots/internal/updatesig"
)

// Moving Plots to its own folder.
//
// Plots is one exe and runs from wherever it was downloaded to, usually the
// desktop or Downloads. That works, but those are folders other files land
// in by themselves, right beside the program, and Plots' own files
// (Plots.old.exe, updates in progress) clutter them. So Plots offers once
// to move itself to %LOCALAPPDATA%\Programs\Plots, the per-user place for
// programs, and adds a Start menu shortcut so it can still be found.

const movedFromFlag = "--moved-from="

func installDir() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		if p, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0); err == nil {
			base = p
		}
	}
	if base == "" {
		return ""
	}
	return filepath.Join(base, "Programs", "Plots")
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// exeHome reports where Plots.exe is, and a short name for the folder if
// it's one that files arrive in on their own ("" if it's fine where it is).
func exeHome() (exe, busyFolder string) {
	exe, err := os.Executable()
	if err != nil {
		return "", ""
	}
	dir := filepath.Dir(exe)
	if samePath(dir, installDir()) {
		return exe, ""
	}
	for _, f := range []struct {
		id   *windows.KNOWNFOLDERID
		name string
	}{
		{windows.FOLDERID_Desktop, T("your desktop")},
		{windows.FOLDERID_PublicDesktop, T("your desktop")},
		{windows.FOLDERID_Downloads, T("your Downloads folder")},
	} {
		if p, err := windows.KnownFolderPath(f.id, 0); err == nil && samePath(dir, p) {
			return exe, f.name
		}
	}
	if t := os.TempDir(); t != "" && strings.HasPrefix(strings.ToLower(dir)+`\`, strings.ToLower(filepath.Clean(t))+`\`) {
		return exe, T("a temporary folder")
	}
	return exe, ""
}

// maybeOfferMove asks, once, to move Plots out of the desktop or Downloads.
func (a *App) maybeOfferMove() {
	if a.cfg.MoveAsked {
		return
	}
	_, busy := exeHome()
	if busy == "" || installDir() == "" {
		return
	}
	a.cfg.MoveAsked = true
	a.markDirty()
	a.save(true)
	a.offerMove(0, busy)
}

// offerMove explains the move and does it if the user agrees.
func (a *App) offerMove(owner HWND, busy string) {
	dst := installDir()
	msg := T("Move Plots to its own folder?")
	if busy != "" {
		msg = Tf("Plots is running from %s.", busy) + " " + T("Downloads and saved files land right beside the program there, and Plots' own files clutter it.") + "\n\n" + msg
	}
	msg += "\n\n" + dst + "\n\n" + T("Your plots and settings stay as they are. Plots restarts from the new folder, gets a Start menu shortcut, and the old Plots.exe is removed. Shortcuts you made to the old one will need making again.")
	if messageBox(owner, msg, "Plots", MB_YESNO|0x20 /*MB_ICONQUESTION*/) != IDYES {
		return
	}
	if err := a.moveSelf(); err != nil {
		log.Println("move:", err)
		messageBox(owner, Tf("Plots couldn't be moved: %s", err.Error()), "Plots", MB_OK|MB_ICONWARNING)
	}
}

// moveSelf copies Plots.exe to installDir, checks the copy, starts it and quits.
// The new copy removes this one once it has exited.
func (a *App) moveSelf() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := installDir()
	if dir == "" {
		return errors.New("no local app data folder")
	}
	if samePath(filepath.Dir(exe), dir) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(dir, "Plots.exe")
	tmp := dst + ".new"
	if err := copyFile(exe, tmp); err != nil {
		return err
	}
	want, err1 := updatesig.HashFile(exe)
	got, err2 := updatesig.HashFile(tmp)
	if err1 != nil || err2 != nil || want != got {
		os.Remove(tmp)
		return errors.New("the copy didn't match")
	}
	os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := startMenuShortcut(dst); err != nil {
		log.Println("move: start menu shortcut:", err) // not fatal
	}
	a.save(true)
	cmd := exec.Command(dst, movedFromFlag+exe)
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return err
	}
	log.Println("move: restarting from", dst)
	a.quit()
	return nil
}

// removeOldCopy deletes the Plots.exe this copy was moved from, but only if
// it really is the same program (byte for byte) and isn't this file.
func removeOldCopy(old string) {
	self, err := os.Executable()
	if err != nil || old == "" || samePath(old, self) || !strings.EqualFold(filepath.Ext(old), ".exe") {
		return
	}
	mine, err := updatesig.HashFile(self)
	if err != nil {
		return
	}
	for i := 0; i < 40; i++ { // the old copy may still be closing
		theirs, err := updatesig.HashFile(old)
		if os.IsNotExist(err) {
			break
		}
		if err == nil {
			if theirs != mine {
				return // not our file: leave it alone
			}
			if os.Remove(old) == nil {
				break
			}
		}
		time.Sleep(250 * time.Millisecond)
	}
	// its leftover from the last update, if any
	if prev := filepath.Join(filepath.Dir(old), "Plots.old.exe"); !samePath(filepath.Dir(old), filepath.Dir(self)) {
		os.Remove(prev)
	}
}

var (
	CLSID_ShellLink  = windows.GUID{0x00021401, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	IID_IShellLinkW  = windows.GUID{0x000214F9, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	IID_IPersistFile = windows.GUID{0x0000010B, 0x0000, 0x0000, [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
)

// startMenuShortcut creates (or replaces) Start menu > Plots, pointing at exe.
func startMenuShortcut(exe string) error {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0)
	if err != nil {
		return err
	}
	var link comObj
	hr := call(pCoCreateInstance, uintptr(unsafe.Pointer(&CLSID_ShellLink)), 0, CLSCTX_ALL,
		uintptr(unsafe.Pointer(&IID_IShellLinkW)), uintptr(unsafe.Pointer(&link)))
	if int32(hr) < 0 || link == 0 {
		return hresult("CoCreateInstance(ShellLink)", hr)
	}
	defer link.Release()
	if hr := link.vcall(20 /*SetPath*/, up(exe)); int32(hr) < 0 {
		return hresult("IShellLink.SetPath", hr)
	}
	link.vcall(9 /*SetWorkingDirectory*/, up(filepath.Dir(exe)))
	link.vcall(7 /*SetDescription*/, up("Plots - desktop groups"))
	pf, err := link.QI(&IID_IPersistFile)
	if err != nil {
		return err
	}
	defer pf.Release()
	if hr := pf.vcall(6 /*Save*/, up(filepath.Join(programs, "Plots.lnk")), 1); int32(hr) < 0 {
		return hresult("IPersistFile.Save", hr)
	}
	return nil
}
