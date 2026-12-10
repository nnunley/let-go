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
| **let-go** | **6.9ms ± 0.2ms** (1.0x) |
| let-go ir-direct | 7.3ms ± 0.2ms (1.1x) |
| let-go AOT | 6.9ms ± 0.1ms (1.0x) |
| babashka | 35.1ms ± 0.4ms (5.1x) |
| clojure JVM | 0.248s ± 0.002s (35.9x) |

### Peak Memory Usage (RSS)

| Workload | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| startup (nil) | 18.0MB (1.0x) | 19.3MB (1.1x) | **17.9MB** (1.0x) | 33.0MB (1.8x) | 87.9MB (4.9x) |
| fib(35) | **19.4MB** (1.0x) | 28.4MB (1.5x) | 19.5MB (1.0x) | 83.3MB (4.3x) | 97.9MB (5.0x) |
| reduce 1M | 22.5MB (1.0x) | 23.3MB (1.0x) | **22.2MB** (1.0x) | 65.2MB (2.9x) | 99.7MB (4.4x) |

### Performance

| Benchmark | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| fib | 1.952s ± 0.190s (1.00x) | 1.061s ± 0.022s (0.54x) | **94.1ms ± 2.9ms** (0.05x) | 0.853s ± 0.007s (0.44x) | 0.431s ± 0.005s (0.22x) |
| loop-recur | 53.7ms ± 0.5ms (1.00x) | 48.3ms ± 0.8ms (0.90x) | **7.8ms ± 0.4ms** (0.14x) | 52.6ms ± 0.4ms (0.98x) | 0.356s ± 0.004s (6.63x) |
| map-filter | **7.6ms ± 0.1ms** (1.00x) | 7.8ms ± 0.2ms (1.03x) | 7.8ms ± 0.3ms (1.04x) | 34.9ms ± 0.5ms (4.62x) | 0.294s ± 0.047s (38.97x) |
| persistent-map | 14.9ms ± 0.1ms (1.00x) | 15.7ms ± 0.3ms (1.05x) | **14.9ms ± 0.2ms** (0.99x) | 37.1ms ± 0.6ms (2.49x) | 0.371s ± 0.004s (24.86x) |
| reduce | 31.9ms ± 0.2ms (1.00x) | 32.5ms ± 0.7ms (1.02x) | **31.8ms ± 0.6ms** (1.00x) | 45.7ms ± 0.5ms (1.43x) | 0.274s ± 0.002s (8.58x) |
| tak | 2.138s ± 0.011s (1.00x) | 1.492s ± 0.014s (0.70x) | **80.2ms ± 0.3ms** (0.04x) | 0.963s ± 0.010s (0.45x) | 0.442s ± 0.005s (0.21x) |
| transducers | 38.7ms ± 0.9ms (1.00x) | **33.2ms ± 0.4ms** (0.86x) | 36.3ms ± 0.5ms (0.94x) | 37.1ms ± 0.4ms (0.96x) | 0.285s ± 0.004s (7.36x) |

