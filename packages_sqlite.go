//go:build linux || freebsd || dragonfly

package main

import (
	"fmt"
	"os"

	"github.com/ncruces/go-sqlite3"
	_ "github.com/ncruces/go-sqlite3/embed"
	"github.com/tetratelabs/wazero"
)

// A single count query does not amortize compiling all of SQLite to machine code.
func init() {
	sqlite3.RuntimeConfig = wazero.NewRuntimeConfigInterpreter().WithMemoryLimitPages(512)
}

// Both RPM and pkg use a Packages table. Do not initialize SQLite at all
// on machines without this database, or create a database if it disappears.
func sqlitePackages(path, manager string) string {
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	db, err := sqlite3.OpenFlags(path, sqlite3.OPEN_READONLY)
	if err != nil {
		return ""
	}
	defer db.Close()
	stmt, _, err := db.Prepare("SELECT count(*) FROM Packages")
	if err != nil {
		return ""
	}
	defer stmt.Close()
	if !stmt.Step() {
		return ""
	}
	return fmt.Sprintf("%d %s", stmt.ColumnInt64(0), manager)
}
