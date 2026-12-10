//go:build gogen_ir && !bootstrap && !js && !wasip1

/*
 * Copyright (c) 2026 let-go contributors
 * SPDX-License-Identifier: MIT
 */

package ir_test

import (
	"testing"

	"github.com/nooga/let-go/pkg/compiler"
	"github.com/nooga/let-go/pkg/rt"
)

func TestNativeNSFastPathSkipsBytecodeChunk(t *testing.T) {
	ensureLoader()

	if _, ok := rt.LookupNativeNS("ir.passes.dce"); !ok {
		t.Fatal("expected ir.passes.dce registered as a native-only namespace under -tags gogen_ir")
	}

	val := runLispExpr(t, `
		(require 'ir.passes.dce)
		[(fn? ir.passes.dce/dce)
		 (contains? (ns-publics 'ir.passes.dce) 'removable?)]`)
	if got := val.String(); got != "[true false]" {
		t.Fatalf("got %s, want [true false]", got)
	}
	if !compiler.PrecompiledIRDeferredNS("ir.passes.dce") {
		t.Fatalf("expected ir.passes.dce bytecode chunk to remain unmaterialized")
	}
}
