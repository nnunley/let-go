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

func TestIntSwitchLowersAndTypeChecks(t *testing.T) {
	ensureLoader()

	v := runLispExpr(t, `
      (ns iswt)
      (defn dispatch [^long op ^long x]
        (cond
          (= op 0) (+ x 1)
          (= op 1) (- x 1)
          (= op 2) (* x 2)
          :else 0))
      (ns user)
      (ir.passes.pipeline/lower-ns-to-go "iswt" (quote iswt)
        (quote [(defn dispatch [^long op ^long x]
                  (cond
                    (= op 0) (+ x 1)
                    (= op 1) (- x 1)
                    (= op 2) (* x 2)
                    :else 0))]))`)
	s, ok := v.(vm.String)
	if !ok {
		t.Fatalf("expected rendered Go source string, got %T", v)
	}
	src := string(s)
	if err := typeCheckGoSource(src); err != nil {
		t.Fatalf("lowered namespace does not type-check: %v\n--- go ---\n%s", err, src)
	}
	for _, want := range []string{
		"switch arg0 {",
		"case 0:",
		"case 1:",
		"case 2:",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q\n--- go ---\n%s", want, src)
		}
	}
}

func TestIntSwitchInsideLoopLowersToForSwitch(t *testing.T) {
	ensureLoader()

	v := runLispExpr(t, `
      (ns iswtloop)
      (defn step-loop [^long pc ^long acc]
        (loop [pc pc acc acc]
          (let [op (bit-and pc 3)]
            (cond
              (= op 0) acc
              (= op 1) (recur (+ pc 1) (+ acc 10))
              (= op 2) (recur (+ pc 2) (+ acc 20))
              :else    (recur (+ pc 1) acc)))))
      (ns user)
      (ir.passes.pipeline/lower-ns-to-go "iswtloop" (quote iswtloop)
        (quote [(defn step-loop [^long pc ^long acc]
                  (loop [pc pc acc acc]
                    (let [op (bit-and pc 3)]
                      (cond
                        (= op 0) acc
                        (= op 1) (recur (+ pc 1) (+ acc 10))
                        (= op 2) (recur (+ pc 2) (+ acc 20))
                        :else    (recur (+ pc 1) acc)))))]))`)
	s, ok := v.(vm.String)
	if !ok {
		t.Fatalf("expected rendered Go source string, got %T", v)
	}
	src := string(s)
	if err := typeCheckGoSource(src); err != nil {
		t.Fatalf("lowered namespace does not type-check: %v\n--- go ---\n%s", err, src)
	}
	if strings.Contains(src, "goto ") {
		t.Errorf("unexpected goto fallback in structured loop+switch\n--- go ---\n%s", src)
	}
	for _, want := range []string{
		"_loop",
		"for {",
		"switch op {",
		"case 0:",
		"break _loop",
		"case 1:",
		"case 2:",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q\n--- go ---\n%s", want, src)
		}
	}
}
