/*
 * Copyright (c) 2021 Marcin Gasperowicz <xnooga@gmail.com>
 * SPDX-License-Identifier: MIT
 */

package vm

import (
	"encoding/binary"
	"fmt"
	"runtime"
	"sync"
	"weak"
)

// SourceInfo tracks the source location of a form.
//
// Symbol is an optional user-visible name for the value the form binds
// (e.g. a let-binding or parameter name). It is empty for SourceInfos
// attached purely for line/column tracking, and populated by the IR
// builder when a value flows through a `bind-local!` site so downstream
// passes (notably lower-go) can emit human-readable identifiers.
type SourceInfo struct {
	File      string
	Line      int // 0-based
	Column    int // 0-based
	EndLine   int
	EndColumn int
	Symbol    string
}

func (s *SourceInfo) String() string {
	if s == nil {
		return "<unknown>"
	}
	return fmt.Sprintf("%s:%d:%d", s.File, s.Line+1, s.Column+1)
}

// SourceMap maps bytecode IP offsets to source locations.
//
// It can be built eagerly (Add/Reserve) or lazily: NewLazySourceMap holds a
// decode closure that is run at most once, on the first Lookup/Entries. Bundle
// load decodes every chunk's source map, yet source maps are only read on an
// error or stack-trace — so deferring the decode removes that allocation from
// the hot startup path entirely for the common (no-error) case.
type SourceMap struct {
	entries []sourceMapEntry
	once    sync.Once
	// Lazy sources (at most one set). A closure form (lazy) for general callers,
	// and a raw-bytes form (raw/rawStrings/rawCount) for the decoder — the raw
	// form allocates only this struct at load (raw is a zero-copy sub-slice of the
	// resident bundle, rawStrings is the shared string table), so a bundle chunk's
	// source map costs ONE allocation instead of two (struct + entries array).
	lazy       func() []SourceMapEntry
	raw        []byte
	rawStrings []string
	rawCount   int
}

// NewLazySourceMap returns a SourceMap whose entries are produced by `decode`
// on first access. `decode` runs at most once (memoized); it must be safe to
// call from any goroutine that first touches the map.
func NewLazySourceMap(decode func() []SourceMapEntry) *SourceMap {
	return &SourceMap{lazy: decode}
}

// NewLazySourceMapRaw returns a SourceMap that decodes `count` entries from the
// raw LGB source-map bytes on first access. Each entry is 6 unsigned LEB128
// varints: startIP, file(index into strings), line, col, endLine, endColumn.
// `raw` may alias the bundle buffer (read-only) and `strings` the module string
// table — both are retained, not copied.
func NewLazySourceMapRaw(raw []byte, strings []string, count int) *SourceMap {
	return &SourceMap{raw: raw, rawStrings: strings, rawCount: count}
}

// materialize realizes a lazy map exactly once. No-op for eagerly-built maps.
func (sm *SourceMap) materialize() {
	if sm.lazy == nil && sm.raw == nil {
		return
	}
	sm.once.Do(func() {
		switch {
		case sm.raw != nil:
			sm.entries = decodeRawSourceMap(sm.raw, sm.rawCount, sm.rawStrings)
		case sm.lazy != nil:
			decoded := sm.lazy()
			if len(decoded) > 0 {
				ents := make([]sourceMapEntry, len(decoded))
				for i, e := range decoded {
					ents[i] = sourceMapEntry{startIP: e.StartIP, info: e.Info}
				}
				sm.entries = ents
			}
		}
		sm.lazy = nil
		sm.raw = nil
		sm.rawStrings = nil
	})
}

