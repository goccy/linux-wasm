# linux-wasm translates the Linux kernel that unkernel builds for
# WebAssembly into Go with wasm2go, and release.yml publishes the result,
# the Go module github.com/goccy/linuxwasm2go, with build-provenance
# attestations.

# The kernel module the bundle is translated from: unkernel's uniprocessor
# build, an asset of a pithings/unkernel release, pinned by its digest
# (the release carries no attestation of its own).
UNKERNEL_REPO    ?= pithings/unkernel
UNKERNEL_RELEASE ?= v0.3.0-261207-8a09fc1
UNKERNEL_ASSET   ?= unkernel-up.wasm
UNKERNEL_SHA256  ?= 74d63419e054458a1a7934b220f74afa78958db161644be58e8f6fed4da418e9

# The functions of the guest CPU's interface (unkernel's include/kw_emu.h)
# that call through table slots a host can replace (cmd/kwslots).
KW_SLOTS := kw_run,kw_set_pgd,kw_flush_tlb_all,kw_flush_tlb_range

# The exports the host calls into the kernel: the dead-code roots, and the
# only exports that get a wrapper.
ENTRY_EXPORTS := _start,ret_from_fork,kw_resume,wasm_host_irqs

# The Go module the bundle is: module/ holds its go.mod and the files it
# has besides what wasm2go writes (bundle.go).
MODULE := github.com/goccy/linuxwasm2go

BUILD   := build
WASM    := $(BUILD)/$(UNKERNEL_ASSET)
KERNEL  := $(BUILD)/kernel.wasm
# In a directory the go command skips (its name starts with _): a Go file
# directly in build/ would be a package of this module.
SLOT_GO := $(BUILD)/_slots/kwslots.go
SLOT_LIST := $(BUILD)/kwslots.list
BUNDLE  := $(BUILD)/linuxwasm2go
RELEASE := release

# link-check links a program that uses the bundle for every target its
# assembly serves (amd64 with GOAMD64=v2, and arm64).
LINK_TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all wasm kernel bundle link-check release print-inputs FORCE

all: bundle

## wasm: download the kernel module and check its digest.
wasm: $(WASM)

$(WASM):
	mkdir -p $(BUILD)
	curl -fSL --proto '=https' --tlsv1.2 -o $@.download \
		https://github.com/$(UNKERNEL_REPO)/releases/download/$(UNKERNEL_RELEASE)/$(UNKERNEL_ASSET)
	echo "$(UNKERNEL_SHA256)  $@.download" | shasum -a 256 -c -
	mv $@.download $@

## kernel: the kernel module as it is translated: unkernel's, with the
## guest CPU's functions $(KW_SLOTS) calling through function table slots
## that a host can replace (cmd/kwslots), and $(SLOT_GO), which states
## the slots.
kernel: $(KERNEL)

