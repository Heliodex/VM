# Blood rewrite: running log

For the final report. Add to it as the work goes on. Blood 0.0.30 (`#b47e811c`), Linux x86-64, clang 19.

## Layout

| | What | Run |
| --- | --- | --- |
| `machine/` | The machine of `../SPEC.md`, a Blood package | `blood test --release machine` |
| `p11/` | The tooling: the stages from the seed, finding files, the linker, the host of `io.Step`, the cache, tests and properties, writing values, the formatter's entry | `blood test --release p11` |
| `tool/` | The `p11` command, as `../fast/cmd/p11` | `cd tool && blood build -o /tmp/p11`, then `/tmp/p11 FILE.l3` |
| `cmd/` | A command for the timings of the machine: `seed`, `build`, `exec`, `time` | `cd cmd && blood build -o /tmp/p11b`, then from `Prototypes/11`: `/tmp/p11b seed` |
| `p11diff/` | Go: the Blood command against the Go one, on the examples, benchmarks, recorded cases, error cases and failing properties | from `Prototypes/11`: `go run ./blood/p11diff -go /tmp/p11go -blood /tmp/p11` |
| `p11perf/` | Go: times and peak memory of the two commands | from `Prototypes/11`: `go run ./blood/p11perf -go /tmp/p11go -blood /tmp/p11` |
| `gen-embedded.sh` | Writes `p11/embedded.blood`, the seed and the L3 library as text, after either changes (a test says so) | `sh gen-embedded.sh` |
| `perf/` | Go: times and peak memory of the Go tooling and the Blood one; `sample.py`, a sampler with gdb | its first lines |
| `run/` | A command that runs program files, for the comparisons | `cd run && blood build -o /tmp/run` |
| `diff/` | Go: the Blood machine against the Go one, on random programs and the benchmarks | from `Prototypes/11`: `go run ./blood/diff -run /tmp/run -random 20000` (`-stress`, `-bench`) |
| `hindsight/` | The hindsight measurement of `PLAN.md` | from `Prototypes/11`: `sh blood/hindsight/run.sh` |

## Effort

| Session | Stage | Wall time | Lines written | Notes |
| --- | --- | --- | --- | --- |
| 1 (2027-01-02, about 06:27–06:45 UTC) | 0: trial and plan | about 20 minutes | Blood 1,600 (spikes), Go 150, docs | Includes learning the language. The VM type-checked after one round of about 10 errors, and 11 of the 13 benchmarks ran right the first time. |
| 2 (2027-01-02, about 06:44–08:00 UTC) | 1: the machine, comparisons, hindsight | about 80 minutes, over 30 of them waiting on comparisons and timings | Blood 3,100 (machine) and 1,250 (tests and `run`), Go 2,400 (`diff`, `hindsight`, of which Go B 1,550) | Machine and ported tests committed after 16 minutes. The plan had said 2–3 h and 2,500–3,000 + 1,800 lines. |

| 3 (2027-01-02, about 08:00–09:30 UTC) | 2: load and self-compile; performance; hindsight again | about 90 minutes, some 40 of them waiting on timings and comparisons | Blood 1,050 (`p11`, `cmd`, tests) and about 250 in `machine/`, Go 500 (`perf`, Go B and hindsight) | The fixed point was reached at the first run, about 5 minutes in. The plan had said 1–3 h and 1,000–1,300 lines. |
| 4 (2027-01-02, about 09:15–10:40 UTC) | 3: the command | about 85 minutes, some 25 of them waiting on comparisons and timings | Blood 3,700 (about 200 of them tests), Go 820 (`p11diff`, `p11perf`) | The plan had said 3–4 h and 3,000–3,500 lines. |

