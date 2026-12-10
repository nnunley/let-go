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

func TestIRDirectDecoupling(t *testing.T) {
	prev := rt.GetNSLoader()
	defer rt.SetNSLoader(prev)

	consts := vm.NewConsts()
	ctx := compiler.NewCompiler(consts, rt.NS("user"))
	rt.SetNSLoader(NewNSResolver(ctx, nil))
	ctx.SetSource("<test>")

	assertUnloaded := func(t *testing.T, phase string, names []string) {
		t.Helper()
		for _, nsName := range names {
			if rt.LookupNS(nsName) != nil && !rt.NSNeedsLoad(nsName) {
				t.Fatalf("%s: expected namespace %s to remain unloaded", phase, nsName)
			}
		}
	}

	t.Run("cold-tiered-defn-leaves-direct-compiler-unloaded", func(t *testing.T) {
		_, val, err := ctx.CompileMultiple(strings.NewReader(`
			(binding [*ir-direct* true]
			  (eval '(defn -cold-add1 [n] (+ n 1))))
			(-cold-add1 41)`))
		if err != nil {
			t.Fatalf("cold tiered eval failed: %v", err)
		}
		if got, ok := val.(vm.Int); !ok || int64(got) != 42 {
			t.Fatalf("got %#v, want vm.Int(42)", val)
		}
		assertUnloaded(t, "cold tiered defn", []string{
			"ir.direct-pipeline",
			"ir.direct",
			"ir.build",
			"ir.passes.pipeline",
		})
	})

	t.Run("direct-pipeline-leaves-optimizer-unloaded", func(t *testing.T) {
		_, val, err := ctx.CompileMultiple(strings.NewReader(`
			(require 'ir.direct-pipeline)
			(binding [*ir-direct* true *ir-direct-threshold* 0]
			  (eval '(defn -dp-add1 [n] (+ n 1))))
			(-dp-add1 41)`))
		if err != nil {
			t.Fatalf("ir.direct-pipeline eval failed: %v", err)
		}
		if got, ok := val.(vm.Int); !ok || int64(got) != 42 {
			t.Fatalf("got %#v, want vm.Int(42)", val)
		}
		assertUnloaded(t, "ir.direct-pipeline", []string{
			"ir.passes.pipeline",
			"ir.passes.typeinfer",
			"ir.passes.constfold",
			"ir.passes.licm",
			"ir.ops",
			"ir.lattice",
			"ir.lower-go",
			"ir.lower",
			"ir.structurize",
		})
	})

	t.Run("passes-pipeline-leaves-backends-unloaded", func(t *testing.T) {
		_, val, err := ctx.CompileMultiple(strings.NewReader(`
			(require 'ir.passes.pipeline 'ir.direct)
			(binding [*ir-direct* true *ir-direct-threshold* 0]
			  (eval '(defn -decouple-add1 [n] (+ n 1))))
			(-decouple-add1 41)`))
		if err != nil {
			t.Fatalf("ir.passes.pipeline eval failed: %v", err)
		}
		if got, ok := val.(vm.Int); !ok || int64(got) != 42 {
			t.Fatalf("got %#v, want vm.Int(42)", val)
		}
		assertUnloaded(t, "ir.passes.pipeline + ir.direct", []string{
			"ir.lower-go",
			"ir.lower",
			"ir.structurize",
			"ir.passes.go-pipeline",
		})
	})
}
