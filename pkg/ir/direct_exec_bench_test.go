/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * Part of the let-go project; see CONTRIBUTORS for full list of authors.
 * SPDX-License-Identifier: MIT
 */

package ir_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/nooga/let-go/pkg/compiler"
	"github.com/nooga/let-go/pkg/rt"
	"github.com/nooga/let-go/pkg/vm"
)

// BenchmarkDirectExec measures EXECUTION cost (not compile cost) of code
// produced by each backend, so "is IR-direct execution competitive?" has an
// answer that isn't confounded by compile time. The defn is compiled once
// outside the timer; the loop only Invokes the resulting fn.
//
// Three modes:
//
//	bytecode    — the ordinary compiler; the baseline.
//	ir_compile  — *ir-compile*: build → optimize → lower.lg → bytecode. Runs
//	              on the SAME VM as the baseline, so a delta is the
//	              optimizer's doing, not the execution strategy's.
//	ir_direct   — *ir-direct*: build → optimize → ir.direct executes the
//	              indexed IR by index, with no stack lowering at all.
//
// Crossed with the build tag, ir_direct answers two different questions:
//
//	untagged        — ir.direct's evaluator itself runs as replayed Lisp
//	                  bytecode: an interpreter interpreting an interpreter.
//	                  A floor, not a useful figure on its own.
//	-tags gogen_ir  — ir.direct dispatches to its lowered Go
//	                  (core_go_lowered/ir/direct, blank-imported via the
//	                  generated zz_gogen_ir_wire_test.go). THIS is the
//	                  "lowered AOT direct interpreter" number.
//
// Without the tag both ir_direct variants are identical — the trap that made
// an earlier bakeoff arm meaningless, since a build tag selecting nothing
// still yields plausible numbers. TestDirectExecModesDiffer guards it.
var directExecCorpus = []struct {
	name string
	def  string
	fn   string
	args []vm.Value
}{
	// Call-heavy: recursion dominates, so per-call overhead shows.
	{"fib", `(defn d-fib [n] (if (< n 2) n (+ (d-fib (- n 1)) (d-fib (- n 2)))))`,
		"d-fib", []vm.Value{vm.Int(18)}},
	// Loop-heavy: one call, many iterations — isolates per-instruction cost
	// from per-call overhead.
	{"sumloop", `(defn d-sum [n] (loop [i 0 acc 0] (if (< i n) (recur (+ i 1) (+ acc i)) acc)))`,
		"d-sum", []vm.Value{vm.Int(10000)}},
	// Arithmetic-dense straight-line body.
	{"poly", `(defn d-poly [x y] (+ (* x x) (* 2 (* x y)) (* y y)))`,
		"d-poly", []vm.Value{vm.Int(7), vm.Int(11)}},
}

var directExecModes = []struct {
	name    string
	binding string
}{
	{"bytecode", ""},
	{"ir_compile", "*ir-compile* true"},
	{"ir_direct", "*ir-direct* true *ir-direct-threshold* 0"},
}

// defineUnder compiles def under the given backend binding and returns the
// resulting callable. All compilation happens here, outside any timer.
func defineUnder(tb testing.TB, consts *vm.Consts, coreNS *vm.Namespace, binding, def, fnName string) vm.Fn {
	tb.Helper()
	src := def
	if binding != "" {
		// eval + quote so the defn macro expands with the flag live.
		src = fmt.Sprintf(`(binding [%s] (eval (quote %s)))`, binding, def)
	}
	c := compiler.NewCompiler(consts, coreNS)
	c.SetSource("direct-exec-bench")
	if _, _, err := c.CompileMultiple(strings.NewReader(
		"(require 'ir.passes.pipeline)\n(require 'ir.direct)\n" + src,
	)); err != nil {
		tb.Fatalf("compile under %q: %v", binding, err)
	}
	v := coreNS.LookupLocal(vm.Symbol(fnName))
	if v == nil {
		tb.Fatalf("var %s not defined under %q", fnName, binding)
	}
	fn, ok := vm.RootExecContext.Deref(v).(vm.Fn)
	if !ok {
		tb.Fatalf("var %s is not callable under %q", fnName, binding)
	}
	return fn
}

// One consts pool for every mode and fixture. A fresh vm.NewConsts() per
// subtest desynchronizes const indices from the pool ir.direct itself was
// loaded under (via ensureLoader), so the evaluator reads index N from the
// wrong table — ints come back as unrelated values and arithmetic fails with
// "cannot multiply PersistentList and PersistentList". The .lg path shares
// the process-wide pool; the harness must too.
var benchConsts = vm.NewConsts()

func BenchmarkDirectExec(b *testing.B) {
	ensureLoader()

	for _, mode := range directExecModes {
		for _, fixture := range directExecCorpus {
			b.Run(mode.name+"/"+fixture.name, func(b *testing.B) {
				coreNS := rt.NS(rt.NameCoreNS)
				fn := defineUnder(b, benchConsts, coreNS, mode.binding, fixture.def, fixture.fn)

				b.ReportAllocs()
				b.ResetTimer()
				for i := 0; i < b.N; i++ {
					if _, err := fn.Invoke(fixture.args); err != nil {
						b.Fatalf("invoke: %v", err)
					}
				}
			})
		}
	}
}

// TestDirectExecModesDiffer asserts every mode computes the SAME answer, and
// that the ir_direct mode genuinely took the direct path rather than falling
// back to bytecode. A silent fallback would make the ir_direct arm a copy of
// the baseline and its timings meaningless-but-plausible — the precise
// failure mode that invalidated an earlier measurement.
func TestDirectExecModesDiffer(t *testing.T) {
	ensureLoader()

	for _, fixture := range directExecCorpus {
		var want vm.Value
		for _, mode := range directExecModes {
			coreNS := rt.NS(rt.NameCoreNS)
			fn := defineUnder(t, benchConsts, coreNS, mode.binding, fixture.def, fixture.fn)
			got, err := fn.Invoke(fixture.args)
			if err != nil {
				t.Fatalf("%s/%s: invoke: %v", mode.name, fixture.name, err)
			}
			if want == nil {
				want = got
				continue
			}
			if got.String() != want.String() {
				t.Errorf("%s/%s = %v, want %v (backends must agree)",
					mode.name, fixture.name, got, want)
			}
		}
	}

	// Census check: *ir-direct* must report direct compilations and no
	// fallbacks, otherwise the ir_direct benchmark arm is measuring bytecode.
	coreNS := rt.NS(rt.NameCoreNS)
	c := compiler.NewCompiler(benchConsts, coreNS)
	c.SetSource("direct-exec-census")
	_, out, err := c.CompileMultiple(strings.NewReader(`
       (require 'ir.direct-pipeline)
       (reset-ir-direct-counts!)
       (set! *ir-direct-threshold* 0)
       (set! *ir-direct* true)
       (defn census-probe [n] (if (< n 2) n (* n 2)))
       (set! *ir-direct* false)
       (set! *ir-direct-threshold* 64)
       (deref *ir-direct-counts*)`))
	if err != nil {
		t.Fatalf("census: %v", err)
	}
	census := out.String()
	if !strings.Contains(census, ":direct 1") {
		t.Errorf("*ir-direct* census = %s; want :direct 1 — the direct path "+
			"did not run, so any ir_direct timing is really bytecode", census)
	}
}