How stage 3 went: the modules type-checked and the examples ran alike soon after. What the comparison then found, all the author's: the formatter dropped one type `i` where Go drops all that trail; output not yet written was lost when the input could not be read; `ReadAll` of given input (`run_on`, which only the timings use) got nothing. Four of the comparison's own error cases were stopped by the checker or by a stray `str.l3` before they reached what they were for, and agreed all the same; each case that is there for a message now says which words Go must say.

How stage 2 went: three rounds of type errors (the namespace is `heap`, not `machine.heap`; one view that escaped; a doc comment my own edit misplaced), then the seed came out byte for byte. One difference from Go was found later, by a new test: the loader did not say which files led to an error. The rest of the session was speed and memory.

How stage 1 went: the machine type-checked after four rounds of errors (about 20 in all, none about ownership but one: a `view` cloned where an owner was wanted). The first seven tests passed at their first run, and the first 2,000 random programs matched Go with no difference. Of the bugs found, all the author's:

- Waiting extra arguments were all moved to registers at each step and put back: quadratic. Found by a ported test (`every recursion ends in host_limit` timed out).
- Wrong expectations in two of the new tests (a program that called a map; a recursion that did not accumulate).

No bug was found by the differential runs after the tests passed.

## The design as built

As `PLAN.md`, with these choices:

- **The heap is a namespace of its own (`heap`)**, and handles have private fields, so no other code can make one. There is a type for each kind: `BlockRef`, `PapRef`, `MapRef`, `BytesRef`, `BigRef`. `Value` is 16 bytes.
- **Blocks and partial applications have no header** (since stage 2): the handle has the address and the length. A map node is six cells. A collected object's first cell becomes `Moved`.
- **Handles are addresses from a moving base**, not indices. A collection starts the new store where the old one ended (mod 2^32).
- **Collections happen only at safe points**, after an instruction that allocated has put its result in a register. Nothing that allocates collects.
- **Primitives are in the forms** (`Prim1`, `Prim2`, `Prim3`), so a wrong number of operands cannot be written.
- A `Program` is made only by `decode` or `Builder.finish`, both of which check it. The check is part of the compiler, one walk.
- A host holds `Held`s, slots in a root table with a serial number, never values.
- Limits: `stack`, `values` (new: the memory of values), `time_ns`, `calls` (new: deterministic, for fuzzing), `stress`.

## Safety: what is and is not guaranteed

**By the language**, with no `unsafe`, `extern` or `@overflow(wrap)` in `machine/`: no use after free, no double free, no aliased mutation, no data race; no out-of-bounds access and no silent integer overflow (traps).

**By types:** code outside `heap` cannot make or forge a handle, or read one kind of object as another. A form cannot have the wrong number of operands. A host cannot keep a value that a collection would move.

**Stale handles** (a value kept in a variable across a collection) are *not* prevented by the type checker: `Value` is `Copy`. What there is:

1. By construction: the collector is called from one function, `safepoint`, which the interpreter calls only when every wanted value is in a root. Allocation never collects, so primitives may hold handles freely. This rule is a convention inside `vm.blood`, `prim.blood` and `host.blood`, not checked.
2. Detected: a handle from before a collection is outside the new store's address range, so reading it traps (`bounds_check`). This is on in every build and costs one subtraction. Checked by hand with a scratch test, after 1 and after 100,000 collections (Blood tests cannot expect a trap, so it is not in the suite).
3. Not detected: after 2^32 cells have been allocated since the handle was made, the ranges may cover it again. A handle would have to be kept that long, which rule 1 excludes.
4. Exercised: every test of outcomes also runs with a collection after every allocating instruction, as do the fuzz target and `diff -stress`.

**Not guaranteed at all:**

- A trap ends the process. A bug in the machine cannot be caught by a host.
- A `Held` or `NodeId` used with another machine or builder than its own is not refused; it traps or gives a wrong value.
- Running out of the machine's own memory ends the process. The limit on values is looked at after a collection and before the large operations (`join`, `pack`, `mul`, `make`), so a run can pass it by what one instruction makes; the Vec growth and the collector's copy also take memory beside it.
- One long primitive (a huge multiplication or comparison) is not interrupted by the time limit.
- Map recursion is on the host stack. It is as deep as the tree, so logarithmic.
- The compiler is young; none of this holds beyond its being right.