// decodeRawSourceMap parses the captured LGB source-map byte span. Runs only on
// first Lookup (off the startup hot path). The bytes were length-validated at
// load, so a short read is treated as end-of-entries.
func decodeRawSourceMap(raw []byte, count int, strings []string) []sourceMapEntry {
	ents := make([]sourceMapEntry, 0, count)
	pos := 0
	readU := func() (int, bool) {
		if pos >= len(raw) {
			return 0, false
		}
		v, n := binary.Uvarint(raw[pos:])
		if n <= 0 {
			return 0, false
		}
		pos += n
		return int(v), true
	}
	for j := 0; j < count; j++ {
		startIP, ok := readU()
		if !ok {
			break
		}
		fileIdx, ok1 := readU()
		line, ok2 := readU()
		col, ok3 := readU()
		eline, ok4 := readU()
		ecol, ok5 := readU()
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			break
		}
		file := ""
		if fileIdx >= 0 && fileIdx < len(strings) {
			file = strings[fileIdx]
		}
		ents = append(ents, sourceMapEntry{
			startIP: startIP,
			info: SourceInfo{
				File:      file,
				Line:      line,
				Column:    col,
				EndLine:   eline,
				EndColumn: ecol,
			},
		})
	}
	return ents
}

type sourceMapEntry struct {
	startIP int
	info    SourceInfo
}

// NewSourceMap creates a new empty SourceMap.
func NewSourceMap() *SourceMap {
	return &SourceMap{}
}

// NewSourceMapWithCapacity creates an empty SourceMap with preallocated storage
// for n entries.
func NewSourceMapWithCapacity(n int) *SourceMap {
	return &SourceMap{entries: make([]sourceMapEntry, 0, n)}
}

// Add records a source location for the given instruction pointer offset.
func (sm *SourceMap) Add(ip int, info SourceInfo) {
	sm.entries = append(sm.entries, sourceMapEntry{startIP: ip, info: info})
}

// Reserve grows the backing array so that n subsequent Add calls do not
// reallocate. The decoder knows the entry count up front (it reads a counted
// section), so a single sized allocation replaces O(n) append-growth garbage —
// the dominant source of startup heap churn.
func (sm *SourceMap) Reserve(n int) {
	if n > cap(sm.entries) {
		grown := make([]sourceMapEntry, len(sm.entries), n)
		copy(grown, sm.entries)
		sm.entries = grown
	}
}

// SourceMapEntry is the exported version of sourceMapEntry.
type SourceMapEntry struct {
	StartIP int
	Info    SourceInfo
}

// Entries returns the source map entries.
func (sm *SourceMap) Entries() []SourceMapEntry {
	if sm == nil {
		return nil
	}
	sm.materialize()
	out := make([]SourceMapEntry, len(sm.entries))
	for i, e := range sm.entries {
		out[i] = SourceMapEntry{StartIP: e.startIP, Info: e.info}
	}
	return out
}

// Lookup finds the SourceInfo for a given instruction pointer.
// Uses the last entry whose startIP <= ip.
func (sm *SourceMap) Lookup(ip int) *SourceInfo {
	if sm == nil {
		return nil
	}
	sm.materialize()
	if len(sm.entries) == 0 {
		return nil
	}
	var best *sourceMapEntry
	for i := range sm.entries {
		if sm.entries[i].startIP <= ip {
			best = &sm.entries[i]
		} else {
			break
		}
	}
	if best == nil {
		return nil
	}
	return &best.info
}

// SourceRegistry stores source text for error display.
// Maps file names to their full source text.
var SourceRegistry = &sourceRegistry{sources: map[string]string{}}

type sourceRegistry struct {
	mu      sync.RWMutex
	sources map[string]string
}

// Register stores source text for a given file name.
func (r *sourceRegistry) Register(name string, src string) {
	r.mu.Lock()
	r.sources[name] = src
	r.mu.Unlock()
}

// Text returns the full registered source text for a file, if known.
// Used by clojure.repl/source to slice out a var's definition text.
func (r *sourceRegistry) Text(file string) (string, bool) {
	r.mu.RLock()
	src, ok := r.sources[file]
	r.mu.RUnlock()
	return src, ok
}

