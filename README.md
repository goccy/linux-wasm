# linux-wasm

Builds the Linux kernel of [unkernel](https://github.com/pithings/unkernel)
for WebAssembly from source, translates it into Go with
[wasm2go](https://github.com/goccy/wasm2go), and publishes the result, the Go
module [github.com/goccy/linuxwasm2go](https://github.com/goccy/linuxwasm2go),
as release assets with SLSA build-provenance attestations.

The kernel runs arm64 and x86-64 programs side by side: unkernel's guest CPU,
kwemu, interprets both. It is the wasm64 build (memory64 and table64), so the
memory a host gives it may pass 4 GiB: up to 64 GiB, the maximum its memory
import declares.

## Outputs

`make bundle` writes the module to `build/linuxwasm2go/`, and `make release`
stages the assets `.github/workflows/release.yml` publishes on a `v*` tag:

| File | What |
| --- | --- |
| `linux_wasm2go.tar.gz` | The module `github.com/goccy/linuxwasm2go`: the kernel module (as rewritten, see below) translated by wasm2go (`linuxwasm2go.go`, `alias.go`, `base/`, `p0/`…, `data.bin`), unkernel's base initramfs (`initrd.cpio`) and the kernel command line (`cmdline`), the SHA-256 of the module translated (`kernel.sha256`), the table slots of the guest CPU's functions (`kwslots.go`), `go.mod`, `bundle.go` and `COPYING` (the GPL-2.0 text) from `module/`, and `THIRD-PARTY.md`. linuxwasm2go downloads and extracts it. |
| `linux_wasm2go.sha256` | The sha256 manifest of the tarball's files. The release's attestation covers it, and through it each extracted file. |

The bundle is one module. The go command takes no module whose files come
to more than 500 MiB, and the translation is not far below that (about
486 MiB), so `make bundle` ends with `cmd/modulesize`, which fails when the
bundle is past the limit. (Release v0.3.0 was past it, and made each package
below the root a module of its own, tagged `base/v0.3.0`, `p0/v0.3.0`, …;
later releases have the root module only.)

Everything in `build/` and `release/` is generated; only the inputs below are
committed. Nothing here deletes a directory: `make bundle` and `make release`
need `build/linuxwasm2go/` and `release/` not to exist yet, so remove old ones
yourself (or give another directory, `make bundle BUNDLE=build/other`), and a
checkout of unkernel in `build/_unkernel/` that is not of the pinned commit
with the patches of `patches/` stops the build until you remove it.

## Inputs

```
Makefile         # the unkernel commit, the command line, the entry exports,
                 # and the steps
patches/         # changes to unkernel's source on top of that commit, if any
downloads/       # a copy of the busybox package the unkernel commit pins
THIRD-PARTY.md   # the licenses of what the bundle carries; the bundle has a copy
go.mod, go.sum   # wasm2go, pinned as a Go tool, and the Go the translation runs on
module/          # go.mod, bundle.go and COPYING (GPL-2.0) of the published module
cmd/kwslots      # rewrites the kernel module: guest CPU functions through table slots
cmd/modulesize   # verifies that the bundle fits the go command's limit for a module
.github/actions/unkernel-toolchain  # CI: unkernel's build tools and patched wasm-ld
```

The kernel is unkernel's SMP kernel (`CONFIG_SMP`: up to 16 CPUs, each an
instance of the module on one shared memory, which the host starts when the
kernel asks for it), built from the source of the
pithings/unkernel commit the Makefile pins (`UNKERNEL_COMMIT`) by unkernel's
own build. That commit is the head of unkernel's branch `x86-exp`
([pithings/unkernel#100](https://github.com/pithings/unkernel/pull/100)), which
adds the x86 CPU and is not merged yet; once it is, the pin goes back to the
commits of unkernel's releases. `make source` checks out the commit into
`build/_unkernel/` and applies `patches/` to it (below), `make vmlinux` runs
its `kernel/build.sh smp`, which builds unkernel's toolchain (a wasm-ld with unkernel's patches,
built from LLVM sources the first time, about an hour), the Linux tree with
unkernel's patches, kwemu (the guest CPU, built with atomics) and the kernel, and `make base` runs
its `guest/build.sh base` for the base initramfs, as unkernel's releases build
it (`KW_RELEASE=1`). The pins of those inputs (Linux, LLVM, busybox and the
others) are unkernel's, in its `kernel/build.sh` and its `pins.sh` files
(`guest/**/pins.sh`, and `vk/pins.sh` and `va/pins.sh` for the headers the
base's graphics drivers are built with).

One of them is not kept where unkernel fetches it from: the base initramfs's
busybox is Alpine's `busybox-static` package (`guest/base/pins.sh`), and
Alpine's CDN serves only the latest revision of a package, so the one a commit
pins is gone once Alpine rebuilds it. `downloads/` holds a copy of it, and
`make base` first runs `make downloads`, which compares the copy's sha256 with
the pin's and puts it where unkernel's build takes it instead of downloading it
(`build/_unkernel/vendor/downloads/`). A pinned commit therefore builds from
this repository and sources that stay where they are.

A fix the pinned commit does not have goes into `patches/` as a file
`NNNN-what-it-does.patch`, a diff of unkernel's tree (`git diff` or `git
format-patch` in a checkout of it). `make source` applies the files of
`patches/` in the order of their names, and fails when one does not apply, or
when a checkout already in `build/_unkernel/` is not the pinned commit with
exactly these patches. A patch carries the license of the files it changes, and
the release notes list each with its sha256. Send the change to unkernel too,
and remove the patch when the pin moves to a commit that has it. To work on
one, apply it to `build/_unkernel/` with `git apply --index`, which keeps the
toolchain built there.

To move to another unkernel commit, change `UNKERNEL_COMMIT`, remove
`build/_unkernel/`, and run `make add-download`, which fetches the package the
new commit pins into `downloads/` (while Alpine still serves it) after
comparing its sha256 with the pin's, unless `downloads/` has it already.
Commit that copy, and remove the previous one if the pin changed.

The module translated is `vmlinux`, the wasm64 kernel, not the copy that
unkernel's releases ship, which its build lowers to a 32-bit memory and table
(`vmlinux32.wasm`; such a kernel's memory cannot pass 4 GiB). `make optimize`
runs it through the same `wasm-opt -g --strip-dwarf -O2` (the Binaryen release unkernel's
build fetches and pins) that unkernel's build gives the kernel it ships, without
the lowering (on the kernel it ships, lowered and run in Node, unkernel measured
that optimisation to make it about 4% smaller and 3.5% faster), except that
the functions `cmd/kwslots` routes through table slots (`KW_SLOTS`, below) stay
functions of their own (`--no-inline`): `-O2` would inline some of them into
their callers. The kernel's memory is imported (and shared); a host
cannot give the kernel more than its maximum.

Before translation, `cmd/kwslots` rewrites two things in it. The memory's
maximum becomes 64 GiB (`KERNEL_MAX_MEMORY` of the Makefile), where unkernel's
link gives every wasm64 kernel 16 GiB (`MAX_MEMORY_WASM64` of its
`kernel/tools/fake-llvm`, whose comment calls 16 GB a usual runtime limit);
the kernel reads only the size of the memory it is given, never the maximum.
The translation (`-memory64-instance-limit`) compares each machine's memory
accesses with that machine's own size and reserves only that much address
space and a guard, so the maximum costs a smaller machine nothing. And the
guest CPU's functions the Makefile lists (`KW_SLOTS`: kw_run, kw_set_pgd and the TLB
flushes, kw_x64_run, which runs x86 user code, and kw_x64_code_written, which
the kernel calls when it has itself written to user memory) each become a
`call_indirect` through a new entry at the end of the function table (a table64: its indexes are i64), which holds the function's
own code, moved into a new function appended after the module's others (no
function index changes). Unchanged, the
kernel runs as before; a host can put its own function of the same type in an
entry to run that part of the guest CPU itself. `kwslots.go` states the
entries' indexes (`KWRunSlot`, `KWSetPgdSlot`, `KWFlushTLBAllSlot`,
`KWFlushTLBRangeSlot`, `KWX64RunSlot`, `KWX64CodeWrittenSlot`) and the first of them (`KWSlotsStart`,
the size of the table before them), and `kernel.sha256` is the digest of the rewritten
module.

wasm2go takes the assembly of the translated code from the Go compiler, so the
Go version is an input too: the translation runs on the Go `go.mod` declares.

## Building locally

unkernel's build runs on Linux (Ubuntu 24.04 is what its CI and this one use)
with the prerequisites its `setup.sh --check` lists, which `make vmlinux` runs
first: clang 22 (or 21) with the LLVM tools, Zig 0.16, Node 24.20 or newer,
cmake, ninja, gcc, flex, bison, bc, m4, python3, e2fsprogs and a few more. On
another system, build in a Linux container or virtual machine.

```sh
make bundle      # check out unkernel, build the kernel and the base initramfs, rewrite and translate the kernel into build/linuxwasm2go
make link-check  # link a program against the bundle for linux and darwin, amd64 and arm64
make release     # stage release/linux_wasm2go.tar.gz and release/linux_wasm2go.sha256
```

CI (`.github/workflows/build.yml`) runs the same steps on pull requests and on
main and uploads the staged assets as a workflow artifact, keeping unkernel's
patched wasm-ld in the Actions cache; only `release.yml`, on a `v*` tag,
attests and publishes them. It builds from source too, but takes the patched
wasm-ld (built from the same LLVM commit and patches) and Zig's build cache
from the same caches when they hold them. Both run the link check on the Go
the bundle's `go.mod` declares, the oldest its users may have.

## Verifying a release

The two assets are the subjects of the release's attestation, signed by this
repository's `release.yml`. The manifest has the sha256 of every file of the
bundle, so a verified manifest verifies the files (run in the directory they
were extracted to):

```sh
gh attestation verify linux_wasm2go.sha256 \
  --repo goccy/linux-wasm \
  --signer-workflow goccy/linux-wasm/.github/workflows/release.yml
shasum -a 256 -c linux_wasm2go.sha256
```

Up to v0.4.0 the subjects are the files of the bundle themselves.

## License

The code of this repository is MIT licensed (`LICENSE`). The release assets are
derived from the Linux kernel, kwemu and the initramfs that unkernel's sources
build, and carry their licenses; `downloads/` holds Alpine's `busybox-static`
package as Alpine publishes it. `THIRD-PARTY.md` lists them, with their
licenses and where their source is, and the bundle carries a copy of it.
