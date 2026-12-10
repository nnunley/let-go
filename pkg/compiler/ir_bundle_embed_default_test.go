//go:build !gogen_ir

package compiler

import (
	"testing"

	"github.com/nooga/let-go/pkg/rt"
)

func TestIRBundleNotEmbeddedInDefaultBuild(t *testing.T) {
	if len(rt.IRCompiledLGB) != 0 {
		t.Fatalf("expected IRCompiledLGB empty in default build, got %d bytes", len(rt.IRCompiledLGB))
	}
}
