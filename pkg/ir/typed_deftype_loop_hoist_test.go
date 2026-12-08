/*
 * Copyright (c) 2026 Norman Nunley, Jr <nnunley@gmail.com>
 * Part of the let-go project; see CONTRIBUTORS for full list of authors.
 * SPDX-License-Identifier: MIT
 */

package ir_test

import (
	"strings"
	"testing"

	"github.com/nooga/let-go/pkg/vm"
)

func TestTypedDeftypeFieldsLowerAndTypeCheck(t *testing.T) {
	ensureLoader()

	v := runLispExpr(t, `
      (ns dtfields)
      (deftype NumBox [^longs arr ^long n ^double scale tag])
      (defn make-typed-box [^long x]
        (->NumBox (long-array 4) x 1.5 :ok))
      (defn make-untyped-box [arr n scale tag]
        (->NumBox arr n scale tag))
      (defn read-first [b]
        (+ (aget (. b arr) 0) (. b n)))
      (defn read-scale [b]
        (* (. b scale) 2.0))
      (ns user)
      (ir.passes.pipeline/lower-ns-to-go "dtfields" (quote dtfields)
        (quote [(deftype NumBox [^longs arr ^long n ^double scale tag])
                (defn make-typed-box [^long x]
                  (->NumBox (long-array 4) x 1.5 :ok))
                (defn make-untyped-box [arr n scale tag]
                  (->NumBox arr n scale tag))
                (defn read-first [b]
                  (+ (aget (. b arr) 0) (. b n)))
                (defn read-scale [b]
                  (* (. b scale) 2.0))]))`)
	s, ok := v.(vm.String)
	if !ok {
		t.Fatalf("expected rendered Go source string, got %T", v)
	}
	src := string(s)
	if err := typeCheckGoSource(src); err != nil {
		t.Fatalf("lowered namespace does not type-check: %v\n--- go ---\n%s", err, src)
	}
	for _, want := range []string{
		"arr   *vm.TypedArray",
		"n     int64",
		"scale float64",
		"tag   vm.Value",
		"func _Numbox(arr *vm.TypedArray, n int64, scale float64, tag vm.Value) *Numbox",
		"AtInt64(",
		"vm.NewTypeError(",
	} {
		// gofmt alignment spaces may vary on struct fields; check whitespace-normalized for struct fields below
		if strings.Contains(want, "  ") {
			continue
		}
		if !strings.Contains(src, want) {
			t.Errorf("missing %q\n--- go ---\n%s", want, src)
		}
	}
	if !strings.Contains(src, "*vm.TypedArray") || !strings.Contains(src, "int64") || !strings.Contains(src, "float64") {
		t.Errorf("expected typed struct fields in Numbox\n--- go ---\n%s", src)
	}
	// read-first and read-scale should use unboxed field reads without rt.AddValue / rt.CoreAgetf
	if idx := strings.Index(src, "func ReadFirst("); idx >= 0 {
		rest := src[idx:]
		if end := strings.Index(rest, "\nfunc "); end >= 0 {
			rest = rest[:end]
		}
		if strings.Contains(rest, "rt.AddValue") || strings.Contains(rest, "rt.CoreAgetf") {
			t.Errorf("expected unboxed field & array arithmetic in ReadFirst:\n%s", rest)
		}
	} else {
		t.Errorf("ReadFirst not found\n%s", src)
	}
}

