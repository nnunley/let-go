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
| **Binary/runtime size** | **15M** | 25M | 21M | 251M | 374M |

### Startup Time

| Runtime | Time |
|---|---|
| let-go | 6.8ms ± 0.1ms (1.0x) |
| let-go ir-direct | 7.5ms ± 0.1ms (1.1x) |
| let-go AOT | 6.8ms ± 0.1ms (1.0x) |
| **baseline v1.12.2** | **5.5ms ± 0.1ms** (0.8x) |
| babashka | 33.7ms ± 0.2ms (4.9x) |
| clojure JVM | 0.249s ± 0.002s (36.6x) |

### Peak Memory Usage (RSS)

| Workload | let-go | let-go ir-direct | let-go AOT | babashka | clojure JVM |
|---|---|---|---|---|---|
| startup (nil) | 18.3MB (1.0x) | 20.6MB (1.1x) | **18.0MB** (1.0x) | 33.0MB (1.8x) | 87.5MB (4.8x) |
| fib(35) | 19.7MB (1.0x) | 31.5MB (1.6x) | **19.3MB** (1.0x) | 83.3MB (4.2x) | 98.6MB (5.0x) |
| reduce 1M | **22.2MB** (1.0x) | 34.7MB (1.6x) | **22.2MB** (1.0x) | 65.2MB (2.9x) | 98.1MB (4.4x) |

### Performance

| Benchmark | let-go | let-go ir-direct | let-go AOT | baseline v1.12.2 | babashka | clojure JVM |
|---|---|---|---|---|---|---|
| fib | 1.884s ± 0.007s (1.00x) | 1.588s ± 0.006s (0.84x) | **94.4ms ± 1.1ms** (0.05x) | 1.996s ± 0.006s (1.06x) | 0.852s ± 0.006s (0.45x) | 0.421s ± 0.004s (0.22x) |
| loop-recur | 53.2ms ± 0.3ms (1.00x) | 48.4ms ± 4.5ms (0.91x) | **7.6ms ± 0.1ms** (0.14x) | 54.9ms ± 0.4ms (1.03x) | 50.2ms ± 0.3ms (0.94x) | 0.346s ± 0.003s (6.51x) |
| map-filter | 7.5ms ± 0.2ms (1.00x) | 20.1ms ± 0.2ms (2.69x) | 7.4ms ± 0.2ms (1.00x) | **5.6ms ± 0.1ms** (0.75x) | 33.5ms ± 0.4ms (4.49x) | 0.277s ± 0.003s (37.13x) |
| persistent-map | 15.0ms ± 0.3ms (1.00x) | 39.9ms ± 0.4ms (2.65x) | 14.3ms ± 0.3ms (0.95x) | **13.5ms ± 0.2ms** (0.89x) | 34.4ms ± 0.3ms (2.29x) | 0.367s ± 0.004s (24.39x) |
| reduce | 31.4ms ± 0.3ms (1.00x) | 43.9ms ± 0.6ms (1.40x) | 31.5ms ± 0.5ms (1.00x) | **28.9ms ± 0.2ms** (0.92x) | 45.3ms ± 0.7ms (1.44x) | 0.269s ± 0.002s (8.57x) |
| tak | 2.145s ± 0.016s (1.00x) | 1.958s ± 0.010s (0.91x) | **80.3ms ± 0.5ms** (0.04x) | 2.013s ± 0.009s (0.94x) | 0.969s ± 0.014s (0.45x) | 0.437s ± 0.004s (0.20x) |
| transducers | 38.1ms ± 0.3ms (1.00x) | 43.6ms ± 0.8ms (1.14x) | **35.6ms ± 0.3ms** (0.93x) | 37.6ms ± 0.7ms (0.99x) | 37.7ms ± 3.2ms (0.99x) | 0.282s ± 0.002s (7.40x) |

