// Package migrations holds the PostgreSQL migration pairs shipped with the binary.
package migrations

import "embed"

// Files contains each version's up and down scripts.
//
//go:embed *.sql
var Files embed.FS
