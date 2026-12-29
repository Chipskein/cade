module github.com/chipskein/cade

go 1.27.1

require (
	github.com/andybalholm/brotli v1.2.6
	github.com/asg017/sqlite-vec-go-bindings v0.1.6
	github.com/chipskein/spfdtextextractor v0.1.0
	github.com/gen2brain/aac v0.2.1
	github.com/gen2brain/demux v0.1.2
	github.com/gen2brain/gav1d v0.4.1
	github.com/gen2brain/h264 v0.1.3
	github.com/gen2brain/h265 v0.3.4
	github.com/gen2brain/vpx v0.4.1
	github.com/jfreymuth/oggvorbis v1.0.6
	github.com/klauspost/compress v1.20.2
	github.com/magefile/mage v1.17.2
	github.com/mattn/go-sqlite3 v1.14.52
	github.com/pion/opus v0.2.0
	golang.org/x/image v0.46.0
	golang.org/x/sys v0.48.0
	golang.org/x/term v0.46.0
)

tool github.com/magefile/mage

// The driver with the SQLite3 Multiple Ciphers amalgamation (#111), built by
// any go tool mage target that compiles (internal/devtasks/sqlite3mc.go).
replace github.com/mattn/go-sqlite3 => ./third_party/go-sqlite3mc

// brotli without http.go, which would link net/http into cade; built by the
// same targets (internal/devtasks/brotli.go).
replace github.com/andybalholm/brotli => ./third_party/brotli
