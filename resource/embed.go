package resource

import "embed"

// Files embeds all resource files (templates, static assets, and the single
// install.sql) so they are always shipped inside the binary.
//
//go:embed template public sql
var Files embed.FS
