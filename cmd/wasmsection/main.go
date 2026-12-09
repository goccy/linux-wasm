// Command wasmsection writes the payload of one custom section of a
// WebAssembly module to standard output.
//
//	wasmsection kernel.wasm unkernel.initrd > initrd.cpio
package main

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
)

const customSectionID = 0

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "usage: wasmsection <module.wasm> <custom-section-name>")
		os.Exit(2)
	}
	if err := run(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "wasmsection:", err)
		os.Exit(1)
	}
}

func run(path, name string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReader(f)

	var header [8]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return fmt.Errorf("read header: %w", err)
	}
	if string(header[:4]) != "\x00asm" {
		return errors.New("not a WebAssembly module")
	}
	for {
		id, err := r.ReadByte()
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("custom section %q not found", name)
		}
		if err != nil {
			return err
		}
		size, err := binary.ReadUvarint(r)
		if err != nil {
			return fmt.Errorf("read section size: %w", err)
		}
		if id != customSectionID {
			if _, err := io.CopyN(io.Discard, r, int64(size)); err != nil {
				return fmt.Errorf("skip section %d: %w", id, err)
			}
			continue
		}
		body := bufio.NewReader(io.LimitReader(r, int64(size)))
		nameLen, err := binary.ReadUvarint(body)
		if err != nil {
			return fmt.Errorf("read custom section name length: %w", err)
		}
		sectionName := make([]byte, nameLen)
		if _, err := io.ReadFull(body, sectionName); err != nil {
			return fmt.Errorf("read custom section name: %w", err)
		}
		if string(sectionName) != name {
			if _, err := io.Copy(io.Discard, body); err != nil {
				return err
			}
			continue
		}
		_, err = io.Copy(os.Stdout, body)
		return err
	}
}
