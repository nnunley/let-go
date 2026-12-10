/*
 * Copyright (c) 2026 let-go contributors
 * SPDX-License-Identifier: MIT
 */

package rt

import (
	"os"
	"path/filepath"
	"sync"
)

var (
	irBundleOnce sync.Once
	irBundleData []byte
)

// LoadIRCompiledLGB returns the precompiled ir_compiled.lgb bundle bytes when
// available. Under -tags gogen_ir it returns the embedded .rodata slice;
// otherwise it checks LG_IR_BUNDLE (or "none"/"0" to disable), sibling of the
// running executable, and repo pkg/rt/ir_compiled.lgb via read-only mmap so the
// bundle stays off the Go heap. Returns nil if no precompiled bundle is found.
func LoadIRCompiledLGB() []byte {
	if len(IRCompiledLGB) > 0 {
		return IRCompiledLGB
	}
	irBundleOnce.Do(func() {
		if env := os.Getenv("LG_IR_BUNDLE"); env != "" {
			if env == "none" || env == "0" {
				return
			}
			if data, ok := mapReadOnlyFile(env); ok {
				irBundleData = data
			}
			return
		}
		var candidates []string
		if exe, err := os.Executable(); err == nil {
			exeDir := filepath.Dir(exe)
			candidates = append(candidates,
				filepath.Join(exeDir, "ir_compiled.lgb"),
				filepath.Join(exeDir, "..", "pkg", "rt", "ir_compiled.lgb"),
			)
		}
		if wd, err := os.Getwd(); err == nil {
			dir := wd
			for range 5 {
				candidates = append(candidates, filepath.Join(dir, "pkg", "rt", "ir_compiled.lgb"))
				parent := filepath.Dir(dir)
				if parent == dir {
					break
				}
				dir = parent
			}
		}
		for _, p := range candidates {
			if data, ok := mapReadOnlyFile(p); ok {
				irBundleData = data
				return
			}
		}
	})
	return irBundleData
}