$(KERNEL): $(WASM) $(SLOT_LIST) $(wildcard cmd/kwslots/*.go)
	mkdir -p $(dir $(SLOT_GO))
	go run ./cmd/kwslots -in $(WASM) -out $@ -go $(SLOT_GO) -funcs $(KW_SLOTS)

# kwslots writes $(SLOT_GO) before $(KERNEL): one missing beside the
# other was removed by hand.
$(SLOT_GO): $(KERNEL)
	@test -f $@ || { echo "$@ is missing: make $(KERNEL) again (remove it first)" >&2; exit 1; }

# $(SLOT_LIST) holds $(KW_SLOTS), rewritten only when it changes, so that
# another list makes $(KERNEL) again.
$(SLOT_LIST): FORCE
	@mkdir -p $(BUILD)
	@echo '$(KW_SLOTS)' | cmp -s - $@ || echo '$(KW_SLOTS)' > $@

FORCE:

## bundle: translate the kernel module into $(BUNDLE), a Go module: the
## translation, the initramfs and the command line the kernel module
## carries in its custom sections, the digest of the module translated,
## the slots of the guest CPU's functions, and module/. $(BUNDLE) must not exist yet: nothing
## here deletes a directory, so remove an old one yourself.
bundle: $(KERNEL) $(SLOT_GO)
	mkdir $(BUNDLE)
	go tool wasm2go -i $(KERNEL) -pkg linuxwasm2go -import $(MODULE) -out-dir $(BUNDLE) \
		-entry-exports $(ENTRY_EXPORTS) -step-budget
	go run ./cmd/wasmsection $(KERNEL) unkernel.initrd > $(BUNDLE)/initrd.cpio
	go run ./cmd/wasmsection $(KERNEL) unkernel.cmdline > $(BUNDLE)/cmdline
	shasum -a 256 $(KERNEL) | cut -d ' ' -f 1 | tr -d '\n' > $(BUNDLE)/kernel.sha256
	cp module/go.mod module/bundle.go $(SLOT_GO) $(BUNDLE)/

## link-check: link a program that uses the bundle for each of
## $(LINK_TARGETS), on the Go the bundle's go.mod declares, the oldest its
## users may have: GOTOOLCHAIN has the go command run that release, which
## it downloads when it is not the one installed. The program is written
## to a new temporary directory, left for the system to clean up.
link-check:
	@set -eu; \
	tmp=$$(mktemp -d); \
	echo "link check in $$tmp"; \
	gover=$$(awk '$$1 == "go" {print $$2}' $(BUNDLE)/go.mod); \
	export GOTOOLCHAIN=go$$gover; \
	go version; \
	printf 'module linkcheck\n\ngo %s\n\nrequire %s v0.0.0\n\nreplace %s => %s\n' \
		"$$gover" $(MODULE) $(MODULE) $(abspath $(BUNDLE)) > "$$tmp/go.mod"; \
	printf 'package main\n\nimport (\n\t"fmt"\n\n\t"%s"\n)\n\nfunc main() {\n\tfmt.Println(linuxwasm2go.KernelDigest, linuxwasm2go.Start != nil, len(linuxwasm2go.Initrd))\n}\n' \
		$(MODULE) > "$$tmp/main.go"; \
	for target in $(LINK_TARGETS); do \
		echo "==> link $$target"; \
		(cd "$$tmp" && GOOS=$${target%/*} GOARCH=$${target#*/} GOAMD64=v2 CGO_ENABLED=0 go build -o /dev/null .); \
	done

## release: stage the release assets: the bundle as a tarball, and the
## sha256 manifest of its files, which is also what release.yml attests
## (one attestation whose subjects are every file of the bundle).
## $(RELEASE) must not exist yet.
release:
	mkdir $(RELEASE)
	tar -czf $(RELEASE)/linux_wasm2go.tar.gz -C $(BUNDLE) .
	( cd $(BUNDLE) && find . -type f -print0 | LC_ALL=C sort -z | xargs -0 shasum -a 256 ) > $(RELEASE)/linux_wasm2go.sha256

## print-inputs: the inputs of the bundle, for the release notes.
print-inputs:
	@echo "- Kernel module: \`$(UNKERNEL_ASSET)\` of [$(UNKERNEL_REPO) $(UNKERNEL_RELEASE)](https://github.com/$(UNKERNEL_REPO)/releases/tag/$(UNKERNEL_RELEASE)), sha256 \`$(UNKERNEL_SHA256)\`"
	@echo "- Rewrite: \`cmd/kwslots -funcs $(KW_SLOTS)\` (each calls through a function table slot a host can replace); translated module sha256 \`$$(shasum -a 256 $(KERNEL) | cut -d ' ' -f 1)\`"
	@echo "- Translator: \`$$(go list -m -f '{{.Path}} {{.Version}}' github.com/goccy/wasm2go)\`, with \`-entry-exports $(ENTRY_EXPORTS) -step-budget\`"
	@echo "- Go: \`$$(go env GOVERSION)\`"
