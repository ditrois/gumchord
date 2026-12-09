package resources

import (
	"embed"
	"io/fs"
)

//go:embed views
var files embed.FS

//go:embed tunings.json
var TuningsJSON []byte

var Views, _ = fs.Sub(files, "views")