// GetLine returns the line at the given 0-based index for the named file.
func (r *sourceRegistry) GetLine(file string, line int) string {
	r.mu.RLock()
	src, ok := r.sources[file]
	r.mu.RUnlock()
	if !ok {
		return ""
	}
	lines := splitLines(src)
	if line < 0 || line >= len(lines) {
		return ""
	}
	return lines[line]
}

func splitLines(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	if start <= len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// FormSource maps form values to their source locations.
// Used by the compiler to attach source info to bytecode.
// Only pointer-based types (*List, *Cons) are tracked via weak pointers so
// collected forms do not pin AST nodes indefinitely.
var FormSource = NewFormSourceMap()

// FormSourceMap maps *List and *Cons values to SourceInfo via weak pointers.
// Global maps register runtime cleanups so dead keys are evicted on GC;
// compile-scoped maps omit cleanups and are discarded wholesale at the end of
// a compilation unit.
type FormSourceMap struct {
	mu              sync.RWMutex
	lists           map[weak.Pointer[List]]*SourceInfo
	cons            map[weak.Pointer[Cons]]*SourceInfo
	scopes          []*FormSourceMap
	registerCleanup bool
}

// NewFormSourceMap creates a weak-pointer-backed FormSourceMap whose entries
// automatically evict via runtime.AddCleanup when keys are collected.
func NewFormSourceMap() *FormSourceMap {
	return &FormSourceMap{
		lists:           map[weak.Pointer[List]]*SourceInfo{},
		cons:            map[weak.Pointer[Cons]]*SourceInfo{},
		registerCleanup: true,
	}
}

// NewScopedFormSourceMap creates a compile-scoped weak-pointer FormSourceMap
// intended to be attached for a single compilation unit and discarded on exit.
func NewScopedFormSourceMap() *FormSourceMap {
	return &FormSourceMap{
		lists: map[weak.Pointer[List]]*SourceInfo{},
		cons:  map[weak.Pointer[Cons]]*SourceInfo{},
	}
}

func (f *FormSourceMap) deleteList(k weak.Pointer[List]) {
	f.mu.Lock()
	delete(f.lists, k)
	f.mu.Unlock()
}

func (f *FormSourceMap) deleteCons(k weak.Pointer[Cons]) {
	f.mu.Lock()
	delete(f.cons, k)
	f.mu.Unlock()
}

// Set associates a source location with a form value.
// Only *List and *Cons values are tracked; all other types are ignored.
func (f *FormSourceMap) Set(form Value, info SourceInfo) {
	switch v := form.(type) {
	case *List:
		if v == nil {
			return
		}
		wp := weak.Make(v)
		cp := info
		f.mu.Lock()
		if f.lists == nil {
			f.lists = map[weak.Pointer[List]]*SourceInfo{}
		}
		_, existed := f.lists[wp]
		f.lists[wp] = &cp
		cleanup := f.registerCleanup && !existed
		f.mu.Unlock()
		if cleanup {
			runtime.AddCleanup(v, func(k weak.Pointer[List]) { f.deleteList(k) }, wp)
		}
	case *Cons:
		if v == nil {
			return
		}
		wp := weak.Make(v)
		cp := info
		f.mu.Lock()
		if f.cons == nil {
			f.cons = map[weak.Pointer[Cons]]*SourceInfo{}
		}
		_, existed := f.cons[wp]
		f.cons[wp] = &cp
		cleanup := f.registerCleanup && !existed
		f.mu.Unlock()
		if cleanup {
			runtime.AddCleanup(v, func(k weak.Pointer[Cons]) { f.deleteCons(k) }, wp)
		}
	default:
		return
	}
}

func (f *FormSourceMap) getLocal(form Value) *SourceInfo {
	switch v := form.(type) {
	case *List:
		if v == nil {
			return nil
		}
		wp := weak.Make(v)
		f.mu.RLock()
		info := f.lists[wp]
		f.mu.RUnlock()
		return info
	case *Cons:
		if v == nil {
			return nil
		}
		wp := weak.Make(v)
		f.mu.RLock()
		info := f.cons[wp]
		f.mu.RUnlock()
		return info
	default:
		return nil
	}
}

// Get retrieves the source location for a form value, checking attached
// compile scopes before the local map.
func (f *FormSourceMap) Get(form Value) *SourceInfo {
	switch form.(type) {
	case *List, *Cons:
	default:
		return nil
	}
	f.mu.RLock()
	for i := len(f.scopes) - 1; i >= 0; i-- {
		if info := f.scopes[i].getLocal(form); info != nil {
			f.mu.RUnlock()
			return info
		}
	}
	f.mu.RUnlock()
	return f.getLocal(form)
}

// AttachScope registers s to be searched by Get during a compilation unit and
// returns an idempotent detach closure that removes s.
func (f *FormSourceMap) AttachScope(s *FormSourceMap) func() {
	if s == nil {
		return func() {}
	}
	f.mu.Lock()
	f.scopes = append(f.scopes, s)
	f.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			f.mu.Lock()
			for i, cur := range f.scopes {
				if cur == s {
					f.scopes = append(f.scopes[:i], f.scopes[i+1:]...)
					break
				}
			}
			f.mu.Unlock()
		})
	}
}

