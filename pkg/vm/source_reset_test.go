/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * Part of the let-go project; see CONTRIBUTORS for full list of authors.
 * SPDX-License-Identifier: MIT
 */

package vm

import (
	"runtime"
	"testing"
	"time"
)

// TestFormSourceReset pins the leak fix: FormSource is an identity-keyed map.
// Reset must empty it and release the form keys so a re-compiling loop does not
// accumulate entries.
func TestFormSourceReset(t *testing.T) {
	fs := NewFormSourceMap()

	l1 := NewList([]Value{Int(1)})
	l2 := NewList([]Value{Int(2)})
	fs.Set(l1, SourceInfo{Line: 1})
	fs.Set(l2, SourceInfo{Line: 2})
	if fs.Len() != 2 {
		t.Fatalf("expected 2 entries before reset, got %d", fs.Len())
	}
	if fs.Get(l1) == nil {
		t.Fatal("expected source info for l1 before reset")
	}

	fs.Reset()

	if fs.Len() != 0 {
		t.Fatalf("expected 0 entries after reset, got %d", fs.Len())
	}
	if fs.Get(l1) != nil {
		t.Fatal("expected nil source info for l1 after reset")
	}

	// Still usable after reset.
	fs.Set(l1, SourceInfo{Line: 3})
	if got := fs.Get(l1); got == nil || got.Line != 3 {
		t.Fatalf("expected reusable map after reset, got %+v", got)
	}
}

func TestFormSourceWeakGCReclaims(t *testing.T) {
	fs := NewFormSourceMap()
	func() {
		l := NewList([]Value{Int(1), Int(2)})
		c := NewCons(Int(3), EmptyList)
		fs.Set(l, SourceInfo{Line: 10})
		fs.Set(c, SourceInfo{Line: 20})
		if fs.Len() != 2 {
			t.Fatalf("expected 2 entries while live, got %d", fs.Len())
		}
	}()

	for i := 0; i < 30 && fs.Len() > 0; i++ {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	if got := fs.Len(); got != 0 {
		t.Fatalf("expected weak FormSourceMap to reclaim collected forms, got Len()=%d", got)
	}
}

func TestFormSourceScopeAttachAndPromote(t *testing.T) {
	global := NewFormSourceMap()
	scope := NewScopedFormSourceMap()
	detach := global.AttachScope(scope)

	unquoted := NewList([]Value{Symbol("unquoted")})
	inner := NewList([]Value{Int(2), Int(3)})
	quoted := NewList([]Value{Int(1), inner})
	vec := ArrayVector{quoted}

	scope.Set(unquoted, SourceInfo{Line: 1})
	scope.Set(inner, SourceInfo{Line: 2})
	scope.Set(quoted, SourceInfo{Line: 3})

	if got := global.Get(unquoted); got == nil || got.Line != 1 {
		t.Fatalf("expected attached scope lookup for unquoted, got %+v", got)
	}
	if global.Len() != 0 {
		t.Fatalf("expected global Len()=0 before Promote, got %d", global.Len())
	}

	global.Promote(vec, scope)
	detach()
	detach() // idempotent

	if got := global.Get(unquoted); got != nil {
		t.Fatalf("expected detached unquoted form to vanish, got %+v", got)
	}
	if got := global.Get(quoted); got == nil || got.Line != 3 {
		t.Fatalf("expected promoted quoted form to survive detach, got %+v", got)
	}
	if got := global.Get(inner); got == nil || got.Line != 2 {
		t.Fatalf("expected promoted nested list to survive detach, got %+v", got)
	}

	// Keep vec unused from here and verify promoted forms reclaim on GC.
	vec = nil
	inner = nil
	quoted = nil
	for i := 0; i < 30 && global.Len() > 0; i++ {
		runtime.GC()
		time.Sleep(10 * time.Millisecond)
	}
	if got := global.Len(); got != 0 {
		t.Fatalf("expected promoted entries to be GC-reclaimed, got Len()=%d", got)
	}
}
