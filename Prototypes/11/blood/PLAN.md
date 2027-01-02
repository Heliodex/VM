# Prototype 11 in Blood: plan

Rewrite the Go of `../fast` (the machine, and the L3 tooling on it) in Blood, here in `blood/`. The compiler written in L3 (`../l3/compiler`) is not rewritten: both implementations run it from the same seed. This is stage 0: a trial and a plan. What it cost and what Blood is like to work in is in [`NOTES.md`](NOTES.md).

## The design

**A register bytecode VM, over a heap of its own with a copying collector, with no recursion on anything a program can make deep.**

- `Value` is a `@derive(Copy) enum` of 16 bytes: `Int(i64)`, `Nil`, and a handle (`u32`) for each other kind: `Big`, `Bytes`, `Block`, `Func`, `Pap`, `Map`. Every `match` on it is exhaustive.
- Blocks, partial applications and map nodes (a persistent AVL tree) are rows of cells in one `Vec`, a header and the items. Bytes are `(buffer, from, length)`, so a slice copies nothing. Big integers are `std.bigint.BigInt` in a store of their own.
- A Cheney copying collector: the roots are the register stack, the constants, the top-level values and the waiting arguments. It needs no recursion and handles every shape of value.
- A definition is compiled to three-address instructions over its frame's registers. Calls push a `Frame` on a `Vec`; tail calls reuse the registers; `switch` is a table and `fall` a jump.
- So depth is a number: the stack limit is a limit on frames and registers, and a program a million deep crashes nothing. The time limit is a check every so many calls. A limit on the *values'* memory becomes possible, which the Go machine cannot do.

Why not what Go does (a Go closure for each form): Blood's stored functions (`fn(T) -> R`) cannot capture, there is no guaranteed tail call, and native recursion past about a million frames is a SIGSEGV that the program cannot catch.

## What the spikes measured

(The spikes were removed in stage 1, when `machine/` replaced them. They are in git at `4dfef06`.)

`spikes/vm` is a whole machine but for limits and error places, about 1,500 lines. It reads the binary programs that `spikes/dump` makes from `../l3/bench` with the real compiler, so both machines run the same bytes, and all 13 give the same results. It also gives them with the collector made to run very often.

Milliseconds, best of 5, one run after the other on a shared 4-core x86-64 machine. Go: `go1.28rc1`, with `default.pgo`, `GOGC=200`. Blood: 0.0.30, `--release`, no PGO (it does not link here), integer overflow checked. Times are the run alone, without decoding or compiling. Repeats of Go moved by up to 20%.

| Benchmark | Go | Blood VM | Go / Blood |
| --- | ---: | ---: | ---: |
| fib | 96 | 116 | 0.83 |
| loop | 1739 | 1608 | 1.08 |
| alloc | 342 | 170 | 2.0 |
| maps | 290 | 194 | 1.5 |
| deep | 914 | 231 | 4.0 |
| bytes | 640 | 509 | 1.26 |
| closures | 132 | 92 | 1.4 |
| integers | 209 | 85 | 2.5 |
| partial | 204 | 162 | 1.26 |
| sort | 1402 | 1433 | 0.98 |
| switch | 155 | 143 | 1.08 |
| text | 350 | 276 | 1.27 |
| walk | 261 | 215 | 1.21 |
| **geometric mean** | | | **1.4** |

