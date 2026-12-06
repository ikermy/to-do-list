package sqlite

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

// DB holds the split connection pools. SQLite allows a single writer at a time
// in WAL mode; serializing writes through a 1-connection writer pool eliminates
// SQLITE_BUSY under load, while a wider reader pool serves concurrent reads.
type DB struct {
	Writer *sql.DB
	Reader *sql.DB
}

// Open creates the writer and reader pools for the database at path.
func Open(path string, readPoolSize int) (*DB, error) {
	if readPoolSize < 1 {
		readPoolSize = 1
	}
	if err := ensureDir(path); err != nil {
		return nil, err
	}

	dsn := buildDSN(path)

	writer, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open writer: %w", err)
	}
	writer.SetMaxOpenConns(1)
	writer.SetMaxIdleConns(1)

	reader, err := sql.Open("sqlite", dsn)
	if err != nil {
		_ = writer.Close()
		return nil, fmt.Errorf("open reader: %w", err)
	}
	reader.SetMaxOpenConns(readPoolSize)
	reader.SetMaxIdleConns(readPoolSize)

	return &DB{Writer: writer, Reader: reader}, nil
}

// Close shuts down both pools.
func (d *DB) Close() error {
	var firstErr error
	if err := d.Reader.Close(); err != nil {
		firstErr = err
	}
	if err := d.Writer.Close(); err != nil && firstErr == nil {
		firstErr = err
	}
	return firstErr
}

func buildDSN(path string) string {
	pragmas := strings.Join([]string{
		"_pragma=busy_timeout(5000)",
		"_pragma=journal_mode(WAL)",
		"_pragma=synchronous(NORMAL)",
		"_pragma=foreign_keys(ON)",
	}, "&")

	if path == ":memory:" || strings.HasPrefix(path, "file::memory:") {
		return path + "?cache=shared&" + pragmas
	}
	return "file:" + filepath.ToSlash(path) + "?" + pragmas
}

func ensureDir(path string) error {
	if path == ":memory:" || strings.HasPrefix(path, "file::memory:") {
		return nil
	}
	dir := filepath.Dir(path)
	if dir == "" || dir == "." {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create db dir %q: %w", dir, err)
	}
	return nil
}
