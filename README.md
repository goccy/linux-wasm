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
| `linux_wasm2go.tar.gz` | The module `github.com/goccy/linuxwasm2go`: the kernel module translated by wasm2go (`linuxwasm2go.go`, `alias.go`, `base/`, `p0/`…, `data.bin`), the initramfs and the command line it carries in its `unkernel.initrd` and `unkernel.cmdline` custom sections (`initrd.cpio`, `cmdline`), its SHA-256 (`kernel.sha256`), and `go.mod` and `bundle.go` from `module/`. linuxwasm2go downloads and extracts it. |
| `linux_wasm2go.sha256` | The sha256 manifest of the tarball's files. It is also the subject list of the release's attestation, so each extracted file verifies on its own. |

Everything in `build/` and `release/` is regenerated; only the inputs below are
committed.

## Inputs

```
Makefile         # the kernel module (pithings/unkernel release, asset, SHA-256),
                 # the entry exports, and the steps
go.mod, go.sum   # wasm2go, pinned as a Go tool, and the Go the translation runs on
module/          # go.mod and bundle.go of the published module
cmd/wasmsection  # extracts a custom section of a WebAssembly module
```

The kernel module is `unkernel-up.wasm`, unkernel's uniprocessor build, an asset
of a pithings/unkernel release. That release carries no attestation of its own,
so the Makefile pins the module by its SHA-256 and the download is checked
against it. It is not republished here.

wasm2go takes the assembly of the translated code from the Go compiler, so the
Go version is an input too: the translation runs on the Go `go.mod` declares.

## Building locally

```sh
make bundle      # download and check the kernel module, translate it into build/linuxwasm2go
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
