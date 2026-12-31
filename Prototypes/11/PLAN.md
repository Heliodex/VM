# Prototype 11: plan

An L3-only machine and toolchain. Prototype 10 stays as it is. Nothing here is implemented. Figures are from `MEASUREMENTS.md`; "at most" means an upper bound from counts, not a measured speed-up.

## Decided

1. L3 only: L2 is left behind.
2. Records, tuples and constructors with several values are flat, with direct field access. Lists stay pairs.
3. `Str` keeps its wrapper around UTF-8 bytes packed in a big integer, with a byte 1 above the last, and gets primitives. The language still counts code points.
4. A map's values are not wrapped in `Some`.
5. A switch on the constructor's tag, with the compiler grouping arms.
6. The machine keeps its own stack, if that is not a major cost in complexity.
7. No fuel in the language, `test fuel n:` included. Tests have one internal step limit.

**When a change is kept:** if it saves at least 5% of time or memory on one of the measured programs, and costs no more than 5% on any of the others. Otherwise it is dropped. Removals (L2, fuel) are exempt, and the own stack keeps its own measure (below).

## Findings

| Change | Could save at most (self-compile) | Note |
| --- | --- | --- |
| Packed strings | literals: 42% of allocations, 6% of steps | From literals being constants. Computed strings are about 6%. |
| Flat products | 12% of allocations; 3.5% of steps (the `tail`s) | A 2-field record is one allocation before and after, and a larger one after. |
| Switch | 13% of steps | Constructor tags only. Lists and numbers are unaffected. |
| Map values unwrapped | nothing as it stands | It moves the allocation from `put` (80k) to a `get` that finds (104k). See below. |
| Own stack | no speed | Lifts a real limit: recursion over 100,000 items, or `..` on a string that long, fails today. |
| No fuel | little or nothing | A step count stays for the tests' limit. |

Two cheap changes not on the list:

- **Constructors with no value as constants.** 3% of the self-compile's allocations, 20% of words'.
- **Not building a matched tuple** (`match (a, b)`). About 14% of words' allocations. Not counted for the compiler.

Not worth doing: caching boxed integers (1%), anything for big integers or frames (near none), `entries` for its own sake, a switch on numbers or on empty/pair.

Where packed strings do **not** help:

- `str.chars` is free today and will build a list. For an input it is a wash (Go builds that list now). The checker's calls on names (0.6 million cells) are new cost unless `ty.short` and `ty.isRigid` use the new primitives.
- Map comparisons read under 2 code points each, so faster comparing is worth little. The gain is memory: n + 1 bytes against n cells of 32 bytes.

## Design

### Flat products

- Forms `make tag e1 … en` and `field i e`, in place of `con` on nested cells and chains of `head` and `tail`.
- One value kind for constructors: a tag and a slice of fields. A tuple or record has tag 0. With no field it is a shared constant; `~` stays nil; a product of one is still the value itself.
- One Go allocation each: struct types with the fields inline for up to 4, or so.
- Keys order by tag, then field by field, which is the order L3 gives now.
- The Go code that reads the compiler's output by cells (`l3.go`, `l3boot.go`, `property.go`), the binary format and `eq` change with it.

### Strings

- Byte i is byte i of the number, the first lowest, so reading through `Bits` is O(1) and the length is `(BitLen - 1) / 8`. The empty string is 1. Up to 7 bytes the number is a `Small`, so every primitive takes both forms.
- `eq` compares the integers. **Order must not**: keys and `<` compare bytes from the first, which for UTF-8 is code point order.
- Primitives, for the library only: byte length; code point and width at a byte position (given as one integer, `cp * 8 + width`, to build nothing); slice; join of a list; compare. `chars` and `of` stay, as one pass in Go.
- Slice, join and compare work on `Bits` and `SetBits`, never `Rsh`.
- A literal is a constant. The compiler gives the module its code points, and the Go linker packs them, so the compiler never does.
- `std/str.l3` and the prelude's `concat` and `interpolate` are rewritten on the primitives, so joining no longer recurses.
- **Copying.** `s .. t` copies both. Appending in a loop is quadratic, as it is now (with `memcpy` for a walk of cells). Prepending in a loop (`c .. s`) is linear now, since the old string is shared, and **becomes quadratic**. `str.join` and backtick strings must be one pass. No code in the repo's programs builds output by repeated `..`: the JSON printer builds a list and calls `str.of` once.

### Switch

- A form `switch e [tag: body …] default`, and a form `fall` that goes to the default of the switch it is in, for an arm whose nested test or guard fails. So later arms are written once, and tail calls stay tail calls.
- The lowering takes each run of arms that start with a constructor, groups them by tag keeping their order, and makes what follows the run the default.
- A match with a `?` goes through the same code (`lower.cps`).

