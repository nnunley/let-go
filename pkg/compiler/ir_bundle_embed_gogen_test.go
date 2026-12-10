//go:build gogen_ir && !bootstrap && !js && !wasip1

package compiler

import (
	"testing"

	"github.com/nooga/let-go/pkg/rt"
)

func TestIRBundleEmbeddedInGogenIRBuild(t *testing.T) {
	if len(rt.IRCompiledLGB) == 0 {
		t.Fatal("expected IRCompiledLGB populated under -tags gogen_ir")
	}
}
