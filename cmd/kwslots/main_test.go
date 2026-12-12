package main

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// module builds a small module: one imported function (named
// imported), the functions helper (0 locals, returns i32 0) and kw_run
// (one local i32, returns its first parameter wrapped), a table of 2
// entries with a maximum, an element segment, and a name section naming
// the three functions and kw_run's locals.
func module(t *testing.T) []byte {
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
	imports := vec(append(append(name("env"), name("f")...), 0x00, 0))
	funcs := vec(u(2), u(1)) // helper (function 1), kw_run (function 2)
	tables := vec([]byte{0x70, 1, 2, 4})
	elems := vec([]byte{0x00, 0x41, 0, 0x0b, 2, 1, 2})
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
	out, slots, err := rewrite(module(t), []string{"kw_run", "helper"})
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

	if got, want := get(secTable), []byte{1, 0x70, 1, 4, 4}; !bytes.Equal(got, want) {
		t.Errorf("table section % x, want % x", got, want)
	}
	if got, err := u32Vec(get(secFunction)); err != nil || len(got) != 4 || got[2] != 1 || got[3] != 2 {
		t.Errorf("functions %v, %v; want kw_run's type 1 then helper's type 2 appended", got, err)
	}
	bodies, err := splitVec(get(secCode))
	if err != nil {
		t.Fatal(err)
	}
	// kw_run (function 2): local.get 0, local.get 1, i32.const 2, call_indirect type 1 table 0.
	if want := []byte{0, 0x20, 0, 0x20, 1, 0x41, 2, 0x11, 1, 0, 0x0b}; !bytes.Equal(bodies[1], want) {
		t.Errorf("kw_run's body % x, want % x", bodies[1], want)
	}
	// helper (function 1): no parameters, i32.const 3, call_indirect type 2 table 0.
	if want := []byte{0, 0x41, 3, 0x11, 2, 0, 0x0b}; !bytes.Equal(bodies[0], want) {
		t.Errorf("helper's body % x, want % x", bodies[0], want)
	}
	if len(bodies) != 4 {
		t.Fatalf("%d bodies, want 4", len(bodies))
	}
	if want := []byte{1, 1, 0x7f, 0x20, 0, 0xa7, 0x0b}; !bytes.Equal(bodies[2], want) {
		t.Errorf("function 3's body % x, want kw_run's old body % x", bodies[2], want)
	}
	if want := []byte{0, 0x41, 0, 0x0b}; !bytes.Equal(bodies[3], want) {
		t.Errorf("function 4's body % x, want helper's old body % x", bodies[3], want)
	}
	// The new segment puts functions 3 and 4 at entries 2 and 3.
	if want := []byte{2, 0x00, 0x41, 0, 0x0b, 2, 1, 2, 0x00, 0x41, 2, 0x0b, 2, 3, 4}; !bytes.Equal(get(secElement), want) {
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
		if _, _, err := rewrite(module(t), funcs); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	if _, _, err := rewrite([]byte("\x00asm\x02\x00\x00\x00"), []string{"kw_run"}); err == nil {
		t.Error("version 2 was accepted")
	}
}

func TestGrowTableRaisesAMaximumAtTheMinimum(t *testing.T) {
	out, first, err := growTable([]byte{1, 0x70, 1, 5, 5}, 2)
	if err != nil || first != 5 || !bytes.Equal(out, []byte{1, 0x70, 1, 7, 7}) {
		t.Errorf("growTable = % x, %d, %v", out, first, err)
	}
	out, first, err = growTable([]byte{1, 0x70, 0, 7}, 1)
	if err != nil || first != 7 || !bytes.Equal(out, []byte{1, 0x70, 0, 8}) {
		t.Errorf("growTable = % x, %d, %v", out, first, err)
	}
}

func TestConstName(t *testing.T) {
	for name, want := range map[string]string{
		"kw_run":             "KWRunSlot",
		"kw_set_pgd":         "KWSetPgdSlot",
		"kw_flush_tlb_all":   "KWFlushTLBAllSlot",
		"kw_flush_tlb_range": "KWFlushTLBRangeSlot",
		"kw_set_isa":         "KWSetISASlot",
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
