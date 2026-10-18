// Package assets embeds the icon library and its map.
//
// The embed directive must live in a package at or above the files it embeds,
// which is why this sits at the module root rather than next to its consumers.
package assets

import "embed"

// IconMapJSON is the canonical capability -> provider icon/name mapping.
//
//go:embed icon_map.json
var IconMapJSON []byte

// IconsFS holds the provider icon sets. Files beginning with "." are skipped by
// go:embed, so .DS_Store and friends never make it into the binary.
//
//go:embed icons
var IconsFS embed.FS

// Servable returns the subtree to expose over HTTP at /icons/.
func Servable() embed.FS { return IconsFS }
