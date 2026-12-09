package linuxwasm2go

import _ "embed"

// Initrd is the base initramfs the kernel bundle carries (an
// uncompressed cpio archive).
//
//go:embed initrd.cpio
var Initrd []byte

// Cmdline is the kernel command line the bundle was built with.
//
//go:embed cmdline
var Cmdline string

// KernelDigest is the SHA-256, in hexadecimal, of the kernel
// WebAssembly module this package was generated from. The layout of a
// running kernel's memory belongs to that module alone, so a saved
// memory can only be resumed by a package with the same digest.
//
//go:embed kernel.sha256
var KernelDigest string
