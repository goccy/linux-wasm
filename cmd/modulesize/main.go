// Command modulesize reports whether a directory can be published as one Go
// module: it applies the rules the go command applies to a module's files
// (golang.org/x/mod/zip.CheckDir), of which the one the bundle is close to
// is the size, at most 500 MiB for a module's files together. It prints
// the size and exits with an error when the directory breaks a rule.
package main

import (
	"flag"
	"fmt"
	"os"

	"golang.org/x/mod/zip"
)

func main() {
	dir := flag.String("dir", "", "the module's directory")
	flag.Parse()
	size, err := run(*dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "modulesize:", err)
		os.Exit(1)
	}
	fmt.Printf("%s: %d bytes (%.1f MiB of the %d MiB a module may hold)\n", *dir, size, float64(size)/(1<<20), zip.MaxZipFile>>20)
}

// run returns the size of the files of the module in dir that a module zip
// holds, and an error when the go command would refuse the module.
func run(dir string) (int64, error) {
	if dir == "" {
		return 0, fmt.Errorf("-dir is required")
	}
	files, err := zip.CheckDir(dir)
	if err != nil {
		return 0, err
	}
	var size int64
	for _, name := range files.Valid {
		// CheckDir names the files by their paths, dir included.
		info, err := os.Lstat(name)
		if err != nil {
			return 0, err
		}
		size += info.Size()
	}
	if err := files.Err(); err != nil {
		return size, err
	}
	return size, nil
}
