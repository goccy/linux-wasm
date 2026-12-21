package main

import (
	"os"
	"path/filepath"
	"testing"
)

// TestRunSumsAModulesFiles pins what the size counts: the files a module
// zip holds, not those the go command leaves out of it (a nested module).
func TestRunSumsAModulesFiles(t *testing.T) {
	dir := t.TempDir()
	write := func(rel, data string) {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/m\n\ngo 1.25\n")
	write("m.go", "package m\n")
	write("p0/p0.go", "package p0\n")
	write("nested/go.mod", "module example.com/m/nested\n")
	write("nested/n.go", "package nested\n")
	got, err := run(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := int64(len("module example.com/m\n\ngo 1.25\n") + len("package m\n") + len("package p0\n"))
	if got != want {
		t.Errorf("size %d, want %d", got, want)
	}
}

// TestRunRefusesAModuleTooLarge pins the error for a module past the size
// the go command takes.
func TestRunRefusesAModuleTooLarge(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "big.bin"))
	if err != nil {
		t.Fatal(err)
	}
	// A sparse file of 500 MiB: with go.mod, past the limit.
	if err := f.Truncate(500 << 20); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := run(dir); err == nil {
		t.Error("no error for a module of more than 500 MiB")
	}
}
