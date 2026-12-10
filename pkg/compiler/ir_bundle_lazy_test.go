/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * SPDX-License-Identifier: MIT
 */

package compiler

import (
	"testing"

	"github.com/nooga/let-go/pkg/rt"
)

func TestIRBundleLoadsLazilyAndDefersUnrequestedNS(t *testing.T) {
	if len(rt.LoadIRCompiledLGB()) == 0 {
		t.Skip("no precompiled ir_compiled.lgb")
	}
	if precompiledIR != nil {
		t.Fatalf("expected precompiledIR to be nil after core boot, got non-nil")
	}

	chunk, scope, err := PrecompiledNSChunkWithScope("ir.direct")
	if err != nil {
		t.Fatalf("PrecompiledNSChunkWithScope(ir.direct): %v", err)
	}
	if chunk == nil {
		t.Fatal("expected non-nil chunk for ir.direct from ir_compiled.lgb")
	}
	if scope == nil {
		t.Fatal("expected non-nil TypeScope for ir_compiled.lgb")
	}
	if precompiledIR == nil {
		t.Fatal("expected precompiledIR to be populated after first ir.* lookup")
	}
	if !precompiledIR.DeferredNS("ir.lower-go") {
		t.Fatalf("expected unrelated namespace ir.lower-go to remain deferred after loading ir.direct")
	}
}