**This is not yet a measure of the language.** The two differ in design (bytecode and an own heap against closures and Go's collector). See "Hindsight" below.

Within Blood, on `spikes/micro` (200 million instructions of a four-instruction loop):

| | ms |
| --- | ---: |
| `enum` values, `match` dispatch | 385–392 |
| 8-byte tagged `u64` behind a private field | 393–399 |
| dispatch through stored `fn` values | 430–440 |
| `enum` values, `@overflow(wrap)` | 269 |
| the same loop in Go (`spikes/microgo`) | 295 |

So the typed 16-byte value costs nothing here, `match` beats function pointers, and on this loop the gap to Go was Blood's overflow checks.

In the VM itself, one change mattered: moving the rare paths (general calls, returns with arguments waiting) out of the instruction loop gained 10–45%.

## Rejected

| Option | Why |
| --- | --- |
| `Shared<T>` (atomic reference counts) | A value type that holds `Shared` of itself is refused (`no impl of Portable`), and `Shared` is `linear`: every copy and drop would be written by hand. |
| Recursive `enum` with `Box` | Owned uniquely, so sharing a list is copying it: `O(n)` where L3 needs `O(1)`. |
| Arenas (`provide std.mem.Arena`) per run or region | Frees nothing inside a long tail loop, which must run in bounded memory. |
| Reference counting by hand in an index arena | No cycles to worry about, but every instruction counts, a missed count is a silent bug, and deep drops need a worklist anyway. |
| A tree walker over a node arena | Recursive, so deep programs segfault; with its own stack it is a bytecode VM with worse instructions. Not measured. |
| Closures or threaded code with stored `fn` | No captures; function pointers measured 10% slower than `match`. |
| 8-byte tagged values | No gain in the micro-benchmark; would shorten integers to 63 bits. To try again if profiles of the real machine show copies. |
| SIMD, effects and layers in the core loop | Nothing there for them to do. |

## Stages

Estimates are of this agent's working time, with lines of Blood. They are rough: the only data is stage 0, about 1,800 lines in about 20 minutes, and spike code is far easier than finished code.

| | Stage | Done when | Lines | Time |
| --- | --- | --- | --- | --- |
| 1 | **The machine**, `blood/machine/`: values, checks of a program, iterative decode and encode, compiler, VM, collector, maps, limits (stack, time, and memory), error places, `Apply` for a host | its tests, ported from `../fast/machine` (19 tests, 1 fuzz), pass, with a mode that collects at every allocation | 2,500–3,000 and 1,800 of tests | 2–3 h |
| 2 (done) | **Load and self-compile**: read `testdata/l3seed.p11` (its programs; `valuefmt` is only the cache's, so it moves to stage 3), link, find and load files, act out `io.Step` | the seed compiles `../l3/compiler` to itself, byte for byte the committed seed | 1,000–1,300 | 1–3 h |
| 3 (done) | **The command**: `p11`'s flags, the cache, the test runner on all processors, properties, generators and shrinking, writing values, the formatter's entry | `p11` in Blood runs every program of `../l3/programs` as the Go one does | 3,000–3,500 | 3–4 h |
| 4 | **Test parity** | the table below | 10,000–13,000 of tests | 4–7 h |
| 5 | **Performance** | profiles show no cheap gain; peak memory no worse than Go's | small | 2–4 h |
| 6 | **Hindsight** (below) and the report | | Go, in a scratch copy | 1–3 h |

In all, 13 to 24 hours of agent work, likely over several sessions.

Layout: a Blood workspace in `blood/` with packages `machine` (knows nothing of L3), `p11` (the tooling) and `cmd`. Tests run with `blood test --release`: the default `-O0` build is about 7 times slower.

## What test parity means

Parity: **every Go test function in `../fast` has a Blood test over the same cases that passes, or is listed here with its replacement.** 115 tests and 3 fuzz targets, 15,000 lines. The behaviour to match is what is observable: results, refusals and their line and column, what `main` writes, exit status, and the binary format. Texts of machine error messages need not match (`SPEC.md` does not specify them).

| Go test files (`fast/`) | How they carry over |
| --- | --- |
| `arms bar chain checkif checkline compared compiles const cycle errors fieldmark group guard ifline interp joined limit list map mark nested operator pipe pun shadow sign str strpat tail trace unit unused` | Tables of L3 source and expected outcome: ported case for case. A script can carry most of the tables over. Where a case is checked against Go itself (`str`'s UTF-8), against `std.text`. |
| `programs expect` | The same files are read: `../l3/programs` and `testdata/l3expect/*.jsonl` (`std.json`). |
| `seed` | The fixed point of stage 2. |
| `format formatter formatch laid valuefmt` (with `FuzzValue`) | Ported; `blood test --fuzz` for the fuzz target. |
| `property runtests cache deep stack act host apply` | Ported. Subprocess tests use `std.sys.Process`; temporary folders `std.r#test.TempDir`. |
| `gen crash` (with `FuzzL3Compile`) | The generator of random programs (1,500 lines) is ported, seeded by `std.rand`. Its programs differ from Go's, so what holds of them is what is kept. |
| `machine/*` | Stage 1. `spec number switch table bytes apply rest show` port as they are. `deep` ports. `counted` (`TestStackCounted`: counted bytes against Go's real stack) has no counterpart: replaced by tests that each shape of recursion ends in `host_limit` and that peak memory stays under a bound. |
| `cmd/p11/cache_test.go` | Ported, on the Blood binary. |

What cannot carry over, and what replaces it:

| | Replacement |
| --- | --- |
| `same_test.go`: Prototype 10 as a second implementation | Go's Prototype 11 is the second implementation. One test runs both binaries over the recorded, example and generated programs and compares output, errors and status (`std.sys.Process`). Add a fuzz of random machine programs run on both. This is stronger than the comparison with Prototype 10, as no differences are meant. |
| `pgo_test.go` (Go's PGO profile) | Dropped, unless PGO can be made to link. |
| `measure_test.go`, `perf_test.go`, `bench_test.go` (Go's allocator counters, `testing.B`) | `blood bench` and a script that runs both binaries on the same benchmarks: time and peak memory. |
| `parallel_test.go` (a helper for `t.Parallel`) | `blood test` runs tests in parallel itself. |

## Hindsight

How much of a speedup is from Blood, and how much from writing it a second time knowing the answers? Measure by writing the Blood design in Go:

1. In a scratch copy of `fast/machine`, put this design: the same instructions, the same pointer-free 16-byte value, the same heap and collector, the same superinstructions. Go's collector does not scan a `[]Value` without pointers, so the design carries over fully, without `unsafe`.
2. Time three machines on the same bytes: Go as it is (A), Go with the Blood design (B), Blood (C). **B/A is hindsight and design; C/B is the language and its compiler.**
3. Keep B and C close: port changes both ways while stage 5 goes on, and report them apart. Build Go also with bounds checks off (`-gcflags=-B`) and Blood with `@overflow(wrap)` on the loop, once, to say what the checks cost each.

Do it once early (after stage 1, on the benchmarks) and once at the end (with the self-compile).

## Risks

1. **The collector is ours.** A handle held in a local across an allocation is stale after a collection. Blood's checker does not see it: memory stays safe, but the program reads a wrong value. The rule ("make room, then read") must be kept by hand. Mitigate with the collect-always mode in the tests, and by separate types for heap cells and values.
2. **Self-compile performance** is unmeasured. It allocates far more than the benchmarks, and uses `Apply`.
3. **Blood is pre-alpha** (0.0.30). No compiler bug so far, but 1,800 lines is little. Compile times and diagnostics at 10,000 lines are unknown.
4. **A trap ends the process.** A bounds or overflow trap from a bug in the VM cannot be caught by the test runner or by `p11`, as Go's `recover` can. Stack overflow in the tooling (which is recursive in places) is a SIGSEGV.
5. **Profiling is thin here:** no `perf`, and `libprof.so` is not shipped, so there is no sampling profile.
