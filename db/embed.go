package db

import "embed"

// Migrations is the ordered set of SQL files applied at startup.
//
//go:embed migrations/*.sql
var Migrations embed.FS
