// Command bundlemodules makes each package of the bundle below its root a
// Go module of its own, so that no module is larger than the go command
// takes: it refuses a module whose files come to more than 500 MiB
// (golang.org/x/mod/zip's MaxZipFile), and the translated kernel is
// larger than that, in packages of about 100 MiB each.
//
//	bundlemodules -dir build/linuxwasm2go -version v0.3.0
//
// Each package's directory gets a go.mod whose module path is the
// package's import path, so no import path changes. Every module of the
// bundle, the root one too, requires every other one at -version. The
// packages do not only import one another: wasm2go's translation calls
// across them through go:linkname, which the linker resolves and no
// import states, so a module of one release linked with another of
// another release would call functions that are not the ones it was
// translated with. Requiring all of them at one version keeps them
// together: the version the go command selects for one is the version it
// selects for all. The modules of one release are tagged together: the
// root one with the version, each other one with its directory and the
// version (p0/v0.3.0), so -version must be a canonical semantic version.
//
// The root's COPYING, the license of what the bundle carries, is copied
// into each module: a module is published on its own, without the files of
// the root.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/mod/semver"
)

// targets are the platforms whose packages are listed: a package whose
// files all have a build constraint is a package on some of them only.
var targets = []struct{ goos, goarch, goamd64 string }{
	{"linux", "amd64", "v2"},
	{"linux", "amd64", "v1"},
	{"linux", "arm64", ""},
	{"linux", "386", ""},
}

func main() {
	dir := flag.String("dir", "", "the bundle, a Go module")
	version := flag.String("version", "", "the version the modules require one another at")
	flag.Parse()
	if *dir == "" || *version == "" {
		flag.Usage()
		os.Exit(2)
	}
	if err := run(*dir, *version); err != nil {
		fmt.Fprintln(os.Stderr, "bundlemodules:", err)
		os.Exit(1)
	}
}

// pkg is what bundlemodules reads of a package from go list -json.
type pkg struct {
	ImportPath string
	Dir        string
	Module     *struct {
		Path      string
		GoVersion string
	}
}

func run(dir, version string) error {
	if !semver.IsValid(version) || semver.Canonical(version) != version {
		return fmt.Errorf("-version %q is not a canonical semantic version (v0.3.0)", version)
	}
	license, err := os.ReadFile(filepath.Join(dir, "COPYING"))
	if err != nil {
		return err
	}
	pkgs := map[string]*pkg{}
	var module, goVersion string
	for _, t := range targets {
		listed, err := list(dir, t.goos, t.goarch, t.goamd64)
		if err != nil {
			return fmt.Errorf("%s/%s: %w", t.goos, t.goarch, err)
		}
		for _, p := range listed {
			if p.Module == nil {
				return fmt.Errorf("package %s is in no module", p.ImportPath)
			}
			module, goVersion = p.Module.Path, p.Module.GoVersion
			pkgs[p.ImportPath] = p
		}
	}
	if _, ok := pkgs[module]; !ok {
		return fmt.Errorf("the bundle has no package at its root, %s", module)
	}
	for path, p := range pkgs {
		var reqs []string
		for other := range pkgs {
			if other != path {
				reqs = append(reqs, other)
			}
		}
		slices.Sort(reqs)
		goMod := filepath.Join(p.Dir, "go.mod")
		var b []byte
		if path == module {
			// The root go.mod is the bundle's own: the requirements are
			// added to it.
			root, err := os.ReadFile(goMod)
			if err != nil {
				return err
			}
			if bytes.Contains(root, []byte("\nrequire")) {
				return errors.New("the root go.mod already has requirements")
			}
			b = root
		} else {
			if _, err := os.Stat(goMod); err == nil {
				return fmt.Errorf("%s exists", goMod)
			}
			b = fmt.Appendf(nil, "module %s\n\ngo %s\n", path, goVersion)
			if err := os.WriteFile(filepath.Join(p.Dir, "COPYING"), license, 0o644); err != nil {
				return err
			}
		}
		if err := os.WriteFile(goMod, appendRequire(b, reqs, version), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// appendRequire appends to b, a go.mod, a require block of reqs at version.
func appendRequire(b []byte, reqs []string, version string) []byte {
	if len(reqs) == 0 {
		return b
	}
	if !bytes.HasSuffix(b, []byte("\n")) {
		b = append(b, '\n')
	}
	b = append(b, "\nrequire (\n"...)
	for _, r := range reqs {
		b = fmt.Appendf(b, "\t%s %s\n", r, version)
	}
	return append(b, ")\n"...)
}

// list is go list -json of the bundle's packages for one platform.
func list(dir, goos, goarch, goamd64 string) ([]*pkg, error) {
	cmd := exec.Command("go", "list", "-json=ImportPath,Dir,Module", "./...")
	cmd.Dir = dir
	env := append(os.Environ(), "GOWORK=off", "GOFLAGS=", "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch)
	if goamd64 != "" {
		env = append(env, "GOAMD64="+goamd64)
	}
	cmd.Env = env
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, stderr.String())
	}
	var pkgs []*pkg
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, err
		}
		pkgs = append(pkgs, &p)
	}
}
