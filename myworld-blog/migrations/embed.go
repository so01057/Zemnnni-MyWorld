// Package migrations embeds the goose SQL files into the binary, so the image needs no
// separate migration step: the server applies them at startup.
package migrations

import "embed"

//go:embed *.sql
var FS embed.FS
