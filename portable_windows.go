package main

import (
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// portableDir is the folder beside Tapescript.exe that makes a copy
// portable, as Kettle's and Fumi's do: with it, the settings, models,
// queue, history, cache and logs are kept there, and the folder can move to
// another machine with the program. Updates leave it alone, as no version
// installed it.
const portableDir = "data"

// usePortableData keeps Tapescript's files in the data folder beside the
// executable, when there is one, rather than in the user's profile, and
// says whether it does.
func usePortableData() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return false
	}
	dir := filepath.Join(filepath.Dir(exe), portableDir)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return false
	}
	mygo.App.SetPath(mygo.PathUserData, dir)
	mygo.App.SetPath(mygo.PathCache, filepath.Join(dir, "cache"))
	mygo.App.SetPath(mygo.PathLogs, filepath.Join(dir, "logs"))
	return true
}
