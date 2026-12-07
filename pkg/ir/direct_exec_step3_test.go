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

// TestDirectExecStep3EdgeCases verifies flat self-call spill beyond pooled stack
// capacity, dynamic var rebinding via alter-var-root on a recursive direct fn,
// and unboxed count/nth intrinsics across bytecode and *ir-direct*.
func TestDirectExecStep3EdgeCases(t *testing.T) {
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
	// fast path safely when the var's current fn changes.
	v = runLispExpr(t, `
      (require 'ir.passes.pipeline 'ir.direct)
      (binding [*ir-direct* true]
        (eval (quote (defn d-rebind-target [n]
                       (if (<= n 0) 0 (+ 10 (d-rebind-target (- n 1))))))))
      (let [before (d-rebind-target 3)]
        (alter-var-root (var d-rebind-target) (fn [orig] (fn [n] (+ n 100))))
        (let [after (d-rebind-target 3)]
          [before after]))`)
	if v.String() != "[30 103]" {
		t.Fatalf("alter-var-root recursive guard = %v, want [30 103]", v)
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
}
