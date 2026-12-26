# linux-wasm builds the Linux kernel of unkernel for WebAssembly from
# source, translates it into Go with wasm2go, and release.yml publishes the
# result, the Go module github.com/goccy/linuxwasm2go, with
# build-provenance attestations.

# The kernel is unkernel's SMP kernel (CONFIG_SMP, kw_defconfig with
# kw_smp.config: up to 16 CPUs, each an instance of the module on one shared
# memory, which the host starts when the kernel asks), built from the source
# of one pithings/unkernel commit with unkernel's own build
# (kernel/build.sh): vmlinux, the wasm64 module (memory64 and table64), not
# the copy lowered to a 32-bit memory that unkernel's releases ship, so the
# kernel's memory may pass 4 GiB: up to the maximum its memory import
# declares. The commit is the head of unkernel's branch x86-exp
# (https://github.com/pithings/unkernel/pull/100, not merged yet), whose
# kernel runs x86-64 programs beside arm64 ones (CONFIG_WASM_X86). It is not
# on unkernel's main and in none of its releases.
UNKERNEL_REPO   ?= https://github.com/pithings/unkernel.git
UNKERNEL_COMMIT ?= 09fd645d9a10afe87959ec5db07e6f04ccc18aac

# Changes to unkernel's source that $(UNKERNEL_COMMIT) does not have, applied
# to its checkout in the order of their names (make source). There may be
# none.
UNKERNEL_PATCHES := $(sort $(wildcard patches/*.patch))

# Variables unkernel's scripts read that would build another kernel or
# initramfs than the one stated here (another source, compiler, build
# stamp or configuration), or put them where this Makefile does not look:
# kept out of their environment. So is MAKEFLAGS, through which a
# variable given on this make's command line would override the Linux
# build's own (UNKERNEL_ENV); such a variable still reaches the scripts
# as an ordinary environment variable, as the shell's do.
unexport KW_BUILD KSRC KOUT KOUT_SMP KW_BASE_OUT KW_DISTRO_OUT KWEMU KWEMU_SMP KWEMU_JIT KWEMU_STATS KW_VK KW_VA KW_RELEASE KW_SMP WASM_OPT ZIG LINUX_REPO KBUILD_BUILD_USER KBUILD_BUILD_HOST KBUILD_BUILD_VERSION KBUILD_BUILD_TIMESTAMP
UNKERNEL_ENV := env -u MAKEFLAGS -u MFLAGS -u MAKELEVEL -u MAKEOVERRIDES

# The maximum of the kernel's memory, in bytes: the most RAM a host may give
# a machine. unkernel's link gives every wasm64 kernel 16 GiB
# (kernel/tools/fake-llvm, MAX_MEMORY_WASM64; "a usual runtime limit");
# cmd/kwslots sets this one instead, which the kernel takes as it takes
# that (it reads only the size it is given, memory.size). A machine
# reserves only its own memory and a guard (-memory64-instance-limit), so
# a higher maximum costs a smaller machine nothing.
KERNEL_MAX_MEMORY := 68719476736

# The kernel command line the bundle states (unkernel's kernel/build.sh
# gives its bundle the same).
CMDLINE := console=hvc0 rdinit=/init

# The functions of the guest CPU's interface (unkernel's include/kw_emu.h)
# that call through table slots a host can replace (cmd/kwslots): kw_run
# runs arm64 user code and kw_x64_run x86 user code; the page tables and TLB
# flushes are of both; and the kernel calls kw_x64_code_written when it has
# itself written to user memory, which may hold x86 code kwemu has decoded.
KW_SLOTS := kw_run,kw_set_pgd,kw_flush_tlb_all,kw_flush_tlb_range,kw_x64_run,kw_x64_code_written

# The wasm-opt options of $(OPTIMIZED): each function of $(KW_SLOTS) is kept
# a function of its own, since cmd/kwslots finds it by its name, and -O2
# inlines one into its callers where it sees fit.
comma := ,
OPTIMIZE_FLAGS := -g --strip-dwarf $(addprefix --no-inline=,$(subst $(comma), ,$(KW_SLOTS))) -O2

# The exports the host calls into the kernel: the dead-code roots, and the
# only exports that get a wrapper. kw_secondary_entry and
# kw_secondary_resume start a CPU other than the first on its idle task (at
# boot, and after a restore), and __wasm_init_memory_flag is the word whose
# address the host gives the kernel (wasm_init_flag).
ENTRY_EXPORTS := _start,ret_from_fork,kw_resume,wasm_host_irqs,kw_secondary_entry,kw_secondary_resume,__wasm_init_memory_flag

# The Go module the bundle is: module/ holds its go.mod and the files it
# has besides what wasm2go writes (bundle.go). The go command takes no
# module larger than 500 MiB, which make bundle verifies (cmd/modulesize).
MODULE := github.com/goccy/linuxwasm2go

BUILD   := build
# The unkernel checkout. unkernel's build keeps its toolchain and outputs
# in the checkout's vendor/ directory. The checkout is inside this module,
# so its directory's name starts with _, which the go command skips.
UNKERNEL  := $(BUILD)/_unkernel
VMLINUX   := $(UNKERNEL)/vendor/build/kernel-smp/vmlinux
# The Binaryen wasm-opt unkernel's build pins and fetches (kernel/build.sh
# binaryen) to lower its kernel.
BINARYEN_WASM_OPT := $(UNKERNEL)/vendor/toolchain/binaryen/bin/wasm-opt
# vmlinux optimised as unkernel optimises the kernel it ships, without the
# lowering to a 32-bit memory.
OPTIMIZED := $(BUILD)/vmlinux-O2.wasm
# The base initramfs, built as unkernel's releases build it (KW_RELEASE=1:
# without the test programs).
BASE_CPIO := $(UNKERNEL)/vendor/build/initramfs/base.cpio
# The base initramfs's busybox is Alpine's busybox-static package, which
# unkernel pins (guest/base/pins.sh) and fetches from Alpine's CDN. That
# CDN serves only the latest revision of a package, so a pinned revision
# is gone from it once Alpine rebuilds the package, and the commit no longer
# builds. $(DOWNLOADS) keeps a copy of the package the commit pins, which
# `make downloads` puts where unkernel's build looks before it downloads
# (vendor/downloads: its fetch_verified takes a file there whose sha256 is
# the pin's).
DOWNLOADS   := downloads
BASE_PINS   := $(UNKERNEL)/guest/base/pins.sh
UNKERNEL_DL := $(UNKERNEL)/vendor/downloads
KERNEL    := $(BUILD)/kernel.wasm
# In a directory the go command skips (its name starts with _): a Go file
# directly in build/ would be a package of this module.
SLOT_GO := $(BUILD)/_slots/kwslots.go
KWSLOTS_ARGS := $(BUILD)/kwslots.args
OPTIMIZE_ARGS := $(BUILD)/optimize.args
BUNDLE  := $(BUILD)/linuxwasm2go
RELEASE := release

# link-check links a program that uses the bundle for every target its
# assembly serves (amd64 at Go's default GOAMD64, and arm64).
LINK_TARGETS := linux/amd64 linux/arm64 darwin/amd64 darwin/arm64

.PHONY: all source vmlinux binaryen optimize downloads add-download base kernel bundle link-check release print-inputs FORCE

all: bundle

## source: check out unkernel at $(UNKERNEL_COMMIT) into $(UNKERNEL) (that
## commit only, shallow) and apply $(UNKERNEL_PATCHES) to its files and
## index, or check that the checkout there is of that commit with exactly
## these patches: its index is the tree the patches make of the commit, its
## files are the index's, and it has no others but those unkernel's
## .gitignore names (its build's outputs). The checkout is made in $(UNKERNEL).tmp and
## renamed when it is complete. Nothing here deletes a directory: to build
## another commit or other patches, or after a checkout that failed, remove
## the directory yourself.
source:
	@set -eu; \
	if [ ! -e $(UNKERNEL) ]; then \
		if [ -e $(UNKERNEL).tmp ]; then \
			echo "$(UNKERNEL).tmp is left from a checkout that did not finish: remove it" >&2; \
			exit 1; \
		fi; \
		git init -q $(UNKERNEL).tmp; \
		git -C $(UNKERNEL).tmp remote add origin $(UNKERNEL_REPO); \
		git -C $(UNKERNEL).tmp fetch -q --depth 1 origin $(UNKERNEL_COMMIT); \
		git -C $(UNKERNEL).tmp -c advice.detachedHead=false checkout -q --detach FETCH_HEAD; \
		for patch in $(abspath $(UNKERNEL_PATCHES)); do \
			git -C $(UNKERNEL).tmp apply --index --whitespace=nowarn "$$patch"; \
		done; \
		mv $(UNKERNEL).tmp $(UNKERNEL); \
	fi; \
	head=$$(git -C $(UNKERNEL) rev-parse HEAD); \
	if [ "$$head" != $(UNKERNEL_COMMIT) ]; then \
		echo "$(UNKERNEL) is a checkout of $$head, not of $(UNKERNEL_COMMIT)" >&2; \
		exit 1; \
	fi; \
	mkdir -p $(BUILD); \
	index=$(abspath $(BUILD))/unkernel.index; \
	GIT_INDEX_FILE=$$index git -C $(UNKERNEL) read-tree HEAD; \
	for patch in $(abspath $(UNKERNEL_PATCHES)); do \
		GIT_INDEX_FILE=$$index git -C $(UNKERNEL) apply --cached --whitespace=nowarn "$$patch"; \
	done; \
	want=$$(GIT_INDEX_FILE=$$index git -C $(UNKERNEL) write-tree); \
	have=$$(git -C $(UNKERNEL) write-tree); \
	if [ "$$have" != "$$want" ]; then \
		echo "the index of $(UNKERNEL) is not $(UNKERNEL_COMMIT) with the patches of patches/:" >&2; \
		git -C $(UNKERNEL) diff --stat "$$want" "$$have" >&2; \
		exit 1; \
	fi; \
	changed=$$(git -C $(UNKERNEL) diff --name-only; git -C $(UNKERNEL) ls-files -o --exclude-standard); \
	if [ -n "$$changed" ]; then \
		echo "$(UNKERNEL) has files changed or added:" >&2; \
		echo "$$changed" >&2; \
		exit 1; \
	fi

## vmlinux: build unkernel's toolchain (a patched wasm-ld; about an hour the
## first time) and its SMP kernel with kwemu built with atomics, on a Linux
## host with the prerequisites unkernel's setup.sh --check lists.
## kernel/build.sh builds incrementally, so this runs it every time; vmlinux
## changes only when something it is built from does.
vmlinux: $(VMLINUX)

$(VMLINUX): source FORCE
	cd $(UNKERNEL) && $(UNKERNEL_ENV) ./setup.sh --check && $(UNKERNEL_ENV) kernel/build.sh smp

## binaryen: fetch the Binaryen release unkernel pins (kernel/build.sh
## binaryen). Its lowering may take another wasm-opt (one on PATH); this
## one is fetched whatever else the host has.
binaryen: $(BINARYEN_WASM_OPT)

$(BINARYEN_WASM_OPT): | source
	cd $(UNKERNEL) && $(UNKERNEL_ENV) kernel/build.sh binaryen

## optimize: optimise vmlinux with unkernel's wasm-opt as its kernel/build.sh
## does when it lowers the kernel it ships (-g --strip-dwarf -O2: the name
## section kept, DWARF not;
## on that kernel, lowered and run in Node, unkernel measured it about 4%
## smaller and 3.5% faster), but without --memory64-lowering and
## --table64-lowering, and with the functions of $(KW_SLOTS) kept functions
## of their own ($(OPTIMIZE_FLAGS)).
optimize: $(OPTIMIZED)

$(OPTIMIZED): $(VMLINUX) $(BINARYEN_WASM_OPT) $(OPTIMIZE_ARGS)
	$(BINARYEN_WASM_OPT) $(VMLINUX) $(OPTIMIZE_FLAGS) -o $@.tmp
	mv $@.tmp $@

## downloads: put the copy of the busybox-static package in $(DOWNLOADS)
## that $(BASE_PINS) names into $(UNKERNEL_DL), after comparing its
## sha256 with the pin's. Fails when $(DOWNLOADS) has no copy of it: after
## a change of UNKERNEL_COMMIT, run make add-download while Alpine's CDN
## still serves the package, and commit the copy it writes.
downloads: source
	@set -eu; \
	. $(abspath $(BASE_PINS)); \
	copy=$(DOWNLOADS)/$$BUSYBOX_STATIC_APK; \
	if [ ! -f "$$copy" ]; then \
		echo "$(DOWNLOADS) has no $$BUSYBOX_STATIC_APK, which $(BASE_PINS) pins: make add-download" >&2; \
		exit 1; \
	fi; \
	sum=$$(shasum -a 256 "$$copy" | cut -d ' ' -f 1); \
	if [ "$$sum" != "$$BUSYBOX_STATIC_SHA256" ]; then \
		echo "$$copy has sha256 $$sum, not $$BUSYBOX_STATIC_SHA256 as $(BASE_PINS) pins" >&2; \
		exit 1; \
	fi; \
	mkdir -p $(UNKERNEL_DL); \
	cp "$$copy" "$(UNKERNEL_DL)/$$BUSYBOX_STATIC_APK.tmp"; \
	mv "$(UNKERNEL_DL)/$$BUSYBOX_STATIC_APK.tmp" "$(UNKERNEL_DL)/$$BUSYBOX_STATIC_APK"

## add-download: fetch the busybox-static package $(BASE_PINS) names from
## its URL there into $(DOWNLOADS), if its sha256 is the pin's, unless
## $(DOWNLOADS) has it already. Remove the copy of the package the previous
## commit pinned, if it is another.
add-download: source
	@set -eu; \
	. $(abspath $(BASE_PINS)); \
	copy=$(DOWNLOADS)/$$BUSYBOX_STATIC_APK; \
	if [ -f "$$copy" ] && [ "$$(shasum -a 256 "$$copy" | cut -d ' ' -f 1)" = "$$BUSYBOX_STATIC_SHA256" ]; then \
		echo "$$copy is already the package $(BASE_PINS) pins"; \
		exit 0; \
	fi; \
	mkdir -p $(DOWNLOADS); \
	if ! curl -fL --retry 3 -o "$$copy.tmp" "$$BUSYBOX_STATIC_URL"; then \
		rm -f "$$copy.tmp"; \
		exit 1; \
	fi; \
	sum=$$(shasum -a 256 "$$copy.tmp" | cut -d ' ' -f 1); \
	if [ "$$sum" != "$$BUSYBOX_STATIC_SHA256" ]; then \
		echo "$$BUSYBOX_STATIC_URL has sha256 $$sum, not $$BUSYBOX_STATIC_SHA256 as $(BASE_PINS) pins" >&2; \
		rm -f "$$copy.tmp"; \
		exit 1; \
	fi; \
	mv "$$copy.tmp" "$$copy"; \
	echo "$$copy: commit it"

## base: build the base initramfs.
base: $(BASE_CPIO)

$(BASE_CPIO): downloads FORCE
	cd $(UNKERNEL) && $(UNKERNEL_ENV) KW_RELEASE=1 guest/build.sh base

## kernel: the kernel module as it is translated: vmlinux optimised, with
## the guest CPU's functions $(KW_SLOTS) calling through function table
## slots that a host can replace and its memory's maximum
## $(KERNEL_MAX_MEMORY) (cmd/kwslots), and $(SLOT_GO), which states the
## slots.
kernel: $(KERNEL)

$(KERNEL): $(OPTIMIZED) $(KWSLOTS_ARGS) $(wildcard cmd/kwslots/*.go)
	mkdir -p $(dir $(SLOT_GO))
	go run ./cmd/kwslots -in $(OPTIMIZED) -out $@ -go $(SLOT_GO) -funcs $(KW_SLOTS) -max-memory $(KERNEL_MAX_MEMORY)

# kwslots writes $(SLOT_GO) before $(KERNEL): one missing beside the
# other was removed by hand.
$(SLOT_GO): $(KERNEL)
	@test -f $@ || { echo "$@ is missing: make $(KERNEL) again (remove it first)" >&2; exit 1; }

# $(KWSLOTS_ARGS) holds what kwslots is given, $(KW_SLOTS) and
# $(KERNEL_MAX_MEMORY), rewritten only when it changes, so that another
# list or maximum makes $(KERNEL) again.
$(KWSLOTS_ARGS): FORCE
	@mkdir -p $(BUILD)
	@echo '$(KW_SLOTS) $(KERNEL_MAX_MEMORY)' | cmp -s - $@ || echo '$(KW_SLOTS) $(KERNEL_MAX_MEMORY)' > $@

# $(OPTIMIZE_ARGS) holds $(OPTIMIZE_FLAGS), likewise, for $(OPTIMIZED).
$(OPTIMIZE_ARGS): FORCE
	@mkdir -p $(BUILD)
	@echo '$(OPTIMIZE_FLAGS)' | cmp -s - $@ || echo '$(OPTIMIZE_FLAGS)' > $@

FORCE:

## bundle: translate the kernel module into $(BUNDLE), a Go module: the
## translation, the base initramfs, the command line, the digest of the
## module translated, the slots of the guest CPU's functions, module/ (its
## go.mod, bundle.go and COPYING, the GPL-2.0 text), and THIRD-PARTY.md, the
## notices of what the bundle carries.
## -memory64-instance-limit has each machine compare the kernel's memory
## accesses with its own memory size, so that it reserves only that much
## address space plus the guard, rather than the maximum the kernel declares.
## $(BUNDLE) must not exist yet: nothing here deletes a directory, so
## remove an old one yourself.
bundle: $(KERNEL) $(SLOT_GO) $(BASE_CPIO)
	mkdir $(BUNDLE)
	go tool wasm2go -i $(KERNEL) -pkg linuxwasm2go -import $(MODULE) -out-dir $(BUNDLE) \
		-entry-exports $(ENTRY_EXPORTS) -step-budget -memory64-instance-limit
	cp $(BASE_CPIO) $(BUNDLE)/initrd.cpio
	printf '%s' '$(CMDLINE)' > $(BUNDLE)/cmdline
	shasum -a 256 $(KERNEL) | cut -d ' ' -f 1 | tr -d '\n' > $(BUNDLE)/kernel.sha256
	cp module/go.mod module/bundle.go module/COPYING $(SLOT_GO) THIRD-PARTY.md $(BUNDLE)/
	go run ./cmd/modulesize -dir $(BUNDLE)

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
		(cd "$$tmp" && GOOS=$${target%/*} GOARCH=$${target#*/} CGO_ENABLED=0 go build -o /dev/null .); \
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
	@echo "- Kernel: unkernel's SMP kernel (wasm64) and base initramfs, built from [pithings/unkernel@$(UNKERNEL_COMMIT)]($(UNKERNEL_REPO:.git=)/commit/$(UNKERNEL_COMMIT)) by its \`kernel/build.sh smp\` and \`guest/build.sh base\` (\`KW_RELEASE=1\`) with \`$$(clang --version | head -1)\` and Zig \`$$(zig version)\`; vmlinux sha256 \`$$(shasum -a 256 $(VMLINUX) | cut -d ' ' -f 1)\`"
	@for patch in $(UNKERNEL_PATCHES); do echo "- Patch to unkernel: \`$$patch\`, sha256 \`$$(shasum -a 256 $$patch | cut -d ' ' -f 1)\`"; done
	@. $(abspath $(BASE_PINS)); echo "- busybox: Alpine's \`$$BUSYBOX_STATIC_APK\` (v$$BUSYBOX_ALPINE, sha256 \`$$BUSYBOX_STATIC_SHA256\`), from this repository's \`$(DOWNLOADS)/\`"
	@echo "- Optimisation: \`wasm-opt $(OPTIMIZE_FLAGS)\` ($$($(BINARYEN_WASM_OPT) --version)), as unkernel optimises its kernel, without the lowering to a 32-bit memory and with the functions rewritten below kept functions"
	@echo "- Rewrite: \`cmd/kwslots -funcs $(KW_SLOTS) -max-memory $(KERNEL_MAX_MEMORY)\` (each calls through a function table slot a host can replace; the memory's maximum); translated module sha256 \`$$(shasum -a 256 $(KERNEL) | cut -d ' ' -f 1)\`"
	@echo "- Translator: \`$$(go list -m -f '{{.Path}} {{.Version}}' github.com/goccy/wasm2go)\`, with \`-entry-exports $(ENTRY_EXPORTS) -step-budget -memory64-instance-limit\`"
	@echo "- Go: \`$$(go env GOVERSION)\`"