// Promote copies source info for form and any nested *List/*Cons values from
// src into f (typically when a quoted literal escapes a compile scope).
func (f *FormSourceMap) Promote(form Value, src *FormSourceMap) {
	if src == nil || form == nil || form == NIL {
		return
	}
	var seenLists map[*List]struct{}
	var seenCons map[*Cons]struct{}
	var walk func(v Value)
	walk = func(v Value) {
		if v == nil || v == NIL {
			return
		}
		switch x := v.(type) {
		case *List:
			for cur := x; cur != nil && cur != EmptyList && cur.count > 0; cur = cur.next {
				if seenLists == nil {
					seenLists = map[*List]struct{}{}
				}
				if _, seen := seenLists[cur]; seen {
					return
				}
				seenLists[cur] = struct{}{}
				if info := src.getLocal(cur); info != nil {
					f.Set(cur, *info)
				}
				walk(cur.first)
			}
		case *Cons:
			if seenCons == nil {
				seenCons = map[*Cons]struct{}{}
			}
			if _, seen := seenCons[x]; seen {
				return
			}
			seenCons[x] = struct{}{}
			if info := src.getLocal(x); info != nil {
				f.Set(x, *info)
			}
			walk(x.first)
			walk(x.more)
		case ArrayVector:
			for _, el := range x {
				walk(el)
			}
		case PersistentVector:
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				walk(seq.First())
			}
		case *PersistentVector:
			if x == nil {
				return
			}
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				walk(seq.First())
			}
		case Map:
			for k, val := range x {
				walk(k)
				walk(val)
			}
		case *PersistentMap:
			if x == nil {
				return
			}
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				if k, val, ok := MapEntryKV(seq.First()); ok {
					walk(k)
					walk(val)
				}
			}
		case *SortedMap:
			if x == nil {
				return
			}
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				if k, val, ok := MapEntryKV(seq.First()); ok {
					walk(k)
					walk(val)
				}
			}
		case Set:
			for el := range x {
				walk(el)
			}
		case *PersistentSet:
			if x == nil {
				return
			}
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				walk(seq.First())
			}
		case *SortedSet:
			if x == nil {
				return
			}
			for seq := x.Seq(); seq != nil && seq != EmptyList; seq = seq.Next() {
				walk(seq.First())
			}
		}
	}
	walk(form)
}

// Len reports how many form→SourceInfo entries are currently held.
func (f *FormSourceMap) Len() int {
	f.mu.RLock()
	n := len(f.lists) + len(f.cons)
	f.mu.RUnlock()
	return n
}

// Reset drops all local form→SourceInfo entries.
func (f *FormSourceMap) Reset() {
	f.mu.Lock()
	f.lists = map[weak.Pointer[List]]*SourceInfo{}
	f.cons = map[weak.Pointer[Cons]]*SourceInfo{}
	f.mu.Unlock()
}
