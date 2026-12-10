/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * SPDX-License-Identifier: MIT
 */

package compiler

import (
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/nooga/let-go/pkg/rt"
	"github.com/nooga/let-go/pkg/vm"
)

func TestFormSourceScopeAndQuotePromotion(t *testing.T) {
	vm.FormSource.Reset()
	runtime.GC()
	before := vm.FormSource.Len()

	consts := vm.NewConsts()
	ns := rt.NS(rt.NameCoreNS)
	ctx := NewCompiler(consts, ns)
	ctx.SetSource("form-source-scope-test.lg")

	src := `
(defn scope-helper [x] (+ x 1 2 3))
(def scope-quoted '(a (b c)))
(def scope-quoted-meta (meta scope-quoted))
(def scope-quoted-inner-meta (meta (second scope-quoted)))
(def scope-read-meta (meta (read-string "(x y)")))
`
	if _, _, err := ctx.CompileMultiple(strings.NewReader(src)); err != nil {
		t.Fatalf("CompileMultiple failed: %v", err)
	}

	// Let any transient macro-expansion intermediates drain.
	for i := 0; i < 10; i++ {
		runtime.GC()
		time.Sleep(5 * time.Millisecond)
	}

	after := vm.FormSource.Len()
	// Compile-only AST lists like (defn scope-helper ...), (+ x 1 2 3), (def ...),
	// (meta ...) must NOT remain in vm.FormSource.
	if after-before > 8 {
		t.Fatalf("FormSource grew unexpectedly across CompileMultiple: before=%d after=%d", before, after)
	}

	quotedMeta := ns.LookupLocal(vm.Symbol("scope-quoted-meta")).Deref().(vm.Lookup)
	if line := quotedMeta.ValueAt(vm.Keyword("line")); line == vm.NIL {
		t.Fatalf("expected :line metadata on quoted list, got %v", quotedMeta)
	}
	innerMeta := ns.LookupLocal(vm.Symbol("scope-quoted-inner-meta")).Deref().(vm.Lookup)
	if line := innerMeta.ValueAt(vm.Keyword("line")); line == vm.NIL {
		t.Fatalf("expected :line metadata on nested quoted list, got %v", innerMeta)
	}
	readMeta := ns.LookupLocal(vm.Symbol("scope-read-meta")).Deref().(vm.Lookup)
	if line := readMeta.ValueAt(vm.Keyword("line")); line == vm.NIL {
		t.Fatalf("expected :line metadata on read-string list, got %v", readMeta)
	}
}
