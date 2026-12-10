## Benchmark Results

### Methodology

All benchmarks use [hyperfine](https://github.com/sharkdp/hyperfine) with 3 warmup runs
and 10 timed runs per benchmark. Times shown are mean ± σ wall-clock time. Peak memory is
measured via `/usr/bin/time -l` (median of 3 runs).

**let-go**, **let-go ir-direct**, and **let-go AOT** run the identical fixture (`benchmark/aot/`):
- **let-go**: plain build executing bytecode on the VM.
- **let-go ir-direct**: `-tags gogen_direct` build loading `bench.<name>` under `*ir-direct* true` via `benchmark/aot/ir-direct-run.lg`, running the pure-`.lg` IR-direct VM (whose own runtime is lowered to Go).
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
| **Platform** | Go bytecode VM | IR-direct VM (`gogen_direct`) | IR-lowered native Go | GraalVM native | JVM (HotSpot) |
| **Binary/runtime size** | **15M** | 18M | 21M | 251M | 374M |

### Startup Time

| Runtime | Time |
|---|---|
| let-go | 7.2ms ± 0.2ms (1.0x) |
| let-go ir-direct | 7.3ms ± 0.1ms (1.0x) |
| **let-go AOT** | **7.0ms ± 0.1ms** (1.0x) |
| babashka | 34.3ms ± 0.5ms (4.8x) |
| clojure JVM | 0.257s ± 0.019s (35.7x) |

### Peak Memory Usage (RSS)

| Workload | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| startup (nil) | 18.6MB (1.0x) | 19.2MB (1.0x) | **18.1MB** (1.0x) | 33.0MB (1.8x) | 88.8MB (4.8x) |
| fib(35) | 19.5MB (1.0x) | 28.9MB (1.5x) | **19.3MB** (1.0x) | 83.3MB (4.3x) | 98.5MB (5.1x) |
| reduce 1M | **22.0MB** (1.0x) | 23.5MB (1.1x) | 22.1MB (1.0x) | 65.2MB (3.0x) | 98.3MB (4.5x) |

### Performance

| Benchmark | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| fib | 1.980s ± 0.167s (1.00x) | 1.422s ± 0.022s (0.72x) | **94.1ms ± 2.1ms** (0.05x) | 0.848s ± 0.004s (0.43x) | 0.422s ± 0.004s (0.21x) |
| loop-recur | 53.2ms ± 0.3ms (1.00x) | 55.0ms ± 0.6ms (1.03x) | **7.7ms ± 0.2ms** (0.15x) | 52.7ms ± 0.8ms (0.99x) | 0.352s ± 0.006s (6.62x) |
| map-filter | **7.4ms ± 0.1ms** (1.00x) | 8.0ms ± 0.3ms (1.08x) | 7.4ms ± 0.2ms (1.00x) | 34.9ms ± 0.7ms (4.71x) | 0.278s ± 0.002s (37.52x) |
| persistent-map | **14.9ms ± 0.3ms** (1.00x) | 15.6ms ± 0.4ms (1.05x) | 15.9ms ± 2.6ms (1.06x) | 38.7ms ± 2.3ms (2.59x) | 0.369s ± 0.002s (24.65x) |
| reduce | 32.1ms ± 0.5ms (1.00x) | 32.1ms ± 0.4ms (1.00x) | **31.7ms ± 0.3ms** (0.99x) | 45.8ms ± 0.6ms (1.43x) | 0.274s ± 0.006s (8.55x) |
| tak | 2.130s ± 0.007s (1.00x) | 1.967s ± 0.006s (0.92x) | **80.3ms ± 0.4ms** (0.04x) | 0.956s ± 0.016s (0.45x) | 0.438s ± 0.002s (0.21x) |
| transducers | 38.2ms ± 0.6ms (1.00x) | **33.0ms ± 0.4ms** (0.86x) | 35.6ms ± 0.4ms (0.93x) | 38.5ms ± 2.7ms (1.01x) | 0.287s ± 0.011s (7.53x) |

