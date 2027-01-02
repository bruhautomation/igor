// Package gallery is the folders beside it, for Igor's app: what can be put on a device without the internet.
package gallery

import "embed"

//go:embed index.json faces/*/* themes/*/* sounds/*/* panels/*/*
var All embed.FS
