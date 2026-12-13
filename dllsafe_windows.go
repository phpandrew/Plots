//go:build windows

package main

// DLL search hardening.
//
// Plots' own DLLs are always loaded from System32. But Windows components
// running inside Plots (the file dialogs, thumbnail and right-click-menu
// handlers) load more DLLs by bare name, and by default Windows looks for
// those in the folder Plots.exe is in, then the current folder, before
// System32. If Plots.exe sits somewhere files arrive on their own, such as
// the desktop or Downloads, a DLL with the right name dropped there would
// be loaded and run as you.
//
// hardenDllSearch takes the application folder and the current folder out
// of that search for the whole process. It must run before anything else.

var (
	pSetDefaultDllDirectories = kernel32.NewProc("SetDefaultDllDirectories")
	pSetDllDirectoryW         = kernel32.NewProc("SetDllDirectoryW")
)

func hardenDllSearch() {
	const (
		loadLibrarySearchUserDirs = 0x400
		loadLibrarySearchSystem32 = 0x800
	)
	if pSetDefaultDllDirectories.Find() == nil {
		pSetDefaultDllDirectories.Call(loadLibrarySearchSystem32 | loadLibrarySearchUserDirs)
	}
	if pSetDllDirectoryW.Find() == nil {
		pSetDllDirectoryW.Call(up("")) // drop the current folder from the search
	}
}
