---
status: active
last-verified: 2026-12-10
authoritative-for:
  - ir-direct-memory-overhead
human-verified:
---

# IR-Direct Memory Overhead & Startup Reduction Plan

## Measured Baseline (2026-12-09, Apple M3)

Running `benchmark/aot/ir-direct-run.lg map-filter` under `-tags "gogen_ir lg_profile" -memprofile` and comparing the full [`benchmark/run.sh`](../../benchmark/run.sh) suite ([`benchmark/results.md`](../../benchmark/results.md)):

- **CLI RSS (`benchmark/results.md`):**
  - `startup (nil)`: `20.6 MB` (`ir-direct`) vs `18.4 MB` (`let-go` bytecode)
  - `fib(35)`: `51.9 MB` vs `19.5 MB` (`2.7x`)
  - `reduce 1M`: `64.9 MB` vs `22.3 MB` (`2.9x`)
- **CLI wall-clock (`map-filter`):** `82.3 ms` (`ir-direct`) vs `7.4 ms` (`let-go` bytecode) — a `~75 ms` one-time load/compile floor.
- **Heap profile (`-inuse_space`, post-GC):** `23.4 MB` total live heap, `17.7 MB` (`76%`) retained inside `compiler.(*Context).compileMultiple`:
  - `7.17 MB` (`30.6%`): `vm.(*List).Cons` (parsed ASTs kept alive)
  - `2.61 MB` (`11.2%`): `vm.(*formSourceMap).Set` (global append-only AST map)
  - `3.10 MB` (`13.3%`): `vm.SourceMap` (`Add` + `NewSourceMap`)
  - `~3.1 MB`: `MakeFunc`, `Consts`, `CodeChunk`, `LocalVar` for compiled `ir.*` bytecode chunks
- **Total allocations (`-alloc_space`):** `62.2 MB`, `53.5 MB` (`86%`) from `compiler.(*Context).compileForm`.

**Root cause:**

1. `vm.FormSource` is a process-global `map[any]*SourceInfo` keyed by `*vm.List`/`*vm.Cons` pointers that never evicts, pinning parsed ASTs in memory forever after every `require`.
2. `(require 'ir.passes.pipeline)` reads, parses, macroexpands, and bytecode-compiles all `~20,500` lines of `ir.*` `.lg` source at runtime — even under `-tags gogen_ir`, where all `46` lowered packages are already compiled into Go and immediately override those vars on `ApplyGoOverrides`.
3. `ir.passes.pipeline` eagerly `:require`s Go-AOT lowering (~`6,600` lines across `ir.lower-go`, `ir.structurize`, `ir.passes.entry-frame`, `ir.passes.lambda-lift`) and bytecode lowering (`ir.lower`, `1,038` lines), none of which `*ir-direct*` executes.
4. `CompiledFn` retains the full `ir-fn` SSA graph indefinitely in case `get-boxed-code` lazily compiles the non-int fallback.

---

## Ordered 4-Phase Plan

### Phase 1 — Scoped + Weak-Pointer `vm.FormSource`

- Back `vm.FormSource` (`pkg/vm/source.go`) with Go `weak.Pointer[List]` and `weak.Pointer[Cons]` plus `runtime.AddCleanup` so dead AST keys are automatically deleted from the map when garbage-collected.
- Add compile-scoped `FormSourceMap` instances (`NewScopedFormSourceMap`) attached onto `vm.FormSource` for the lifetime of a `compiler.Context` `Compile` / `compileMultiple` call and detached on exit.
- In `quoteCompiler`, promote escaping quoted literal forms (via `vm.FormSource.Promote`) into the global weak `vm.FormSource` so `(meta '(a b))` preserves source coordinates while compile-only ASTs drop immediately.
- Reader-only calls (`read-string`, `read-data-string`) continue recording directly into the weak global `vm.FormSource`.

### Phase 2 — Precompiled Lazy IR Bundle (`DecodeBundle`) + Native-Only Namespace Fast-Path

- **Phase 2A (Priority — `DecodeBundle` for `ir.*`):**
  - Extend `cmd/lgbgen` to emit a second bundle (`pkg/rt/ir_compiled.lgb`) containing the `ir.*` pipeline namespaces encoded with `bytecode.EncodeBundleDeferrable`, keeping `pkg/rt/core_compiled.lgb` untouched so normal CLI cold-start remains within the `8 ms` boot budget.
  - Use a hybrid Option 3 distribution: keep default `lg` binaries at 0 byte overhead by loading `pkg/rt/ir_compiled.lgb` externally via read-only `mmap` when present (falling back cleanly to embedded `.lg` source), while embedding `ir_compiled.lgb` directly under `-tags gogen_ir`.
  - Decode `ir_compiled.lgb` lazily via `bytecode.DecodeBundle` ONLY when an `ir.*` namespace is actually required, materializing individual namespaces on demand via `NSChunk` (skipping the `.lg` reader, macroexpansion, `List` ASTs, `FormSource`, and compiler allocations).
