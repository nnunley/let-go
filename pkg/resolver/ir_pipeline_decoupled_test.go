//go:build !bootstrap

/*
 * Copyright (c) 2026 let-go contributors
 * SPDX-License-Identifier: MIT
 */

package resolver

import (
	"strings"
	"testing"

	"github.com/nooga/let-go/pkg/compiler"
	"github.com/nooga/let-go/pkg/rt"
	"github.com/nooga/let-go/pkg/vm"
)

func TestIRDirectLeavesUnusedBackendsUnloaded(t *testing.T) {
	prev := rt.GetNSLoader()
	defer rt.SetNSLoader(prev)

	consts := vm.NewConsts()
	ctx := compiler.NewCompiler(consts, rt.NS("user"))
	rt.SetNSLoader(NewNSResolver(ctx, nil))
	ctx.SetSource("<test>")

	_, val, err := ctx.CompileMultiple(strings.NewReader(`
		(require 'ir.passes.pipeline 'ir.direct)
		(binding [*ir-direct* true]
		  (eval '(defn -decouple-add1 [n] (+ n 1))))
		(-decouple-add1 41)`))
	if err != nil {
		t.Fatalf("ir-direct eval failed: %v", err)
	}
	if got, ok := val.(vm.Int); !ok || int64(got) != 42 {
		t.Fatalf("got %#v, want vm.Int(42)", val)
	}

	for _, nsName := range []string{
		"ir.lower-go",
		"ir.lower",
		"ir.structurize",
		"ir.passes.go-pipeline",
	} {
		if rt.LookupNS(nsName) != nil && !rt.NSNeedsLoad(nsName) {
			t.Fatalf("expected unused backend namespace %s to remain unloaded after *ir-direct* execution", nsName)
		}
	}
}
