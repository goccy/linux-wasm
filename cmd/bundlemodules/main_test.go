package main

import (
	"os"
	"path/filepath"
	"testing"
)

// write writes files, by their path below dir.
func write(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Each package below the root becomes a module, and every module requires
// every other one at the version, whatever it imports: a package that
// imports nothing (base) requires the others too, and a package of one
// platform only (arm, whose one file is for arm64) is a module as well.
// A bundle split already is refused.
func TestRunMakesAModuleOfEachPackage(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, map[string]string{
		"go.mod":           "module example.com/bundle\n\ngo 1.25\n",
		"COPYING":          "the license\n",
		"root.go":          "package bundle\n\nimport _ \"example.com/bundle/p0\"\n",
		"base/base.go":     "package base\n",
		"p0/p0.go":         "package p0\n\nimport _ \"example.com/bundle/base\"\n",
		"arm/arm_arm64.go": "//go:build arm64\n\npackage arm\n",
	})
	if err := run(dir, "v1.2.3"); err != nil {
		t.Fatal(err)
	}
	all := func(except string) string {
		s := "\nrequire (\n"
		for _, m := range []string{"example.com/bundle", "example.com/bundle/arm", "example.com/bundle/base", "example.com/bundle/p0"} {
			if m != except {
				s += "\t" + m + " v1.2.3\n"
			}
		}
		return s + ")\n"
	}
	for name, want := range map[string]string{
		"go.mod":      "module example.com/bundle\n\ngo 1.25\n" + all("example.com/bundle"),
		"arm/go.mod":  "module example.com/bundle/arm\n\ngo 1.25\n" + all("example.com/bundle/arm"),
		"base/go.mod": "module example.com/bundle/base\n\ngo 1.25\n" + all("example.com/bundle/base"),
		"p0/go.mod":   "module example.com/bundle/p0\n\ngo 1.25\n" + all("example.com/bundle/p0"),
	} {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s:\n%s\nwant:\n%s", name, got, want)
		}
	}
	for _, name := range []string{"arm/COPYING", "base/COPYING", "p0/COPYING"} {
		if got, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(got) != "the license\n" {
			t.Errorf("%s: %q, %v; want the root's COPYING", name, got, err)
		}
	}
	if err := run(dir, "v1.2.3"); err == nil {
		t.Error("run split a bundle split already")
	}
}

// A version that is not a canonical semantic version, which a tag must be,
// is refused before anything is written.
func TestRunRefusesAVersionThatIsNoTag(t *testing.T) {
	for _, v := range []string{"v0.3", "vtest", "0.3.0", ""} {
		dir := t.TempDir()
		write(t, dir, map[string]string{
			"go.mod":       "module example.com/bundle\n\ngo 1.25\n",
			"COPYING":      "the license\n",
			"root.go":      "package bundle\n",
			"base/base.go": "package base\n",
		})
		if err := run(dir, v); err == nil {
			t.Errorf("run accepted the version %q", v)
		}
		if _, err := os.Stat(filepath.Join(dir, "base", "go.mod")); err == nil {
			t.Errorf("run wrote base/go.mod for the version %q", v)
		}
	}
}