### Maps

`get` as it is hands out the stored `Some`. Unwrapped, it must build one for each key found. So the lowering should also handle `match map.get m k` and `option.or_else d (map.get m k)` without building an `Option`, with a form that looks a key up and either binds the value or takes the other branch. `has` uses it too. Without this, leave the wrapper.

### Own stack

- `eval` becomes a loop over a slice of continuations (node, frame, how far it has got) beside the operand stack. A tail call replaces the top.
- A cap on the stack's size, high and settable, ends a run `host_limit` rather than out of memory.
- `deepEqual`, `order`, `isKey` and the formatting and encoding of values also recurse in Go. The first two need stacks of their own; the rest are to be checked with a tree a million deep.
- **Cost.** This rewrites `eval.go` (426 lines); my estimate is 200 to 300 lines more. It is self-contained and changes no compiler code, so I think it is not a major cost. The risk is speed. Keep it if the self-compile is within 10% of the recursive evaluator, and otherwise ask.
- Raising Go's limit instead is not enough: it takes 2.5 KB a level and dies, without recovery, before a million.

### Fuel

- Remove `test fuel n:`, the parser's messages about it, `TestDecl.fuel` (the Go code reads that record by place) and the `fuel` of the Go interfaces. `test fuel …` then parses as an ordinary expression.
- Tests run with a fixed limit. Proposed: 1,000,000,000 steps, about 25 s here; `core.l3` already has a test of 13 million, over today's default of 10 million. Property shrinking needs its own budget, which is now 20 times the fuel.
- 30 uses in `.l3` files, and the `out_of_fuel` outcomes in `behaviour.jsonl`, change.

## Bootstrap

Prototype 11 starts as a copy of Prototype 10, seed included, and changes in steps with the two-generation rebuild that `TestL3Seed` already does. No separate compiler built by Prototype 10 is needed. In each step:

1. the machine learns the new form, keeping the old;
2. the compiler emits it;
3. `P10_SEED_WRITE=1` (renamed) rebuilds the seed to its fixed point;
4. the old form is removed.

Two places need care:

- **Strings.** The old seed builds literals as lists under the tag 2^30 and reads them with `payload`. While it is in use, let that `con` pack and that `payload` unpack. It then runs unchanged on the new representation.
- **Products.** The first generation is still laid out as cells but emits `make`; the second is flat. The Go readers must take either until the old seed is gone.

## Order of work

Each step ends with `go test ./...` passing, the seed a fixed point, the recorded outcomes unchanged (but where the step says), a commit, and the counts of steps and allocations noted.

1. Copy to `Prototypes/11`, rename the module and command, keep the counters as a build-tagged or test-only tool.
2. Remove L2: its folder, seed, pipeline and program files, and `l3lift_test.go`. Keep what the L3 code shares with them.
3. Remove fuel. Outcomes change.
4. Own stack. Go only. Go or no-go by the measure above.
5. Constants for constructors with no value, and no tuple for a matched tuple.
6. Switch and `fall`.
7. Flat products: machine and Go readers, then the lowering, then remove the old layout.
8. Packed strings, under the old seed's forms.
9. String literals as constants.
10. String primitives and the library on them; `ty.short` and `ty.isRigid`.
11. `str.of` returning `Option Str`: decided, and done in Prototype 10.
12. Maps: the lookup form first, then unwrap the values.
13. Measure again; write `SPEC.md`, `DESIGN.md` and the README.

## Risks

- **No second implementation.** With L2 gone, the comparison of the two lifts goes too. What is left is the recorded outcomes, the fuzzers and the fixed point, and the outcomes are thin on behaviour.
- **A wrong seed.** A fixed point can be wrong and stable. Commit each generation, so there is always one to go back to.
- **The Go code reads layouts by place**, so changing products breaks quietly. Read them through one helper that checks the number of fields.
- **Own stack** may be slower than Go's.
- **Packed strings** may make word-by-word programs no faster, or slower where they call `str.chars` often.
- **The figures are from three programs**, one of them the compiler. Other programs may mix differently.

## Open questions

1. **Decided:** `str.of` gives `Option Str`, `None` for a list with a number that is no code point (negative, above 0x10FFFF, or a surrogate), so a `Str` holds only code points. Done in Prototype 10. For Prototype 11 the packed form never has to hold anything else.
2. Are the byte primitives for the library only, so that a program walks a string with `str.chars`? Suggested: yes for now. A way to walk a `Str` without a list would be a language change.
3. Take the two cheap changes of step 5? Suggested: yes.
4. Maps: build the lookup form, or drop the unwrapping? Suggested: build it, last, and drop it if it gains nothing.
5. The tests' step limit: 1,000,000,000?
