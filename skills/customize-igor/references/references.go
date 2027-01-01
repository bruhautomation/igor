// Package references is the pages beside it, for Igor's app, which hands them to an assistant that manages it. So
// there is one text about how a face is written, for every agent.
package references

import "embed"

//go:embed faces.md themes.md sounds.md
var All embed.FS
