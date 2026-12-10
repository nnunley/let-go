/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * Part of the let-go project; see CONTRIBUTORS for full list of authors.
 * SPDX-License-Identifier: MIT
 */

package ir_test

import (
	"testing"

	"github.com/nooga/let-go/pkg/vm"
)

// TestDirectExecEdgeCases verifies flat self-call spill beyond pooled stack
// capacity, alter-var-root rebinding guards on recursive direct fns, unboxed
// count/nth vector intrinsics, leaf-DAG float fallback & *max-steps* exhaustion,
// and 3-arg recursive self-calls.
func TestDirectExecEdgeCases(t *testing.T) {
	ensureLoader()

	// 1. Deep recursion (> 85 pooled frames) spills cleanly to the Go call stack.
	v := runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-rec-sum [n]
                       (if (= n 0) 0 (+ n (d-rec-sum (- n 1))))))))
      (d-rec-sum 150)`)
	if got, ok := v.(vm.Int); !ok || int64(got) != 11325 {
		t.Fatalf("d-rec-sum(150) = %v (%T), want 11325", v, v)
	}

	// 2. alter-var-root on a recursive *ir-direct* fn bypasses the flat self-call
	// fast path safely both from outside and from captured orig inside OP_SELF_CALL1_II.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-rebind-target [n]
                       (if (<= n 0) 0 (+ 10 (d-rebind-target (- n 1))))))))
      (let [orig   d-rebind-target
            before (orig 3)]
        (alter-var-root (var d-rebind-target) (fn [o] (fn [n] (+ n 100))))
        (let [after-var  (d-rebind-target 3)
              after-orig (orig 1)]
          [before after-var after-orig]))`)
	if v.String() != "[30 103 110]" {
		t.Fatalf("alter-var-root recursive guard = %v, want [30 103 110]", v)
	}

	// 3. Vector count + nth loop exercises OP_COUNT_I and OP_NTH_VI parity.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-vec-sum [xs]
                       (let [n (count xs)]
                         (loop [i 0 acc 0]
                           (if (< i n)
                             (recur (+ i 1) (+ acc (nth xs i)))
                             acc)))))))
      (d-vec-sum [10 20 30 40 5])`)
	if got, ok := v.(vm.Int); !ok || int64(got) != 105 {
		t.Fatalf("d-vec-sum = %v (%T), want 105", v, v)
	}

	// 4. Leaf-DAG boxed float fallback and leaf-loop step-budget exhaustion.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-leaf-poly [x y] (+ (* x x) (* 2 (* x y)) (* y y)))))
        (eval (quote (defn d-leaf-loop [n]
                       (loop [i 0 acc 0]
                         (if (< i n) (recur (+ i 1) (+ acc i)) acc))))))
      (let [fval (d-leaf-poly 1.5 2.5)
            lval (d-leaf-loop 10)
            tripped (try
                      (binding [ir.direct/*max-steps* 5]
                        (d-leaf-loop 100))
                      false
                      (catch ExceptionInfo _ true))]
        [fval lval tripped])`)
	if v.String() != "[16 45 true]" && v.String() != "[16.0 45 true]" {
		t.Fatalf("leaf edge cases = %v, want [16.0 45 true]", v)
	}

	// 5. 3-arg recursive self-call uses OP_SELF_CALL3_II on the flat pooled stack.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-tak [x y z]
                       (if (< y x)
                         (d-tak (d-tak (- x 1) y z)
                                (d-tak (- y 1) z x)
                                (d-tak (- z 1) x y))
                         z)))))
      (d-tak 12 6 0)`)
	if got, ok := v.(vm.Int); !ok || int64(got) != 1 {
		t.Fatalf("d-tak(12 6 0) = %v (%T), want 1", v, v)
	}

	// 6. leaf-kind = 3 self-recursive runner (fib with OP_LTE_I_IMM_JGT + *max-steps* guard).
	v = runLispExpr(t, `
      (require 'ir.direct-pipeline)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-leaf-fib [n]
                       (if (<= n 1) n (+ (d-leaf-fib (- n 1)) (d-leaf-fib (- n 2))))))))
      (let [res (d-leaf-fib 20)
            tripped (try
                      (binding [ir.direct/*max-steps* 10]
                        (d-leaf-fib 20))
                      false
                      (catch ExceptionInfo _ true))]
        [res tripped])`)
	if v.String() != "[6765 true]" {
		t.Fatalf("leaf-kind 3 fib = %v, want [6765 true]", v)
	}
}

// TestDirectExecJankCompatRegressions covers the 4 correctness/perf buckets
// surfaced when running jank-lang/clojure-test-suite through *ir-direct*:
// (1) dynamic bindings inside future/bound-fn* & try/finally cleanup on throw,
// (2) 1-arity comparison ops returning true, (3) non-aliasing const-pool dedup
// for nil / '() / [], and (4) :multi-fn-template named self-recursive fns plus
// precompiled closure templates avoiding runtime compilation latency inside try.
func TestDirectExecJankCompatRegressions(t *testing.T) {
	ensureLoader()

	// 1a. Dynamic binding propagation across future and bound-fn* via deref.
	v := runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (def ^:dynamic *d-dyn* :root)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-read-dyn [] *d-dyn*)))
        (eval (quote (defn d-bound-star [] (bound-fn* d-read-dyn))))
        (eval (quote (defn d-future-dyn [] (future (d-read-dyn))))))
      (binding [*d-dyn* :bound]
        (let [bf (d-bound-star)
              fut (d-future-dyn)]
          [(bf) @fut]))`)
	if v.String() != "[:bound :bound]" {
		t.Fatalf("dynamic binding propagation = %v, want [:bound :bound]", v)
	}

	// 1b. OP_TRY runs finally even when try throws without a catch clause.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (def ^:dynamic *d-leak* :clean)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-throw-in-binding []
                       (try
                         (binding [*d-leak* :dirty]
                           (throw (ex-info "boom" {})))
                         (catch ExceptionInfo _ :caught))))))
      [(d-throw-in-binding) *d-leak*]`)
	if v.String() != "[:caught :clean]" {
		t.Fatalf("OP_TRY finally on uncaught throw = %v, want [:caught :clean]", v)
	}

	// 2. 1-arity comparison ops return true while evaluating their argument once.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-cmp1 [a]
                       (let [fx (fn [x] (swap! a inc) x)]
                         [(< (fx 1)) (<= (fx 2)) (> (fx 3)) (>= (fx 4)) (= (fx 5)) @a])))))
      (d-cmp1 (atom 0))`)
	if v.String() != "[true true true true true 5]" {
		t.Fatalf("1-arity comparisons = %v, want [true true true true true 5]", v)
	}

	// 3. Constant pool never aliases nil, '(), and [].
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-empty-consts []
                       [(identical? nil '())
                        (= nil '())
                        (when-not '() :bad)
                        (list? '())
                        (vector? [])]))))
      (d-empty-consts)`)
	if v.String() != "[false false nil true true]" {
		t.Fatalf("empty const pool isolation = %v, want [false false nil true true]", v)
	}

	// 4. Named self-recursive fn (:multi-fn-template) + future realized? inside try.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn d-named-fn-and-future [base]
                       (let [s (fn s
                                 ([n] (s n base))
                                 ([n acc] (if (<= n 0) acc (recur (- n 1) (+ acc n)))))
                             r (try
                                 (let [f (future (sleep 50) :done)]
                                   [(realized? f) @f (realized? f)])
                                 (catch ExceptionInfo _ :err))]
                         [(s 5) r])))))
      (d-named-fn-and-future 100)`)
	if v.String() != "[115 [false :done true]]" {
		t.Fatalf("multi-fn-template + future try = %v, want [115 [false :done true]]", v)
	}
}

// TestDirectExecNoFallback verifies that metadata-wrapped defn names, #inst
// literals, nested precompiled fn constants, and locals shadowing global
// macros all compile directly under *ir-direct* with :fallback 0, and that an
// unlowerable defn throws instead of silently falling back to bytecode.
func TestDirectExecNoFallback(t *testing.T) {
	ensureLoader()

	// 1. Metadata-wrapped name (^:dynamic), #inst literal (standalone and in
	// constant vector), local shadowing global macro (`amap`), parameter
	// shadowing global macro (`amap`), and nested `defn` (fn? constant).
	v := runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (reset-ir-direct-counts!)
      (binding [*ir-direct* true *ir-direct-threshold* 0]
        (eval (quote (defn ^:dynamic *d-dyn-fn* [x] (+ x 1))))
        (eval (quote (defn d-inst-fn []
                       [(inst? #inst "2010-11-12T18:14:15.666Z")
                        (= #inst "2010-11-12T18:14:15.666Z"
                           (first [#inst "2010-11-12T18:14:15.666Z"]))])))
        (eval (quote (defn d-shadow-let []
                       (let [amap {:x 42}]
                         (amap :x)))))
        (eval (quote (defn d-shadow-param [amap]
                       (amap :x))))
        (eval (quote (defn d-nested-defn []
                       [(defn d-nested-inner [] :ok)
                        (d-nested-inner)]))))
      [(*d-dyn-fn* 10)
       (binding [*d-dyn-fn* (fn [x] (+ x 100))] (*d-dyn-fn* 10))
       (d-inst-fn)
       (d-shadow-let)
       (d-shadow-param {:x 99})
       [(var? (first (d-nested-defn))) (second (d-nested-defn))]
       @*ir-direct-counts*]`)
	want := "[11 110 [true true] 42 99 [true :ok] {:direct 6 :fallback 0}]"
	if v.String() != want {
		t.Fatalf("no-fallback scenarios = %v, want %s", v, want)
	}

	// 2. Intentionally unlowerable defn must throw loudly under *ir-direct*
	// rather than falling back silently to bytecode.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (reset-ir-direct-counts!)
      (let [res (try
                  (binding [*ir-direct* true *ir-direct-threshold* 0]
                    (eval (quote (defn d-must-fail [] (unknown-ir-sym)))))
                  :unexpected-ok
                  (catch e
                    [:threw (some? (index-of (str e) "ir-direct: defn d-must-fail"))]))]
        [res @*ir-direct-counts*])`)
	if v.String() != "[[:threw true] {:direct 0 :fallback 0}]" {
		t.Fatalf("loud error check = %v, want [[:threw true] {:direct 0 :fallback 0}]", v)
	}
}

// TestDirectExecTieredHotness verifies pure-lg Tier-0 -> Tier-1 hotness
// promotion: cold calls run bytecode, threshold call promotes & swaps var
// root, loop bodies promote at call 1, recursive fns promote cleanly, and
// unlowerable tiered defns throw loudly on promotion without silent fallback.
func TestDirectExecTieredHotness(t *testing.T) {
	ensureLoader()

	// 1. Cold calls stay Tier-0 (:direct 0); threshold call promotes and swaps var root.
	v := runLispExpr(t, `
      (reset-ir-direct-counts!)
      (binding [*ir-direct* true *ir-direct-threshold* 5]
        (eval (quote (defn t-hot-inc [x] (+ x 1)))))
      (let [c0 @*ir-direct-counts*
            r1 (t-hot-inc 10)
            r2 (t-hot-inc 11)
            r3 (t-hot-inc 12)
            r4 (t-hot-inc 13)
            c4 @*ir-direct-counts*
            f4 t-hot-inc
            r5 (t-hot-inc 14)
            c5 @*ir-direct-counts*
            f5 t-hot-inc
            r6 (t-hot-inc 15)]
        [c0 c4 c5 (identical? f4 f5) [r1 r2 r3 r4 r5 r6]])`)
	want := "[{:direct 0 :fallback 0} {:direct 0 :fallback 0} {:direct 1 :fallback 0} false [11 12 13 14 15 16]]"
	if v.String() != want {
		t.Fatalf("tiered threshold promotion = %v, want %s", v, want)
	}

	// 2. defn with loop/loop* promotes on its 1st call even when threshold > 1.
	v = runLispExpr(t, `
      (reset-ir-direct-counts!)
      (binding [*ir-direct* true *ir-direct-threshold* 64]
        (eval (quote (defn t-hot-loop [n]
                       (loop [i 0 acc 0]
                         (if (< i n) (recur (+ i 1) (+ acc i)) acc))))))
      (let [before @*ir-direct-counts*
            res    (t-hot-loop 10)
            after  @*ir-direct-counts*]
        [before res after])`)
	want = "[{:direct 0 :fallback 0} 45 {:direct 1 :fallback 0}]"
	if v.String() != want {
		t.Fatalf("loop-form 1st-call promotion = %v, want %s", v, want)
	}

	// 3. Recursive fn promotes cleanly mid-recursion and yields exact result.
	v = runLispExpr(t, `
      (reset-ir-direct-counts!)
      (binding [*ir-direct* true *ir-direct-threshold* 10]
        (eval (quote (defn t-hot-fib [n]
                       (if (< n 2) n (+ (t-hot-fib (- n 1)) (t-hot-fib (- n 2))))))))
      (let [res (t-hot-fib 15)]
        [res @*ir-direct-counts*])`)
	want = "[610 {:direct 1 :fallback 0}]"
	if v.String() != want {
		t.Fatalf("recursive tiered promotion = %v, want %s", v, want)
	}

	// 4. Tiered promotion failure throws loudly rather than falling back silently to Tier-0.
	v = runLispExpr(t, `
      (require 'ir.direct-pipeline)
      (reset-ir-direct-counts!)
      (binding [*ir-direct* true *ir-direct-threshold* 2]
        (eval (quote (defn t-must-fail [x] (+ x 10)))))
      (let [ok1  (t-must-fail 1)
            orig ir.direct-pipeline/compile-form
            _    (alter-var-root (var ir.direct-pipeline/compile-form)
                                 (fn [_] (fn [_form _ns] (throw (ex-info "boom" {})))))
            res  (try
                   (t-must-fail 2)
                   :unexpected-ok
                   (catch e
                     [:threw (some? (index-of (str e) "ir-direct: defn t-must-fail"))])
                   (finally
                     (alter-var-root (var ir.direct-pipeline/compile-form) (fn [_] orig))))]
        [ok1 res @*ir-direct-counts*])`)
	want = "[11 [:threw true] {:direct 0 :fallback 0}]"
	if v.String() != want {
		t.Fatalf("tiered loud error check = %v, want %s", v, want)
	}
}
