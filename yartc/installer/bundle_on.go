//go:build bundle

package main

import (
	"embed"
	"io/fs"
)

// The directory is filled by "go tool mage -d installer build".
//
//go:embed bundle
var bundleFiles embed.FS

func bundle() fs.FS {
	files, err := fs.Sub(bundleFiles, "bundle")
	if err != nil {
		panic(err)
	}
	return files
}
