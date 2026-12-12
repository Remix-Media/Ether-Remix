// Package ttsbundle embeds the optional worker, never starts it at import time.
package ttsbundle

import "embed"

// Files contains only the audited worker sources and the voice download manifest.
//
//go:embed *.py requirements.txt models.json
var Files embed.FS