## Differences from the Go machine

- Errors' messages are the same texts. Values, errors and the definitions in `at` matched on all compared programs.
- A `make` of constants is made once, when the program is loaded, as in Go (since stage 2).
- The stack is counted in the machine's own bytes (32 a waiting call, 16 a register), so the same limit allows a different depth.
- The limit on values is new. Its default is 4 GB.
- `call` of a named function with all or too few arguments has instructions of its own.

## Tests

19 test functions and 1 fuzz target of `fast/machine` are ported, as 32 tests and 1 fuzz target. Every case whose outcome is looked at runs twice, the second time collecting after every allocation, except those too large for that.

| Go | Blood |
| --- | --- |
| `TestApply` | `host apply`, `held values` |
| `TestBytesKeyed`, `TestBytesPrimitives`, `TestSliceToTheLength` | `bytes as keys`, `bytes primitives`, `comparisons of functions and maps` |
| `TestMillionDeep` | `a million deep values`, `a million deep form`, `a value a million deep is written`, `deep values through collections` |
| `TestDeepProgram` | `deep programs` |
| `FuzzProgram` | `fuzz programs` |
| `TestMagnitudes` | `magnitudes`, `constants round trip` |
| `TestSpecExamples`, `TestSpecRefusals` | `spec examples`, `spec refusals` |
| `TestSwitch` | `switch of the spec`, `fall out of a lookup`, `fall out of two switches`, `sparse switch`, `switch refusals` |
| `TestMapAgainstGo`, `TestMapRemoveAgainstGo` | `maps against std.Map` |
| `TestReaderRefuses`, `TestMapPrimitives`, `TestMutualRecursion`, `TestTopLevelValue`, `TestTopLevelValueThatDependsOnItself`, `TestLongFrames` | the same names in words |
| `TestStackCounted` | `every recursion ends in host_limit` (there is no second stack to compare the count with) |
| (none) | `integer arithmetic`, `limit on values`, `time limit`, `collect everywhere` |

The fuzz target, on the VM engine: 506 cases of 200 programs in 90 s, nothing found.

### Against the Go machine

`diff` generates random programs that mostly run (every form and primitive, typed at random with some wrong kinds, calls that are partial, full and extra, and loops), runs each on both machines and compares the value, or the error's message and the definitions it names.

