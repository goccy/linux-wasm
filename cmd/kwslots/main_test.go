package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// module builds a small module: one imported function (named
// imported), an imported memory, the functions helper (0 locals, returns
// i32 0) and kw_run (one local i32, returns its first parameter wrapped),
// a table of 2 entries with a maximum, an element segment, and a name
// section naming the three functions and kw_run's locals. With index64
// the memory is a memory64 whose maximum takes more than 32 bits and the
// table a table64, as in a wasm64 kernel.
func module(t *testing.T, index64 bool) []byte {
	t.Helper()
	sec := func(id byte, payload []byte) []byte {
		b := []byte{id}
		b = binary.AppendUvarint(b, uint64(len(payload)))
		return append(b, payload...)
	}
	vec := func(items ...[]byte) []byte {
		b := binary.AppendUvarint(nil, uint64(len(items)))
		for _, it := range items {
			b = append(b, it...)
		}
		return b
	}
	name := func(s string) []byte { return appendName(nil, s) }
	u := func(v uint64) []byte { return binary.AppendUvarint(nil, v) }
	sized := func(b []byte) []byte { return append(u(uint64(len(b))), b...) }

	types := vec(
		[]byte{0x60, 0, 0},                   // type 0: () -> ()
		[]byte{0x60, 2, 0x7e, 0x7e, 1, 0x7f}, // type 1: (i64, i64) -> i32
		[]byte{0x60, 0, 1, 0x7f},             // type 2: () -> i32
	)
	memory := []byte{0x02, 0x00, 1} // memory, no maximum, 1 page
	tableFlags, indexConst := byte(0x01), byte(0x41)
	if index64 {
		memory = append([]byte{0x02, 0x05, 1}, u(1<<33)...) // memory64 with a maximum
		tableFlags, indexConst = 0x05, 0x42
	}
	imports := vec(
		append(append(name("env"), name("f")...), 0x00, 0),
		append(append(name("env"), name("memory")...), memory...),
	)
	funcs := vec(u(2), u(1)) // helper (function 1), kw_run (function 2)
	tables := vec([]byte{0x70, tableFlags, 2, 4})
	elems := vec([]byte{0x00, indexConst, 0, 0x0b, 2, 1, 2})
	helper := []byte{0, 0x41, 0, 0x0b}
	kwRun := []byte{1, 1, 0x7f, 0x20, 0, 0xa7, 0x0b} // local i32; i32.wrap_i64(local 0)
	code := vec(sized(helper), sized(kwRun))
	fnames := vec(append(u(0), name("imported")...), append(u(1), name("helper")...), append(u(2), name("kw_run")...))
	locals := vec(
		append(u(2), vec(append(u(0), name("cpu")...), append(u(2), name("tmp")...))...),
	)
	names := append(name("name"), sec(1, fnames)...)
	names = append(names, sec(2, locals)...)

	var m bytes.Buffer
	m.WriteString("\x00asm\x01\x00\x00\x00")
	m.Write(sec(secType, types))
	m.Write(sec(secImport, imports))
	m.Write(sec(secFunction, funcs))
	m.Write(sec(secTable, tables))
	m.Write(sec(secElement, elems))
	m.Write(sec(secCode, code))
	m.Write(sec(secCustom, names))
	return m.Bytes()
}

func TestRewriteMovesFunctionsBehindSlots(t *testing.T) {
	t.Run("table32", func(t *testing.T) { testRewrite(t, false) })
	t.Run("table64", func(t *testing.T) { testRewrite(t, true) })
}

