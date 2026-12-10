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

Clojure JVM times include full JVM startup (~350-500ms) which dominates short benchmarks.

**System:** Darwin arm64, Apple M3

**Runtimes:**

| | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| **Version** | — | — | — | babashka v1.13.231 | rlwrap: warning: Your terminal 'dumb' is not fully functional, expect some problems.
warnings can be silenced by the --no-warnings (-n) option
Clojure CLI version 1.12.8.1686 |
| **Platform** | Go bytecode VM | IR-direct VM (`gogen_ir`) | IR-lowered native Go | GraalVM native | JVM (HotSpot) |
| **Binary/runtime size** | **15M** | 25M | 21M | 251M | 374M |

### Startup Time

| Runtime | Time |
|---|---|
| let-go | 7.4ms ± 0.2ms (1.0x) |
| let-go ir-direct | 8.2ms ± 0.2ms (1.1x) |
| **let-go AOT** | **7.4ms ± 0.2ms** (1.0x) |
| babashka | 36.3ms ± 0.5ms (4.9x) |
| clojure JVM | 0.255s ± 0.002s (34.5x) |

### Peak Memory Usage (RSS)

| Workload | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| startup (nil) | 18.1MB (1.0x) | 20.9MB (1.2x) | **17.9MB** (1.0x) | 33.0MB (1.8x) | 88.2MB (4.9x) |
| fib(35) | 19.5MB (1.0x) | 31.0MB (1.6x) | **19.4MB** (1.0x) | 83.3MB (4.3x) | 97.9MB (5.0x) |
| reduce 1M | **22.1MB** (1.0x) | 25.5MB (1.2x) | 22.2MB (1.0x) | 65.2MB (3.0x) | 98.5MB (4.5x) |

### Performance

| Benchmark | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| fib | 1.885s ± 0.027s (1.00x) | 1.570s ± 0.007s (0.83x) | **94.6ms ± 1.8ms** (0.05x) | 0.855s ± 0.006s (0.45x) | 0.424s ± 0.006s (0.23x) |
| loop-recur | 53.8ms ± 0.6ms (1.00x) | 48.2ms ± 0.6ms (0.90x) | **7.9ms ± 0.2ms** (0.15x) | 52.6ms ± 0.6ms (0.98x) | 0.358s ± 0.006s (6.65x) |
| map-filter | 7.8ms ± 0.1ms (1.00x) | 8.5ms ± 0.1ms (1.10x) | **7.6ms ± 0.2ms** (0.97x) | 36.6ms ± 3.0ms (4.69x) | 0.279s ± 0.001s (35.84x) |
| persistent-map | 15.4ms ± 0.3ms (1.00x) | 16.3ms ± 0.4ms (1.06x) | **14.7ms ± 0.2ms** (0.96x) | 36.3ms ± 0.6ms (2.36x) | 0.373s ± 0.006s (24.25x) |
| reduce | 32.0ms ± 0.3ms (1.00x) | 32.6ms ± 0.4ms (1.02x) | **31.8ms ± 0.3ms** (0.99x) | 47.0ms ± 1.0ms (1.47x) | 0.276s ± 0.006s (8.62x) |
| tak | 2.151s ± 0.010s (1.00x) | 1.951s ± 0.018s (0.91x) | **81.9ms ± 1.6ms** (0.04x) | 0.969s ± 0.011s (0.45x) | 0.440s ± 0.003s (0.20x) |
| transducers | 38.3ms ± 0.3ms (1.00x) | **33.9ms ± 0.3ms** (0.88x) | 36.2ms ± 0.5ms (0.94x) | 37.3ms ± 0.6ms (0.97x) | 0.285s ± 0.002s (7.43x) |

