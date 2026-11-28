package web

import "io/fs"

// Assets returns the built frontend when compiled with -tags frontend.
func Assets() fs.FS { return assets }
