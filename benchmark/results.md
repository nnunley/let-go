## Benchmark Results

### Methodology

All benchmarks use [hyperfine](https://github.com/sharkdp/hyperfine) with 3 warmup runs
and 10 timed runs per benchmark. Times shown are mean ± σ wall-clock time. Peak memory is
measured via `/usr/bin/time -l` (median of 3 runs).

**let-go**, **let-go ir-direct**, and **let-go AOT** run the identical fixture (`benchmark/aot/`):
- **let-go**: plain build executing bytecode on the VM.
- **let-go ir-direct**: `-tags gogen_ir` build loading `bench.<name>` under `*ir-direct* true` via `benchmark/aot/ir-direct-run.lg`, running the pure-`.lg` IR-direct VM (whose own runtime is lowered to Go).
- **let-go AOT**: `lg_bench`-tagged build (produced by `benchmark/aot/build.lg`) dispatching `(bench.<name>/run)` directly to Go-lowered fixture code.

Wall-clock includes binary startup and namespace load (plus `ir.passes.pipeline` / `ir.direct` load and compile time for `let-go ir-direct`). babashka and Clojure JVM run the plain `.clj` scripts, which contain the same workloads as the fixtures.

**baseline v1.12.2** is a binary built from that pinned release, running the same
driver + fixture as the VM leg. It exists because the VM, ir-direct, and AOT legs are built from
the working tree: a regression in shared runtime code moves them together, so internal ratios
stay flat and hide it. The baseline is the fixed reference that makes it visible.

Clojure JVM times include full JVM startup (~350-500ms) which dominates short benchmarks.

**System:** Darwin arm64, Apple M3

**Runtimes:**

| | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| **Version** | — | — | — | babashka v1.13.231 | Clojure CLI version 1.12.8.1686 |
| **Platform** | Go bytecode VM | IR-direct VM (`gogen_ir`) | IR-lowered native Go | GraalVM native | JVM (HotSpot) |
| **Binary/runtime size** | **15M** | 24M | 21M | 251M | 374M |

### Startup Time

| Runtime | Time |
|---|---|
| let-go | 7.3ms ± 0.2ms (1.0x) |
| let-go ir-direct | 8.0ms ± 0.1ms (1.1x) |
| let-go AOT | 7.3ms ± 0.2ms (1.0x) |
| **baseline v1.12.2** | **5.6ms ± 0.2ms** (0.8x) |
| babashka | 34.5ms ± 0.4ms (4.7x) |
| clojure JVM | 0.251s ± 0.003s (34.3x) |

### Peak Memory Usage (RSS)

| Workload | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| startup (nil) | 18.4MB (1.0x) | 20.6MB (1.1x) | **18.2MB** (1.0x) | 33.0MB (1.8x) | 88.4MB (4.8x) |
| fib(35) | **19.5MB** (1.0x) | 51.9MB (2.7x) | **19.5MB** (1.0x) | 83.4MB (4.3x) | 99.0MB (5.1x) |
| reduce 1M | 22.3MB (1.0x) | 64.9MB (2.9x) | **22.1MB** (1.0x) | 65.3MB (2.9x) | 93.9MB (4.2x) |

### Performance

| Benchmark | let-go | let-go ir-direct | let-go AOT | baseline v1.12.2 | babashka | clojure JVM |
|---|---|---|---|---|---|---|
| fib | 1.891s ± 0.007s (1.00x) | 1.662s ± 0.006s (0.88x) | **94.4ms ± 1.4ms** (0.05x) | 2.003s ± 0.014s (1.06x) | 0.857s ± 0.006s (0.45x) | 0.423s ± 0.003s (0.22x) |
| loop-recur | 53.2ms ± 0.3ms (1.00x) | 0.109s ± 0.003s (2.05x) | **7.7ms ± 0.1ms** (0.14x) | 55.9ms ± 1.7ms (1.05x) | 52.1ms ± 0.5ms (0.98x) | 0.354s ± 0.005s (6.67x) |
| map-filter | 7.4ms ± 0.1ms (1.00x) | 82.3ms ± 1.4ms (11.09x) | 7.5ms ± 0.1ms (1.01x) | **5.6ms ± 0.1ms** (0.76x) | 34.4ms ± 0.2ms (4.63x) | 0.278s ± 0.002s (37.51x) |
| persistent-map | 15.0ms ± 0.3ms (1.00x) | 0.103s ± 0.001s (6.90x) | 14.5ms ± 0.2ms (0.97x) | **13.6ms ± 0.2ms** (0.91x) | 35.8ms ± 0.4ms (2.39x) | 0.372s ± 0.009s (24.85x) |
| reduce | 31.8ms ± 0.4ms (1.00x) | 0.107s ± 0.005s (3.37x) | 31.8ms ± 0.5ms (1.00x) | **29.3ms ± 0.2ms** (0.92x) | 45.2ms ± 0.4ms (1.42x) | 0.272s ± 0.002s (8.55x) |
| tak | 2.160s ± 0.025s (1.00x) | 2.067s ± 0.025s (0.96x) | **82.5ms ± 0.4ms** (0.04x) | 2.118s ± 0.177s (0.98x) | 0.995s ± 0.022s (0.46x) | 0.517s ± 0.024s (0.24x) |
| transducers | 39.6ms ± 0.4ms (1.00x) | 0.115s ± 0.001s (2.90x) | **39.0ms ± 0.8ms** (0.99x) | 41.7ms ± 0.7ms (1.05x) | 43.6ms ± 0.8ms (1.10x) | 0.362s ± 0.027s (9.15x) |
