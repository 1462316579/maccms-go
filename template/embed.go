package fronttpl

import "embed"

// Files embeds built-in frontend templates so the binary can run without an
// external template directory.
//
//go:embed mxpro mxtheme
var Files embed.FS
