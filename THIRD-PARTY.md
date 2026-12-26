# Third-party software

What [linux-wasm](https://github.com/goccy/linux-wasm)'s outputs carry that is
not linux-wasm's own, under which license, and where its source is. The
outputs are the release's bundle, the Go module
[github.com/goccy/linuxwasm2go](https://github.com/goccy/linuxwasm2go), which
has a copy of this file and of the GPL-2.0 text (`COPYING`; linux-wasm's
`module/COPYING`), and the package in linux-wasm's `downloads/`. linux-wasm's own code is MIT
([its LICENSE](https://github.com/goccy/linux-wasm/blob/main/LICENSE)).
Every input is pinned: the commit of
[pithings/unkernel](https://github.com/pithings/unkernel) (linux-wasm's
Makefile, `UNKERNEL_COMMIT`, which each release's notes name with the other
inputs), the changes to it in linux-wasm's `patches/`, if any, and what that
commit pins. How the bundle is built from them is in linux-wasm.

## The kernel (`linuxwasm2go.go`, `alias.go`, `base/`, `p*/`, `data.bin`)

unkernel's SMP kernel, translated into Go by
[wasm2go](https://github.com/goccy/wasm2go). It is distributed under
GPL-2.0-only, the Linux kernel's license (`COPYING` in the bundle).

- **Linux**, GPL-2.0-only: the stable tag from kernel.org that unkernel's
  `kernel/build.sh` pins, plus unkernel's `kernel/patches/linux` at the
  pinned commit, whose `arch/wasm` grew from
  [linux-wasm](https://github.com/joelseverin/linux-wasm) by Joel Severin.
- **kwemu**, unkernel's guest CPU, GPL-2.0-or-later: unkernel's `src/` at the
  pinned commit. It is written in Zig and includes parts of **Zig**'s
  standard library, MIT: Copyright (c) Zig contributors.
- **wasm2go**'s runtime, MIT: Copyright (c) 2026 Masaaki Goshima. It is in
  `base/`, with the declarations the translation generates for this module.

## The initramfs (`initrd.cpio`)

unkernel's base initramfs: unkernel's own files, GPL-2.0-or-later
([pithings/unkernel](https://github.com/pithings/unkernel) at the pinned
commit; the initramfs carries unkernel's notice at
`/kw/layer/usr/share/licenses/unkernel`), with:

- **BusyBox**, GPL-2.0-only: Alpine Linux's `busybox-static` package, the one
  unkernel's `guest/base/pins.sh` pins at the pinned commit; linux-wasm's
  `downloads/` holds a copy of it as Alpine publishes it. Its source is at
  <https://busybox.net> and in Alpine's
  [aports](https://gitlab.alpinelinux.org/alpine/aports/-/tree/master/main/busybox):
  `main/busybox` at the aports commit the package's `.PKGINFO` names
  (`commit =`) is the recipe, with its patches, that built it.
- **utmps** and **skalibs**, ISC, which Alpine's recipe links into BusyBox
  statically. utmps: Copyright (c) 2018-2026 Laurent Bercot
  <ska-skaware@skarnet.org>. skalibs: Copyright (c) 2011-2026 Laurent Bercot
  <ska-skaware@skarnet.org>.
- **musl**, which BusyBox and unkernel's guest tools (`kwbox`) are linked with
  statically: MIT, Copyright © 2005-2020 Rich Felker, et al., except for the
  parts its `COPYRIGHT` file lists under their own permissive licenses.
- The guest's Vulkan ICD (`libvulkan_kw.so`) is unkernel's own
  (GPL-2.0-or-later), built against the Khronos Vulkan headers (Apache-2.0:
  Copyright 2015-2025 The Khronos Group Inc.). It speaks wland's
  `wland_external_buffer_manager_v1` from an interface description written
  out by hand after wland's
  `protocol/wland-external-buffer-v1.xml` (MPL-2.0;
  [wland](https://github.com/pithings/wland)).
- The guest's VA-API driver (`kw_drv_video.so`) is unkernel's own
  (GPL-2.0-or-later), built against the libva headers that unkernel's
  `va/pins.sh` pins: Copyright (c) 2007-2019 Intel Corporation, under the
  MIT-style license of libva's `COPYING`.

## License texts

wasm2go, Zig and musl (but for the parts noted) are under this notice, with
the copyright line above:

```
Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```

utmps and skalibs are under this notice, each with its copyright line above:

```
Permission to use, copy, modify, and distribute this software for any
purpose with or without fee is hereby granted, provided that the above
copyright notice and this permission notice appear in all copies.

THE SOFTWARE IS PROVIDED "AS IS" AND THE AUTHOR DISCLAIMS ALL WARRANTIES
WITH REGARD TO THIS SOFTWARE INCLUDING ALL IMPLIED WARRANTIES OF
MERCHANTABILITY AND FITNESS. IN NO EVENT SHALL THE AUTHOR BE LIABLE FOR
ANY SPECIAL, DIRECT, INDIRECT, OR CONSEQUENTIAL DAMAGES OR ANY DAMAGES
WHATSOEVER RESULTING FROM LOSS OF USE, DATA OR PROFITS, WHETHER IN AN
ACTION OF CONTRACT, NEGLIGENCE OR OTHER TORTIOUS ACTION, ARISING OUT OF
OR IN CONNECTION WITH THE USE OR PERFORMANCE OF THIS SOFTWARE.
```
