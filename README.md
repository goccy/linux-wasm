# linux-wasm

Translates the Linux kernel that [unkernel](https://github.com/pithings/unkernel)
builds for WebAssembly into Go with [wasm2go](https://github.com/goccy/wasm2go),
and publishes the result, the Go module
[github.com/goccy/linuxwasm2go](https://github.com/goccy/linuxwasm2go), as
release assets with SLSA build-provenance attestations.

## Outputs

`make bundle` writes the module to `build/linuxwasm2go/`, and `make release`
stages the assets `.github/workflows/release.yml` publishes on a `v*` tag:

| File | What |
| --- | --- |
| `linux_wasm2go.tar.gz` | The module `github.com/goccy/linuxwasm2go`: the kernel module (as rewritten, see below) translated by wasm2go (`linuxwasm2go.go`, `alias.go`, `base/`, `p0/`…, `data.bin`), the initramfs and the command line it carries in its `unkernel.initrd` and `unkernel.cmdline` custom sections (`initrd.cpio`, `cmdline`), the SHA-256 of the module translated (`kernel.sha256`), the table slots of the guest CPU's functions (`kwslots.go`), and `go.mod` and `bundle.go` from `module/`. linuxwasm2go downloads and extracts it. |
| `linux_wasm2go.sha256` | The sha256 manifest of the tarball's files. It is also the subject list of the release's attestation, so each extracted file verifies on its own. |

Everything in `build/` and `release/` is generated; only the inputs below are
committed. Nothing here deletes a directory: `make bundle` and `make release`
need `build/linuxwasm2go/` and `release/` not to exist yet, so remove old ones
yourself (or give another directory, `make bundle BUNDLE=build/other`).

## Inputs

```
Makefile         # the kernel module (pithings/unkernel release, asset, SHA-256),
                 # the entry exports, and the steps
go.mod, go.sum   # wasm2go, pinned as a Go tool, and the Go the translation runs on
module/          # go.mod and bundle.go of the published module
cmd/wasmsection  # extracts a custom section of a WebAssembly module
cmd/kwslots      # rewrites the kernel module: guest CPU functions through table slots
```

The kernel module is `unkernel-up.wasm`, unkernel's uniprocessor build, an asset
of a pithings/unkernel release. That release carries no attestation of its own,
so the Makefile pins the module by its SHA-256 and the download is checked
against it. It is not republished here.

Before translation, `cmd/kwslots` rewrites one thing in it: the guest CPU's
functions the Makefile lists (`KW_SLOTS`: kw_run, kw_set_pgd and the TLB
flushes) each become a `call_indirect` through a new entry at the end of the
function table, which holds the function's own code, moved into a new function
appended after the module's others (no function index changes). Unchanged, the
kernel runs as before; a host can put its own function of the same type in an
entry to run that part of the guest CPU itself. `kwslots.go` states the
entries' indexes (`KWRunSlot`, `KWSetPgdSlot`, `KWFlushTLBAllSlot`,
`KWFlushTLBRangeSlot`) and the first of them (`KWSlotsStart`, the size of
the table before them), and `kernel.sha256` is the digest of the rewritten
module.

wasm2go takes the assembly of the translated code from the Go compiler, so the
Go version is an input too: the translation runs on the Go `go.mod` declares.

## Building locally

```sh
make bundle      # download and check the kernel module, rewrite it, translate it into build/linuxwasm2go
make link-check  # link a program against the bundle for linux and darwin, amd64 and arm64
make release     # stage release/linux_wasm2go.tar.gz and release/linux_wasm2go.sha256
```

CI (`.github/workflows/build.yml`) runs the same steps on pull requests and on
main and uploads the staged assets as a workflow artifact; only `release.yml`,
on a `v*` tag, attests and publishes them. Both run the link check on the Go
the bundle's `go.mod` declares, the oldest its users may have.

## Verifying a release

Each file of the bundle is a subject of the release's attestation, signed by
this repository's `release.yml`:

```sh
gh attestation verify linuxwasm2go.go \
  --repo goccy/linux-wasm \
  --signer-workflow goccy/linux-wasm/.github/workflows/release.yml
```

## License

The code of this repository is MIT licensed (`LICENSE`). The release assets are
derived from the Linux kernel and the initramfs unkernel builds, and carry
their licenses: the kernel is GPL-2.0-only; see unkernel's `THIRD-PARTY.md` for
the rest.