- **Phase 2B (Native-Only NS Fast-Path under `-tags gogen_ir`):**
  - Register lightweight Go descriptors for pure-`defn` lowered `ir.*` namespaces so `-tags gogen_ir` can populate their vars directly from the already-linked `pkg/rt/core_go_lowered/ir/**` packages without decoding or executing bytecode chunks where unnecessary.

### Phase 3 — Decouple `ir.passes.pipeline` from Unused Backends

- Split Go AOT lowering orchestration (`ir.lower-go`, `ir.structurize`, `ir.passes.entry-frame`, `ir.passes.lambda-lift`) out of `ir.passes.pipeline` into `ir.passes.go-pipeline`, leaving thin lazy-requiring forwarders on `ir.passes.pipeline` for compatibility.
- Lazily require `ir.lower` only when `*target*` is `:bytecode`.
- `*ir-direct*` then loads only IR build/passes/direct execution (~`9,000` fewer lines of code).

### Phase 4 — Release Retained IR Graphs in `ir.direct`

- **Phase 4 — Release Retained IR Graphs in `ir.direct`**

  - Remove the retained `ir-fn` reference from `CompiledFn` (compiling boxed `FlatCode` up front in `arity-checked` and capturing only `fname` string in the `:else` error path) so large user namespaces do not pin SSA IR atoms after `arity-checked` returns.

---

## Measured Results (2026-12-10, Apple M3)

### Heap Progression (`benchmark/aot/ir-direct-run.lg map-filter`, `-tags "gogen_ir lg_profile"`)

| Stage | Live Heap (`inuse_space`) | Total Allocations (`alloc_space`) | Notes |
|---|---|---|---|
| Baseline (Phase 0) | `23.41 MB` | `62.2 MB` | `FormSource` + full `ir.*` source compile |
| Phase 1 (Scoped + Weak `FormSource`) | `13.06 MB` (`-44.2%`) | — | AST & `FormSourceMap` pinned entries eliminated |
| Phase 2A (Option 3 `ir_compiled.lgb` + `DecodeBundle`) | `9.47 MB` | `19.24 MB` | Default `build/lg` unchanged at `15 MB` (mmap); embedded under `gogen_ir` |
| Phase 2B (Native-only pure-`defn` `ir.*` fast-path) | `7.34 MB` | — | 11 pure-`defn` `ir.*` namespaces skip bytecode chunk load under `gogen_ir` |
| Phase 3 (Decouple `pipeline` & `inline` from backends) | `5.83 MB` | `13.39 MB` | `ir.passes.go-pipeline`, `ir.lower-go`, `ir.lower`, `ir.structurize` stay unloaded |
| Phase 4 (Drop retained `ir-fn` from `CompiledFn`) | **`5.83 MB`** (`-75.1%`) | **`16.09 MB`** (`-74.1%`) | SSA `ir-fn` graphs released immediately after compilation |

### Quiesced Benchmark Suite ([`benchmark/results.md`](../../benchmark/results.md))

Comparing `let-go ir-direct` before Phase 1 vs after Phase 4 against `let-go` (bytecode VM):

| Metric | Bytecode (`let-go`) | `ir-direct` Before | `ir-direct` After | Net Change |
|---|---|---|---|---|
| `fib(35)` Peak RSS | `19.7 MB` | `51.9 MB` | **`31.5 MB`** (`1.6x`) | **`-20.4 MB` (`-39%`)** |
| `reduce 1M` Peak RSS | `22.2 MB` | `64.9 MB` | **`34.7 MB`** (`1.6x`) | **`-30.2 MB` (`-47%`)** |
| `map-filter` CLI wall-clock | `7.5 ms` | `82.3 ms` | **`20.1 ms`** | **`4.1x` faster** |
| `fib` wall-clock | `1.884 s` | — | **`1.588 s`** (`0.84x`) | Faster than bytecode |
| `loop-recur` wall-clock | `53.2 ms` | — | **`48.4 ms`** (`0.91x`) | Faster than bytecode |
| `tak` wall-clock | `2.145 s` | — | **`1.958 s`** (`0.91x`) | Faster than bytecode |
| `reduce` wall-clock | `31.4 ms` | — | `43.9 ms` (`1.40x`) | Bounded by `~12 ms` load floor |
| `transducers` wall-clock | `38.1 ms` | — | `43.6 ms` (`1.14x`) | Bounded by `~12 ms` load floor |
| `persistent-map` wall-clock | `15.0 ms` | — | `39.9 ms` (`2.65x`) | Bounded by `~12 ms` load floor |

---

## Verification Gates

After each phase:
- Package unit & GC tests (`go test ./pkg/vm ./pkg/compiler ./pkg/resolver ./pkg/ir ./pkg/rt` and `-tags gogen_ir`).
- Generated lockstep checks (`make generate`, `make check-generated`, `make check-generated-manifest` when touching `.lg` sources or generators).
- Heap profile (`go run -tags "gogen_ir lg_profile" . -memprofile ... benchmark/aot/ir-direct-run.lg map-filter`) tracking post-GC `inuse_space` and total `alloc_space`.
- Full quiesced `benchmark/run.sh` comparison via `bench-baton` measuring `let-go ir-direct` RSS and wall-clock against current `let-go` bytecode.
