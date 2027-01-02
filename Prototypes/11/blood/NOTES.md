# Blood rewrite: running log

For the final report. Add to it as the work goes on. Blood 0.0.30 (`#b47e811c`), Linux x86-64, clang 19.

## Effort

| Session | Stage | Wall time | Lines written | Notes |
| --- | --- | --- | --- | --- |
| 1 (2027-01-02, about 06:27–06:45 UTC) | 0: trial and plan | about 20 minutes | Blood 1,600 (`spikes/vm`, `spikes/micro`), Go 150 (`spikes/dump`, `spikes/microgo`), docs | Includes learning the language. The VM type-checked after one round of about 10 errors, and 11 of the 13 benchmarks ran right the first time. |

Bugs in the VM spike, all the author's: a call in tail position that gave a partial application fell through to the next instruction; and the spike first copied on `slice`, which ran `walk` out of memory. Neither was a memory error.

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
5. **Deep recursion is a crash:** `blood crash: SIGSEGV (signal 11) ... (possible stack overflow)` at about 10⁶ small frames with the usual 8 MB stack. A clear message, but not catchable. Go's stacks grow, and the Go machine relies on that.
6. **`??` after `try`:** `try v.pop() ?? x` is refused with ``??` needs an `Option`-shaped enum``. It is `v.pop() ?? x`. The message does not say to drop `try`.
7. **`checked_add` fails** and does not give an `Option`: `(try i.checked_add(j)) is .Ok(s)`.
8. **Every mode at the call:** `f(mut [a, b])` even for a temporary.
9. **Tests and `run` build at `-O0` by default,** about 7 times slower for the VM (fib: 862 ms against 115).
10. **Out of memory** is reported as `blood trap: arena_out_of_memory in std.slice.to_vec`, with no arena in sight.

### Tools that were missing or broke

- `blood profile --lines` needs `perf`, and `--sample` needs `libprof.so`, which releases do not ship. So no sampling profile at all here; only `--static` (traps, spills, frame sizes) and `--asm` (good, with source lines).
- `blood profile .` says ``no definition named `.` ``; it wants the entry by name (`vm.main`), unlike `build`.
- `--pgo generate` fails at link, `cannot open .../libclang_rt.profile.a`. The machine lacks clang's runtime, but nothing says so before the linker.
- Backtraces of traps and crashes in built programs are raw addresses.
- No package for persistent maps (`blood pkg search persistent`: none). Written by hand, as in Go.

### Bugs in Blood

None found yet: no compiler crash, no miscompile.

### What is good, against Go

- `match` on `Value` is exhaustive, and payloads are typed. Go's `Value any` needs assertions and a `panic("a value of no kind")`.
- The typed value costs nothing against a hand-packed `u64`.
- `mut` and `move` at calls show who writes what. The checker refused no correct code in the VM.
- Integer overflow traps by default, and a function can opt out.
- `std.bigint` is whole (with division) and in `std`.
- Builds are quick at this size: about 2 s for a release build.
- `blood guide`, `blood show SYM`, `blood map --sig` answer most questions without reading source. Diagnostics often give the fix.
- Failures in signatures (`fails { Trap }`) read better than the Go machine's `panic(stopRun{...})` and `recover`.

### Less good, against Go

- No way to recover from a trap.
- The standard tools around the language (profiler, debugger) are far behind Go's.
- A `Vec` held in a struct is reached through the struct at each use; the VM's loop spills much (672 spills, 808-byte frame).

## Memory safety: what Blood gives here, and does not

Gives, by the checker, with no `unsafe` in the spikes: no use after free, no double free, no aliased mutation, no data race; by traps: no out-of-bounds access, no silent integer overflow. Owned buffers are freed without a collector.

Does not give:

- **Anything about handles.** The VM's heap is indices into a `Vec`, so the machine's own references are outside the type system. A stale or wrong handle reads some other value: never memory corruption, but a wrong answer or a trap. Go's collector, whatever else, gives no stale pointers.
- **A heap without a collector.** L3's values are shared and immutable, and Blood has no shared ownership that fits them, so the collector is written here. What is gained is that it is exact and countable: a limit on the memory of values is possible.
- **Freedom from leaks in the large:** a dead register keeps its value alive until it is written again.
- **Safety from stack overflow** beyond a guard page, or from running out of memory: both end the process.
- A guarantee about the compiler itself, which is young.

Go, for comparison, is memory safe but for data races, and its panics can be recovered.

## Packages added

None. Only `std` (`std.bigint`, `std.sys`, `std.time`, `std.bytes`, `std.num`).

## Open questions for the end

- Liking it, and against Go and Luau: too early. To judge after stage 3, when generics, traits, text and file handling have been used in earnest.
- The speedup and how much is hindsight: see `PLAN.md`, "Hindsight".
