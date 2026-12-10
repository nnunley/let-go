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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
      (binding [*ir-direct* true]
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