// testRewrite moves kw_run and helper behind slots of module(t, index64):
// their call_indirect and the new element segment's offset take an i64
// index in a table64 and an i32 one otherwise.
func testRewrite(t *testing.T, index64 bool) {
	tableFlags, indexConst := byte(0x01), byte(0x41)
	if index64 {
		tableFlags, indexConst = 0x05, 0x42
	}
	out, slots, err := rewrite(module(t, index64), []string{"kw_run", "helper"}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(slots) != 2 || slots[0] != 2 || slots[1] != 3 {
		t.Errorf("slots %v, want [2 3] (the table had 2 entries)", slots)
	}
	sections, err := splitSections(out)
	if err != nil {
		t.Fatal(err)
	}
	get := func(id byte) []byte {
		for _, s := range sections {
			if s.id == id {
				return s.payload
			}
		}
		t.Fatalf("no section %d", id)
		return nil
	}

	if got, want := get(secTable), []byte{1, 0x70, tableFlags, 4, 4}; !bytes.Equal(got, want) {
		t.Errorf("table section % x, want % x", got, want)
	}
	if got, err := u32Vec(get(secFunction)); err != nil || len(got) != 4 || got[2] != 1 || got[3] != 2 {
		t.Errorf("functions %v, %v; want kw_run's type 1 then helper's type 2 appended", got, err)
	}
	bodies, err := splitVec(get(secCode))
	if err != nil {
		t.Fatal(err)
	}
	// kw_run (function 2): local.get 0, local.get 1, i32.const (i64.const) 2, call_indirect type 1 table 0.
	if want := []byte{0, 0x20, 0, 0x20, 1, indexConst, 2, 0x11, 1, 0, 0x0b}; !bytes.Equal(bodies[1], want) {
		t.Errorf("kw_run's body % x, want % x", bodies[1], want)
	}
	// helper (function 1): no parameters, i32.const (i64.const) 3, call_indirect type 2 table 0.
	if want := []byte{0, indexConst, 3, 0x11, 2, 0, 0x0b}; !bytes.Equal(bodies[0], want) {
		t.Errorf("helper's body % x, want % x", bodies[0], want)
	}
	if len(bodies) != 4 {
		t.Fatalf("%d bodies, want 4", len(bodies))
	}
	if want := []byte{1, 1, 0x7f, 0x20, 0, 0xa7, 0x0b}; !bytes.Equal(bodies[2], want) {
		t.Errorf("function 3's body % x, want kw_run's old body % x", bodies[2], want)
	}
	if want := []byte{0, 0x41, 0, 0x0b}; !bytes.Equal(bodies[3], want) { // helper returns an i32 either way
		t.Errorf("function 4's body % x, want helper's old body % x", bodies[3], want)
	}
	// The new segment puts functions 3 and 4 at entries 2 and 3.
	if want := []byte{2, 0x00, indexConst, 0, 0x0b, 2, 1, 2, 0x00, indexConst, 2, 0x0b, 2, 3, 4}; !bytes.Equal(get(secElement), want) {
		t.Errorf("element section % x, want % x", get(secElement), want)
	}

	var names []byte
	for _, s := range sections {
		if s.id == secCustom {
			names = s.payload
		}
	}
	for name, want := range map[string]uint32{"kw_run": 2, "helper": 1, "kwemu.kw_run": 3, "kwemu.helper": 4} {
		if idx, err := funcIndex(names, name); err != nil || idx != want {
			t.Errorf("%s is function %d, %v; want %d", name, idx, err, want)
		}
	}
	r := reader{b: names}
	r.name()
	for !r.done() {
		id, _ := r.byte()
		sub, _ := r.sized()
		if id != nameLocals {
			continue
		}
		s := reader{b: sub}
		n, _ := s.u32()
		f, _ := s.u32()
		if n != 1 || f != 3 {
			t.Errorf("local names: %d entries, first of function %d; want kw_run's moved to 3", n, f)
		}
	}
}

func TestRewriteRefuses(t *testing.T) {
	for name, funcs := range map[string][]string{
		"a missing function":     {"no_such_function"},
		"an imported function":   {"imported"},
		"a function given twice": {"kw_run", "kw_run"},
		"no function":            nil,
	} {
		if _, _, err := rewrite(module(t, false), funcs, 0); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, _, err := rewrite([]byte("\x00asm\x02\x00\x00\x00"), []string{"kw_run"}, 0); err == nil {
		t.Error("version 2 was accepted")
	}
}

func TestGrowTableRaisesAMaximumAtTheMinimum(t *testing.T) {
	for _, c := range []struct {
		in, want []byte
		first    uint32
		index64  bool
	}{
		{[]byte{1, 0x70, 1, 5, 5}, []byte{1, 0x70, 1, 7, 7}, 5, false},
		{[]byte{1, 0x70, 0, 7}, []byte{1, 0x70, 0, 9}, 7, false},
		{[]byte{1, 0x70, 5, 5, 5}, []byte{1, 0x70, 5, 7, 7}, 5, true},
		{[]byte{1, 0x70, 4, 7}, []byte{1, 0x70, 4, 9}, 7, true},
	} {
		out, first, index64, err := growTable(c.in, 2)
		if err != nil || first != c.first || index64 != c.index64 || !bytes.Equal(out, c.want) {
			t.Errorf("growTable(% x) = % x, %d, %v, %v; want % x, %d, %v", c.in, out, first, index64, err, c.want, c.first, c.index64)
		}
	}
}

func TestGrowTableRefuses(t *testing.T) {
	for name, in := range map[string][]byte{
		"shared limits":           {1, 0x70, 3, 5, 5},
		"unknown limits":          {1, 0x70, 8, 5},
		"a maximum below minimum": {1, 0x70, 1, 5, 4},
		"no table":                {0},
		"an externref table":      {1, 0x6f, 0, 1},
		"slots past 32 bits":      append([]byte{1, 0x70, 4}, binary.AppendUvarint(nil, 0xffffffff)...),
	} {
		if _, _, _, err := growTable(in, 2); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// A memory64 import's bounds may take more than 32 bits; a 32-bit one's
// may not.
func TestLimitsBounds(t *testing.T) {
	in := append([]byte{0x05, 1}, binary.AppendUvarint(nil, 1<<33)...)
	r := reader{b: in}
	l, err := r.limits()
	if err != nil || l.min != 1 || l.max != 1<<33 || !l.index64() || !l.hasMax() || l.shared() || !r.done() {
		t.Errorf("limits(% x) = %+v, %v", in, l, err)
	}
	if got := l.append(nil); !bytes.Equal(got, in) {
		t.Errorf("append = % x, want % x", got, in)
	}
	r = reader{b: append([]byte{0x01, 1}, binary.AppendUvarint(nil, 1<<33)...)}
	if _, err := r.limits(); err == nil {
		t.Error("a 32-bit maximum past 32 bits was accepted")
	}
}

func TestConstName(t *testing.T) {
	for name, want := range map[string]string{
		"kw_run":              "KWRunSlot",
		"kw_set_pgd":          "KWSetPgdSlot",
		"kw_flush_tlb_all":    "KWFlushTLBAllSlot",
		"kw_flush_tlb_range":  "KWFlushTLBRangeSlot",
		"kw_x64_run":          "KWX64RunSlot",
		"kw_x64_code_written": "KWX64CodeWrittenSlot",
		"kw_set_isa":          "KWSetISASlot",
	} {
		if got, err := constName(name); err != nil || got != want {
			t.Errorf("constName(%q) = %q, %v; want %q", name, got, err, want)
		}
	}
	for _, bad := range []string{"kw__run", "Kw_run", "kw-run", ""} {
		if _, err := constName(bad); err == nil {
			t.Errorf("constName(%q) accepted", bad)
		}
	}
}

// A function-name map whose count takes more bytes than it needs keeps
// its entries, and gets the moved functions' names after them.
func TestAppendFuncNamesOfAPaddedCount(t *testing.T) {
	var entries []byte
	entries = binary.AppendUvarint(entries, 3)
	entries = appendName(entries, "kw_run")
	sub := append([]byte{0x81, 0x80, 0x80, 0x80, 0x00}, entries...) // 1, in five bytes
	out, err := appendFuncNames(sub, []move{{from: 3, to: 9, name: "kwemu.kw_run"}})
	if err != nil {
		t.Fatal(err)
	}
	r := reader{b: out}
	n, err := r.u32()
	if err != nil || n != 2 {
		t.Fatalf("count %d (%v); want 2", n, err)
	}
	want := []struct {
		index uint32
		name  string
	}{{3, "kw_run"}, {9, "kwemu.kw_run"}}
	for _, w := range want {
		i, err := r.u32()
		if err != nil {
			t.Fatal(err)
		}
		name, err := r.name()
		if err != nil {
			t.Fatal(err)
		}
		if i != w.index || name != w.name {
			t.Errorf("entry %d %q; want %d %q", i, name, w.index, w.name)
		}
	}
	if !r.done() {
		t.Errorf("%d bytes left over", len(r.b)-r.i)
	}
}

// importedMemory is the limits of the memory module imports.
func importedMemory(t *testing.T, module []byte) limits {
	t.Helper()
	sections, err := splitSections(module)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sections {
		if s.id != secImport {
			continue
		}
		r := reader{b: s.payload}
		n, err := r.u32()
		if err != nil {
			t.Fatal(err)
		}
		for range n {
			if _, err := r.name(); err != nil {
				t.Fatal(err)
			}
			if _, err := r.name(); err != nil {
				t.Fatal(err)
			}
			kind, err := r.byte()
			if err != nil {
				t.Fatal(err)
			}
			switch kind {
			case 0x00:
				if _, err := r.u32(); err != nil {
					t.Fatal(err)
				}
			case 0x02:
				l, err := r.limits()
				if err != nil {
					t.Fatal(err)
				}
				return l
			default:
				t.Fatalf("import of kind %d", kind)
			}
		}
	}
	t.Fatal("the module imports no memory")
	return limits{}
}

// -max-memory sets the maximum of the imported memory64 and leaves the
// rest of the rewrite as it is; it refuses a memory32, a size that is no
// whole number of wasm pages, and one below the memory's minimum.
func TestRewriteSetsTheMemoryMaximum(t *testing.T) {
	names := []string{"kw_run", "helper"}
	out, slots, err := rewrite(module(t, true), names, 64<<30)
	if err != nil {
		t.Fatal(err)
	}
	if l := importedMemory(t, out); l.flags != 0x05 || l.min != 1 || l.max != 64<<30>>16 {
		t.Errorf("imported memory: flags 0x%02x, min %d, max %d pages; want 0x05, 1, %d", l.flags, l.min, l.max, 64<<30>>16)
	}
	unchanged, unchangedSlots, err := rewrite(module(t, true), names, 0)
	if err != nil {
		t.Fatal(err)
	}
	if l := importedMemory(t, unchanged); l.max != 1<<33 {
		t.Errorf("without -max-memory the maximum is %d pages, want %d", l.max, uint64(1<<33))
	}
	if len(slots) != len(unchangedSlots) || slots[0] != unchangedSlots[0] {
		t.Errorf("slots %v with -max-memory, %v without", slots, unchangedSlots)
	}
	for name, c := range map[string]struct {
		index64 bool
		max     uint64
	}{
		"a memory32":       {false, 64 << 30},
		"a part of a page": {true, 64<<30 + 1},
	} {
		if _, _, err := rewrite(module(t, c.index64), names, c.max); err == nil {
			t.Errorf("rewrite accepted %s", name)
		}
	}
	// A memory64 of at least 2 pages, given a maximum of 1.
	imports := binary.AppendUvarint(nil, 1)
	imports = appendName(appendName(imports, "env"), "memory")
	imports = append(imports, 0x02, 0x04, 2)
	if _, err := setMemoryMax(imports, 64<<10); err == nil {
		t.Error("setMemoryMax accepted a maximum below the memory's minimum")
	}
}
