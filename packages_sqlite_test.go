package main

import (
	"encoding/binary"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSQLiteTableCountMalformed(t *testing.T) {
	dir := t.TempDir()
	if got := sqlitePackages(filepath.Join(dir, "missing.sqlite"), "rpm"); got != "" {
		t.Fatalf("missing file returned %q", got)
	}
	badMagic := filepath.Join(dir, "bad.sqlite")
	if err := os.WriteFile(badMagic, make([]byte, 4096), 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := sqliteTableCount(badMagic, "Packages"); ok {
		t.Fatal("accepted file with invalid header")
	}

	// Valid header with cyclic interior table page on page 1 must not loop forever.
	cyclic := make([]byte, 4096)
	copy(cyclic[:16], "SQLite format 3\x00")
	binary.BigEndian.PutUint16(cyclic[16:18], 4096)
	cyclic[100] = 0x05 // interior table page
	binary.BigEndian.PutUint16(cyclic[103:105], 0)
	binary.BigEndian.PutUint32(cyclic[108:112], 1) // self-loop right child
	cycPath := filepath.Join(dir, "cyclic.sqlite")
	if err := os.WriteFile(cycPath, cyclic, 0600); err != nil {
		t.Fatal(err)
	}
	if _, ok := sqliteTableCount(cycPath, "Packages"); ok {
		t.Fatal("accepted cyclic database")
	}
}

func TestSQLiteVarintAndSerialTypes(t *testing.T) {
	if v, n := readSQLiteVarint([]byte{0x05}); v != 5 || n != 1 {
		t.Fatalf("1-byte varint: %d, %d", v, n)
	}
	if v, n := readSQLiteVarint([]byte{0x81, 0x00}); v != 128 || n != 2 {
		t.Fatalf("2-byte varint: %d, %d", v, n)
	}
	if v, n := readSQLiteVarint([]byte{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff}); v != ^uint64(0) || n != 9 {
		t.Fatalf("9-byte varint: %x, %d", v, n)
	}
	if _, ok := serialTypeSize(^uint64(0)); ok {
		t.Fatal("accepted overflowing serial type")
	}
	if v, ok := decodeSQLiteInt(8, nil); !ok || v != 0 {
		t.Fatalf("serial 8: %d, %v", v, ok)
	}
	if v, ok := decodeSQLiteInt(9, nil); !ok || v != 1 {
		t.Fatalf("serial 9: %d, %v", v, ok)
	}
	if v, ok := decodeSQLiteInt(1, []byte{0xfe}); !ok || v != -2 {
		t.Fatalf("signed int8: %d, %v", v, ok)
	}
}

func TestSQLiteRealDatabasesAndWAL(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available for real SQLite fixture generation")
	}
	dir := t.TempDir()
	script := `
import sqlite3, sys, os

root = sys.argv[1]

# 1. Standard DELETE mode with multiple tables, indexes, and 1500 rows (multi-level B-tree).
p1 = os.path.join(root, "rpm.sqlite")
con = sqlite3.connect(p1)
con.execute("CREATE TABLE Other (id INTEGER PRIMARY KEY, val TEXT)")
con.execute("CREATE TABLE Packages (id INTEGER PRIMARY KEY, name TEXT, summary TEXT)")
con.execute("CREATE INDEX idx_pkg_name ON Packages(name)")
con.executemany("INSERT INTO Other(val) VALUES (?)", [("x",)] * 50)
con.executemany("INSERT INTO Packages(name, summary) VALUES (?, ?)",
                [(f"pkg-{i}", "summary " * 10) for i in range(1500)])
con.commit()
con.close()

# 2. Small 512-byte page size with many tables (multi-level sqlite_schema + overflow SQL).
p2 = os.path.join(root, "smallpage.sqlite")
con = sqlite3.connect(p2)
con.execute("PRAGMA page_size = 512")
for i in range(20):
    pad = ", ".join(f"col_{j} TEXT" for j in range(15))
    con.execute(f"CREATE TABLE t_{i} (id INTEGER PRIMARY KEY, {pad})")
con.execute("CREATE TABLE Packages (id INTEGER PRIMARY KEY, name TEXT)")
con.executemany("INSERT INTO Packages(name) VALUES (?)", [(f"p{i}",) for i in range(37)])
con.commit()
con.close()

# 3. WAL mode with uncheckpointed committed rows in -wal (like FreeBSD /var/db/pkg/local.sqlite).
wal_dir = os.path.join(root, "wal")
os.makedirs(wal_dir)
p3 = os.path.join(wal_dir, "local.sqlite")
con = sqlite3.connect(p3)
con.execute("PRAGMA journal_mode = WAL")
con.execute("PRAGMA wal_autocheckpoint = 0")
con.execute("CREATE TABLE Packages (id INTEGER PRIMARY KEY, name TEXT)")
con.executemany("INSERT INTO Packages(name) VALUES (?)", [(f"base-{i}",) for i in range(10)])
con.commit()
con.execute("PRAGMA wal_checkpoint(TRUNCATE)")
# Now add 17 more rows that remain ONLY in the -wal file!
con.executemany("INSERT INTO Packages(name) VALUES (?)", [(f"wal-{i}",) for i in range(17)])
con.commit()
# Keep wal file on disk by copying both before close checkpoints it.
import shutil
shutil.copy2(p3, os.path.join(wal_dir, "snap.sqlite"))
shutil.copy2(p3 + "-wal", os.path.join(wal_dir, "snap.sqlite-wal"))
con.close()

# 4. Empty Packages table.
p4 = os.path.join(root, "empty.sqlite")
con = sqlite3.connect(p4)
con.execute("CREATE TABLE Packages (id INTEGER PRIMARY KEY)")
con.commit()
con.close()
`
	cmd := exec.Command(py, "-c", script, dir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("python3 fixture failed: %v\n%s", err, out)
	}

	if got := sqlitePackages(filepath.Join(dir, "rpm.sqlite"), "rpm"); got != "1500 rpm" {
		t.Fatalf("rpm.sqlite: got %q, want %q", got, "1500 rpm")
	}
	if got := sqlitePackages(filepath.Join(dir, "smallpage.sqlite"), "pkg"); got != "37 pkg" {
		t.Fatalf("smallpage.sqlite: got %q, want %q", got, "37 pkg")
	}
	if got := sqlitePackages(filepath.Join(dir, "empty.sqlite"), "rpm"); got != "0 rpm" {
		t.Fatalf("empty.sqlite: got %q, want %q", got, "0 rpm")
	}

	// Make the WAL directory read-only (0555) to verify non-root read-only WAL access.
	walDir := filepath.Join(dir, "wal")
	walSnap := filepath.Join(walDir, "snap.sqlite")
	if err := os.Chmod(walDir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(walDir, 0755) })
	if got := sqlitePackages(walSnap, "pkg"); got != "27 pkg" {
		t.Fatalf("WAL snap.sqlite in read-only dir: got %q, want %q", got, "27 pkg")
	}

	// Appending garbage/uncommitted bytes to the WAL must leave committed count intact.
	if err := os.Chmod(walDir, 0755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(walSnap+"-wal", os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write(make([]byte, 4096+24)); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	_ = f.Close()
	if got := sqlitePackages(walSnap, "pkg"); got != "27 pkg" {
		t.Fatalf("WAL with trailing uncommitted frame: got %q, want %q", got, "27 pkg")
	}
}