| Programs | Blood machine | Differences |
| --- | --- | --- |
| 2,000 (seed 1), 40,000 (seeds 11 and 12) | as it is | none |
| 20,000 (seed 3) | collecting after every allocation | none; one stopped by the 20 s time limit (54 ms without stress, with Go's result: a large live set collected at each allocation is quadratic) |
| the 13 benchmarks | as it is | none |

About 62% end in an error (of 21 messages), 38% in a value. About 16% of generated programs do not end within Go's limits and are left out. A batch of 20,000 takes 7 minutes, nearly all of it waiting for the ones that do not end.

## Hindsight, early (after stage 1)

`sh blood/hindsight/run.sh 7`, on the benchmarks of `../l3/bench`. **A** is the Go machine (`fast/machine`) as it is; **B** is the Blood design written in Go (`hindsight/goB/vm.go.in`: the same instructions, 16-byte pointer-free values, heap, collector and checks), **C** the Blood machine. Best of 7, milliseconds, run only, on a shared 4-core machine. Go is what `go version` gives in the module (1.28rc1), with `GOGC=200` and no PGO; Blood 0.0.30 release.

| ms | A Go | B Go | C Blood | B, `-gcflags=-B` | C, wrapping | B/A | C/B |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| alloc | 333.4 | 328.8 | 211.2 | 287.7 | 228.2 | 0.99 | 0.64 |
| bytes | 653.0 | 854.3 | 590.7 | 741.8 | 534.3 | 1.31 | 0.69 |
| closures | 123.9 | 158.8 | 118.9 | 137.8 | 117.2 | 1.28 | 0.75 |
| deep | 865.1 | 356.1 | 293.0 | 347.4 | 293.2 | 0.41 | 0.82 |
| fib | 101.2 | 128.5 | 125.1 | 127.1 | 140.4 | 1.27 | 0.97 |
| integers | 232.1 | 82.5 | 87.3 | 79.0 | 89.7 | 0.36 | 1.06 |
| loop | 1831.8 | 1626.7 | 1320.1 | 1397.7 | 1266.0 | 0.89 | 0.81 |
| maps | 298.3 | 458.7 | 244.8 | 413.3 | 241.3 | 1.54 | 0.53 |
| partial | 201.2 | 272.0 | 196.2 | 230.1 | 199.7 | 1.35 | 0.72 |
| sort | 1294.9 | 2478.8 | 1806.9 | 2587.7 | 1671.7 | 1.91 | 0.73 |
| switch | 138.5 | 240.8 | 163.9 | 221.4 | 153.6 | 1.74 | 0.68 |
| text | 378.7 | 323.0 | 282.1 | 314.9 | 293.0 | 0.85 | 0.87 |
| walk | 310.4 | 171.3 | 136.6 | 181.8 | 133.5 | 0.55 | 0.80 |
| **geometric mean** | 351.9 | 348.7 | 266.6 | 324.8 | 265.3 | 0.99 | 0.76 |

Three full runs gave, for the geometric means, B/A 0.89, 0.95 and 0.99 and C/B 0.86, 0.79 and 0.76 (the first, of 5, with a less careful B). A and C moved by about 1%; B by up to 13%.

**Reading.**

- **The design is not a speedup in Go: B/A is about 1** (0.9 to 1.0). It is much faster where A's closures recurse on Go's stack or box integers (`deep`, `integers`, `walk`: B/A 0.35 to 0.55) and much slower on `sort`, `switch` and `maps` (1.5 to 1.9). The stage 0 spike's "Go / Blood 1.4" was not hindsight.
- **Blood is ahead of Go on the same design: C/B 0.76 to 0.86**, so on these programs the language and its compiler (LLVM) cost nothing and gain 15 to 25%. The largest gaps (`maps` 0.53, `alloc` 0.64, `switch` 0.68) are not explained. Neither B nor C has been tuned, and there is no sampling profiler on the Blood side. B is a straight transcription; its profile (`sort`) is the instruction loop and `append`'s copying.
- **The checks cost little:** Go without bounds checks is 0 to 7% faster than B; Blood with `@overflow(wrap)` on the interpreter's loop is under 1% faster than with overflow checks. The spike's micro-loop (overflow checks: 45%) does not carry over to real instructions.

### Memory

Peak resident memory of one run, MB (B keeps old heaps until Go's collector runs):

| | A | B | C |
| --- | ---: | ---: | ---: |
| fib, integers, loop, walk | 12–13 | 12–14 | 12 |
| alloc | 13 | 53 | 17 |
| bytes | 27 | 203 | 91 |
| closures, partial, switch | 12–13 | 52–56 | 14–21 |
| deep | 255 | 238 | 87 |
| maps | 14 | 76 | 30 |
| sort, text | 16 | 43–96 | 20–29 |

The Blood machine takes more than Go's on `bytes`, `maps` and others, and a third of it on `deep`. Stage 5 asks for "no worse than Go's": the heap's smallest sizes (8 MB of cells, 4 MB of data) and the two spaces held during a collection are the places to look. A recursion that never ends stops at the 1 GB stack limit with a peak of 1,042 MB, in 0.8 s.

## Stage 2: the self-compile

The Blood tooling compiles `../l3/compiler` from the committed seed to that seed, byte for byte (`p11/p11_tests.blood`). It runs all the stages in one machine with one heap (`Machine.add` and `select`), and the host reads their results where they are (`Machine.value` and `heap`), which nothing can move while it holds the heap. Not in it yet: the cache and `valuefmt` (the seed is programs, not values, so stage 2 needs neither), tests and properties, and the standard library in the binary (it is read from `fast/std`).

### What was optimised

Found with `perf/sample.py` and an instrumented copy that counts instructions and pairs. Self-compile, seconds and peak MB:

| Change | Time | Peak MB | Applies to Go? |
| --- | ---: | ---: | --- |
| as stage 1 left it | 2.67 | 112 | |
| a `make` of constants is one constant; fused instructions (`Move2`, `Cons`, `Field2`, `EqK`, `IfNil`, `IfFieldEqK`, `FieldSwitch`); a condition that is an `if` jumps from its branches. 227M instructions to 147M | 2.09 | 65 | A folds constants already. The rest is for a bytecode: ported to B. |
| `and`/`or` without jumps round the other branch | 2.00 | | B |
| blocks and partial applications have no header: the handle has the length. A list cell is 32 bytes, not 48 | 1.97 | | A's slices do this already. Ported to B. |
| a collection when twice the live cells are in use, not three times; the store reserved up to there; the to-space sized by what lived last | 2.00 | 50 | A's is `GOGC`. Ported to B. |

Tried and not kept: the program counter in a local (no change).

### Go and Blood

`go run ./blood/perf`, medians of 7 runs after one uncounted, each case in a process of its own, Go as `fast`'s `TestPerf` runs it (with its cache), Blood from a written program. 4 shared cores. **Go's times moved by up to 2 times between runs of the whole comparison, Blood's by a few per cent**, so both ends are given: three runs gave geometric means Go/Blood of 2.57, 1.84 and 2.59.

| | Go s | Blood s | Go / Blood | Go MB | Blood MB |
| --- | ---: | ---: | ---: | ---: | ---: |
| self | 3.0–3.6 | 1.98–2.01 | 1.5–1.8 | 60 | 50 |
| words | 0.47–0.71 | 0.31 | 1.5–2.3 | 40 | 56 |
| json | 0.27–0.37 | 0.22 | 1.2–1.7 | 39 | 101 |
| fib | 0.11 | 0.125 | 0.85 | 24 | 7 |
| deep | 0.94–1.03 | 0.23 | 4.1–4.6 | 270–350 | 41 |
| loop | 2.0–2.6 | 1.27 | 1.6–2.0 | 23 | 7 |
| alloc | 0.36–0.71 | 0.17 | 2.0–4.1 | 23 | 26 |
| maps | 0.35–0.58 | 0.20 | 1.7–2.9 | 24 | 26 |
| bytes | 0.85–1.29 | 0.40 | 2.1–3.2 | 26 | 40 |
| integers | 0.26–0.47 | 0.09 | 2.9–5.2 | 24 | 8 |
| closures | 0.16–0.24 | 0.10 | 1.6–2.3 | 23 | 18 |
| switch | 0.20–0.34 | 0.097 | 2.1–3.5 | 23 | 23 |
| sort | 1.6–2.7 | 1.13 | 1.4–2.4 | 24 | 26 |
| text | 0.46–0.57 | 0.23 | 2.0–2.5 | 23 | 22 |
| partial | 0.30–0.41 | 0.15 | 1.9–2.7 | 23 | 18 |
| walk | 0.39–0.67 | 0.14–0.17 | 2.8–4.0 | 23 | 7 |

### Memory

Blood's allocator here is glibc's. After the first large buffer is freed, glibc serves buffers up to that size from one heap, which fragments as the stores of a few sizes come and go. With `MALLOC_MMAP_THRESHOLD_=4194304` every large store is mapped and unmapped on its own:

| | self | words | json | deep | bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| default: s, MB | 2.00, 50 | 0.31, 56 | 0.22, 101 | 0.23, 41 | 0.41, 41 |
| threshold fixed: s, MB | 2.28, 32 | 0.36, 40 | 0.21, 45 | 0.28, 33 | 0.47, 21 |
| Go: MB | 60 | 40 | 39 | 300 | 26 |

So with it, peak memory is no worse than Go's (json 45 against 39 is the most), at about 10% of the time. It is left at the default. Setting it from inside would need `mallopt` through FFI. A store made of fixed-size pieces would likely get both; not tried.

A correction to the message of commit "the to-space is sized by what lived last time": `Vec.with_capacity` and `reserve` do **not** write what they reserve (checked with a small program). What made larger reservations cost memory was the fragmentation above.

### Where the code sits matters

`loop` takes 1.27 s in `cmd`'s binary and 1.90 s in `run`'s, repeatably, from the same machine's source. The likely cause is where the frame that the loop keeps writing ends up (on the stack, against the heap), but this was not established: there is no `perf` here to ask. `hindsight/` times C with `run`, so its `loop` is the slow one.

### Hindsight, again

`sh blood/hindsight/run.sh 7`, with Go B given the same improvements. Machine alone, best of 7, ms:

| | A Go | B Go | C Blood | B/A | C/B |
| --- | ---: | ---: | ---: | ---: | ---: |
| the 13 benchmarks, geometric mean | 371 | 302 | 234 | 0.82 | 0.77 |
| self-compile, time in the machine | 2,966 | 3,191 | 1,954 | 1.08 | 0.61 |

B's self-compile runs the stages in Go B and turns each result into Go's values and back for the Go tooling, and Go's collector pays for that inside B's time. With `P11_GOGC=1000`, which lets that garbage pile up, A was 2.51 s and B 2.49 s. So **on the self-compile the design gives Go nothing (B/A about 1), and the same design in Blood takes 0.61 to 0.78 of Go's time.** On the benchmarks the design is worth something since the improvements (B/A 0.82; it was about 1), mostly `deep`, `integers` and `walk`, and C/B stayed the same, 0.77.

Peak memory of the self-compile: A 74 MB, B 134 (both forms of the values at once: not comparable), C 50.

## Stage 3: the command

`tool/` takes the flags of Go's `p11` and does what it does. `p11diff` runs both on the same files, each with nothing kept and then twice with a cache, and compares output, errors, exit status and the file `-fmt` writes: **2,949 cases, no difference**. The cases are `../l3/programs`, `../l3/bench`, `../fast/testdata`, refusals and stops of each kind, input that is not UTF-8, closed and full outputs, and about 50 failing properties over every kind of type (the values, how they shrink, how they are written).

The differences that remain, none of which a case shows:

- Tests run on all processors; Go runs them one after another. The output has Go's order.
- So the tests that run at once share the limits on the stack and on values, and one that needs more than its share is run again alone. Without that, four endless recursions peaked at 3.9 GB.
- A test's time limit is of the clock, and the others run beside it.
- The stack is counted in this machine's bytes, so the same `-stack-mb` allows another depth. `-stack-mb` stops at 32 GB.
- Values may take 4 GB; Go has no limit. `GOGC` is not read.
- The cache is in the same folder, under keys and in formats of its own, and the folder and files have the usual permissions, not Go's 0700 and 0600.

### The two commands

`p11perf`, medians of 15 runs, 4 shared cores. "Kept": a second run, with the cache.

| | Go ms | Blood ms | Go MB | Blood MB |
| --- | ---: | ---: | ---: | ---: |
| `-h` | 1.7 | 0.5 | 7 | 6 |
| one test, nothing kept | 24 | 9 | 22 | 7 |
| one test, all kept | 5 | 2 | 6 | 6 |
| json tests, nothing kept | 180 | 99 | 28 | 20 |
| json tests, all kept | 10 | 4 | 6 | 7 |
| core tests, nothing kept | 274 | 144 | 42 | 18 |
| game tests, nothing kept | 762 | 430 | 40 | 61 |
| the checker's tests, nothing kept | 1,287 | 852 | 64 | 53 |
| the checker's tests, all kept | 48 | 30 | 19 | 13 |
| main of fib | 179 | 172 | 25 | 14 |
| main of loop | 1,938 | 1,319 | 36 | 16 |
| `-fmt-check` of the checker | 71 | 24 | 26 | 10 |

With slow tests the processors tell: 16 tests of 20 million steps each take Go 21 s, Blood 2.3 s (9.2 s on one core).

The binary is 1.3 MB against Go's 5.4, and builds in about 6 s.

## Blood so far

### Friction

1. **No recursive shared values.** This, refused by `blood check`:

   ```blood
   pub linear enum Value { Int(i64), Pair { cell: Shared<Cell> }, Nil }
   pub linear struct Cell { pub head: Value, pub tail: Value }
   pub fn cons(move head: Value, move tail: Value) -> Value {
       let c: Shared<Cell> = Shared.new<Cell>(Cell { head: move head, tail: move tail })
       Value.Pair { cell: move c }
   }
   ```

   `trait_impl: no impl of 'Portable' for 'T0'`. The message names neither the type nor the field that is not portable. With `Box<Cell>` it is accepted. In Go this is `type Value any` and nothing more.
2. **`Shared<T>` is `linear`.** A `Vec` of things that hold one needs `new_linear`, `push_linear`, and a consuming function at every exit.
3. **Stored functions cannot capture** (`fn(T) -> R`), so the Go machine's design (a closure per form) cannot be written. Capturing closures can only be passed straight down.
4. **No guaranteed tail calls**, no `become`.
5. **Deep recursion is a crash:** `blood crash: SIGSEGV (signal 11) ... (possible stack overflow)` at about 10⁶ small frames with the usual 8 MB stack. A clear message, but not catchable. So the compiler, as all walks, keeps its own stack of tasks; this was the largest change of shape from Go, and came out well.
6. **`??` after `try`:** `try v.pop() ?? x` is refused with ``??` needs an `Option`-shaped enum``. It is `v.pop() ?? x`. The message does not say to drop `try`. Met again in stage 1, in six places.
7. **`checked_add` fails** and does not give an `Option`: `(try i.checked_add(j)) is .Ok(s)`.
8. **Every mode at the call:** `f(mut [a, b])` even for a temporary.
9. **Tests and `run` build at `-O0` by default,** about 7 times slower for the VM.
10. **Out of memory** is reported as `blood trap: arena_out_of_memory in std.slice.to_vec`, with no arena in sight.
11. **Namespaces do not see their parents' or children's names**: `probe.heap.Value` must be written out even in `probe`. A top-level `namespace heap` gives the short `heap.Value`, and its private fields are then closed to the rest of the package, which is what was wanted.
12. **A closure's type cannot name a failure.** `each: heap.Value -> () fails Stop` is refused (`a closure type forwards fails E`), so the function needs a generic `<E>`; then a closure that does not fail leaves `E` unknown at the call (`type_argument`). A list walk with a callback became a function that gives the next item.
13. **`view T`.clone() is a view.** The owner is `.to_owned()`.
14. **A test cannot expect a trap.**
15. **`blood test --fuzz` needs `--engine vm`,** which refuses a test that provides host effects (`host effects require native execution`), so the time limit could not be fuzzed; a limit on calls was added. The VM is slow: about 1,000 programs a second.
16. **No bytes to and from `std.bigint`.** Magnitudes are converted by halving, with shifts.
17. Lint calls `let _ = try v.pop()` a swallowed failure; `truncate` says it better.

18. Stage 2: a `view` of a `str` slice passed on as a `str` is refused where the function keeps it (`view_escapes`), and the hint is clear.
19. A `defer` that closes a `linear` value that `fails` needs a `catch` that does something: `() ` alone is a lint finding.
20. No way to put a file into the binary (nothing like `include_str!` or `go:embed`), as far as the guide shows.
21. No control of the allocator, and the profiler's `--heap-live` gives only a total at exit.

22. Stage 3: a package named `cli` clashes with `std.cli`.
23. `test` is a keyword, so no field has that name.
24. The text of an `IoError` (the system's message) is had only by interpolating it, `"$e"`, and parts of it are then cut out of that text.
25. A function that provides `PoolTasks` must be `main`, a test, or hold `Tasks` itself, so threads cannot be made only where they are wanted without the whole chain saying so.
26. `std.path` has join, parent and normalize, but nothing like `filepath.Rel`; the few path functions were written here to match Go's exactly, as were its durations and `PCG`.

### Tools that were missing or broke

- `blood profile --lines` needs `perf`, and `--sample` needs `libprof.so`, which releases do not ship. So no sampling profile at all here; only `--static` (traps, spills, frame sizes) and `--asm` (good, with source lines).
- `blood profile .` says ``no definition named `.` ``; it wants the entry by name (`vm.main`), unlike `build`.
- `--pgo generate` fails at link, `cannot open .../libclang_rt.profile.a`. The machine lacks clang's runtime, but nothing says so before the linker.
- Backtraces of traps and crashes in built programs are raw addresses.
- No package for persistent maps (`blood pkg search persistent`: none). Written by hand, as in Go.

### Bugs in Blood

None found yet: no compiler crash, no miscompile, over about 11,000 lines of Blood (with the spikes). `--heap-live` reported a peak of 115 MB where the process's own was 94, which was not looked into.

### What is good, against Go

- `match` on `Value` and `Instr` is exhaustive, and payloads are typed. Go's `Value any` needs assertions and a `panic("a value of no kind")`.
- The typed value costs nothing against a hand-packed `u64`.
- Privacy by namespace is enough to make handles unforgeable.
- `mut` and `move` at calls show who writes what. The checker refused no correct code in the machine, and what it checks cost little here.
- Integer overflow traps by default, and a function can opt out.
- `std.bigint` is whole (with division) and in `std`.
- Failures in signatures (`fails { Stop }`) read better than the Go machine's `panic(stopRun{...})` and `recover`.
- A program written against the checker tends to be right: the linker, loader and driver gave the seed at their first run.
- Exhaustive `match` made the one change of representation (`Moved`, for headerless objects) a list of the six places to change.
- Borrowing shows that reading the heap from outside is safe: while a view of it is held, nothing can collect.
- Without tuning, the loop in Blood (LLVM) is ahead of the same loop in Go by a quarter or more.
- Tests run in parallel and the whole suite takes about 10 s to build and run.
- Stage 3: `par_map` closures may borrow the one compiled program, with no copy and nothing to get wrong; the checker is what says so.
- `blood guide`, `blood show SYM`, `blood map --sig` answer most questions without reading source. Diagnostics often give the fix, and several errors are reported at once.

### Less good, against Go

- No way to recover from a trap.
- The standard tools around the language (profiler, debugger) are far behind Go's: profiling needed a gdb script and a symbols build, where Go has `pprof` built in.
- Memory is harder to reason about than with Go's one knob: what a program peaks at depends on glibc.
- A `Vec` held in a struct is reached through the struct at each use; the interpreter's loop spills much.

## Packages added

None. Only `std` (`std.bigint`, `std.sys`, `std.time`, `std.bytes`, `std.num`, `std.rand` in tests).

## Open questions for the end

- Liking it, and against Go and Luau. After stage 3: generics, text and files were used in earnest and traits hardly. The tooling reads much as the Go does, longer where bytes and text meet and where failures are caught by kind. To judge at the end.