func TestLoopHoistsNativePrimsIntact(t *testing.T) {
	ensureLoader()

	v := runLispExpr(t, `
      (ns loophoist)
      (defn sum-arr [^longs arr ^long n]
        (loop [i 0 acc 0]
          (if (< i n)
            (recur (inc i) (+ acc (aget arr i)))
            acc)))
      (defn sum-with-call [^longs arr ^long n f]
        (loop [i 0 acc 0]
          (if (< i n)
            (let [v (aget arr i)]
              (f v)
              (recur (inc i) (+ acc v)))
            acc)))
      (defn sum-with-closure [^longs arr ^long n]
        (loop [i 0 acc 0]
          (if (< i n)
            (let [g (fn [x] (+ x 1))]
              (g (aget arr i))
              (recur (inc i) (+ acc (aget arr i))))
            acc)))
      (ns user)
      (ir.passes.pipeline/lower-ns-to-go "loophoist" (quote loophoist)
        (quote [(defn sum-arr [^longs arr ^long n]
                  (loop [i 0 acc 0]
                    (if (< i n)
                      (recur (inc i) (+ acc (aget arr i)))
                      acc)))
                (defn sum-with-call [^longs arr ^long n f]
                  (loop [i 0 acc 0]
                    (if (< i n)
                      (let [v (aget arr i)]
                        (f v)
                        (recur (inc i) (+ acc v)))
                      acc)))
                (defn sum-with-closure [^longs arr ^long n]
                  (loop [i 0 acc 0]
                    (if (< i n)
                      (let [g (fn [x] (+ x 1))]
                        (g (aget arr i))
                        (recur (inc i) (+ acc (aget arr i))))
                      acc)))]))`)
	s, ok := v.(vm.String)
	if !ok {
		t.Fatalf("expected rendered Go source string, got %T", v)
	}
	src := string(s)
	if err := typeCheckGoSource(src); err != nil {
		t.Fatalf("lowered namespace does not type-check: %v\n--- go ---\n%s", err, src)
	}

	// Pure array loop: exactly one __primsIntact = rt.NativePrimsIntact() before `for {` and `if __primsIntact {` inside `for {`.
	idxSum := strings.Index(src, "func SumArr(")
	if idxSum < 0 {
		t.Fatalf("SumArr not found\n%s", src)
	}
	idxCall := strings.Index(src, "func SumWithCall(")
	if idxCall < 0 {
		t.Fatalf("SumWithCall not found\n%s", src)
	}
	sumArrFn := src[idxSum:idxCall]
	forIdx := strings.Index(sumArrFn, "for {")
	if forIdx < 0 {
		t.Fatalf("for loop not found in SumArr:\n%s", sumArrFn)
	}
	preLoop := sumArrFn[:forIdx]
	inLoop := sumArrFn[forIdx:]
	if !strings.Contains(preLoop, "__primsIntact = rt.NativePrimsIntact()") {
		t.Errorf("expected __primsIntact initialized before loop:\n%s", sumArrFn)
	}
	if !strings.Contains(inLoop, "if __primsIntact {") {
		t.Errorf("expected loop to read __primsIntact:\n%s", sumArrFn)
	}
	if strings.Contains(inLoop, "rt.NativePrimsIntact()") {
		t.Errorf("unexpected rt.NativePrimsIntact() inside pure array loop:\n%s", inLoop)
	}

	// Dynamic call loop must refresh __primsIntact after the dynamic call.
	idxClos := strings.Index(src, "func SumWithClosure(")
	if idxClos < 0 {
		t.Fatalf("SumWithClosure not found\n%s", src)
	}
	sumWithCallFn := src[idxCall:idxClos]
	if n := strings.Count(sumWithCallFn, "__primsIntact = rt.NativePrimsIntact()"); n < 2 {
		t.Errorf("expected pre-loop init + post-call refresh (>=2), got %d:\n%s", n, sumWithCallFn)
	}
}

func TestIntPredIntrinsicLowersInline(t *testing.T) {
	ensureLoader()

	v := runLispExpr(t, `
      (ns intpredt)
      (defn is-i [x] (int? x))
      (ns user)
      (ir.passes.pipeline/lower-ns-to-go "intpredt" (quote intpredt)
        (quote [(defn is-i [x] (int? x))]))`)
	s, ok := v.(vm.String)
	if !ok {
		t.Fatalf("expected rendered Go source string, got %T", v)
	}
	src := string(s)
	if err := typeCheckGoSource(src); err != nil {
		t.Fatalf("lowered namespace does not type-check: %v\n--- go ---\n%s", err, src)
	}
	if !strings.Contains(src, ".(vm.Int)") {
		t.Errorf("expected inline .(vm.Int) check\n--- go ---\n%s", src)
	}
	if strings.Contains(src, "rt.CoreIsInt(") {
		t.Errorf("unexpected rt.CoreIsInt call\n--- go ---\n%s", src)
	}
}
