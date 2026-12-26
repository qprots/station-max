//go:build !bundle

package main

import "io/fs"

// bundle is nil in a plain build: everything is built from the repository.
func bundle() fs.FS { return nil }
