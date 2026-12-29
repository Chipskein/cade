// Package homepath places cade's paths under the user's home directory. It
// imports nothing of cade: the Mage targets use it, and they have to build
// before the third-party code they prepare exists.
package homepath

import (
	pathpkg "path"
	"path/filepath"
	"strings"
)

// xdgDataDir is the XDG default, kept on Linux, FreeBSD and macOS.
const xdgDataDir = "~/.local/share/cade"

// dataDirsBySystem: Windows keeps the database and the models in
// %LOCALAPPDATA%, which is ~/AppData/Local by default (#54).
var dataDirsBySystem = map[string]string{"windows": "~/AppData/Local/cade"}

// DataDirFor is where goos keeps the database and the models, with "~"
// for the home directory; `go tool mage models` downloads there too.
//
//	homepath.DataDirFor("windows") // "~/AppData/Local/cade"
func DataDirFor(goos string) string {
	if dir, set := dataDirsBySystem[goos]; set {
		return dir
	}
	return xdgDataDir
}

// ExpandIn replaces a leading "~" of path with home. The result uses "/",
// which Windows accepts too, so paths read the same in the database on
// every system (#54).
//
//	homepath.ExpandIn("~/notes", `C:\Users\me`) // "C:/Users/me/notes" on Windows
func ExpandIn(path, home string) string {
	if path == "~" {
		return filepath.ToSlash(home)
	}
	if strings.HasPrefix(path, "~/") {
		return pathpkg.Join(filepath.ToSlash(home), path[2:])
	}
	return path
}
