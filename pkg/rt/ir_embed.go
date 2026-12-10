//go:build gogen_ir && !bootstrap && !js && !wasip1

package rt

import _ "embed"

//go:embed ir_compiled.lgb
var IRCompiledLGB []byte
