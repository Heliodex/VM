# Prototype 11: plan

An L3-only machine and toolchain. Prototype 10 stays as it is. Nothing here is implemented. Figures are from `MEASUREMENTS.md`; "at most" means an upper bound from counts, not a measured speed-up.

## Decided

1. L3 only: L2 is left behind.
2. Records, tuples and constructors with several values are flat, with direct field access. Lists stay pairs.
3. `Str` keeps its wrapper around UTF-8 bytes packed in a big integer, with a byte 1 above the last, and gets primitives. The wrapper also holds the position the string starts at (decision 11). The language still counts code points.
4. A map's values are not wrapped in `Some`.
5. A switch on the constructor's tag, with the compiler grouping arms.
6. The machine keeps its own stack, if that is not a major cost in complexity.
7. No fuel in the language, `test fuel n:` included.
8. Tests are bounded by time, not steps. A test that runs out of time fails with a clear message, and that result is never cached. The limit is per test, 10 seconds by default (a proposed number), and a flag changes it. Property shrinking keeps its deterministic cap on the number of runs and also stops at the time bound. So a result can depend on the machine and on its load. Step counts remain only as a measurement tool.
9. The depth of recursion is bounded by a memory limit, 1 GB by default and adjustable. Going over it ends the run with a clear message.
10. A value that needs itself is a compile error. Done in Prototype 10.
11. Patterns on the front of a `Str`: `""`; `c :: rest`, where `c` is an `Int` code point and `rest` a `Str`, and the head may be a character literal, as in `'(' :: rest`; and `"--" .. rest`, a literal beginning. Only the end may be a name or `_`: a name before the literal, or matching a suffix, is refused. `""` with `c :: rest` is exhaustive. An arm that is never reached is refused, and the patterns work with `as`, or-patterns and `is`. See "Patterns on a `Str`".

**When a change is kept:** if it saves at least 5% of time or memory on one of the measured programs, and costs no more than 5% on any of the others. Otherwise it is dropped. Removals (L2, fuel) are exempt, and the own stack keeps its own measure (below).

## Findings

| Change | Could save at most (self-compile) | Note |
| --- | --- | --- |
| Packed strings | literals: 42% of allocations, 6% of steps | From literals being constants. Computed strings are about 6%. |
| Flat products | 12% of allocations; 3.5% of steps (the `tail`s) | A 2-field record is one allocation before and after, and a larger one after. |
| Switch | 13% of steps | Constructor tags only. Lists and numbers are unaffected. |
| Map values unwrapped | nothing as it stands | It moves the allocation from `put` (80k) to a `get` that finds (104k). See below. |
| Own stack | no speed | Lifts a real limit: recursion over 100,000 items, or `..` on a string that long, fails today. |
| No fuel | little or nothing | A step count stays, for measuring only. |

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
- One Go type, `Block{Tag, Fields []Value}`, whatever the size. For the small sizes (up to 4 or so), build it as a struct that embeds the `Block` with a fixed array beside it, and point `Fields` at that array: one allocation, at the cost of the slice header. Larger ones may take two.
- Keys order by tag, then field by field, which is the order L3 gives now.
- The Go code that reads the compiler's output by cells (`l3.go`, `l3boot.go`, `property.go`), the binary format and `eq` change with it.

### Strings

A `Str` is the packed bytes **and a starting position**, a byte offset, so that the `rest` of a pattern shares the bytes. Were it copied, reading a long string from the front would be quadratic.

- Byte i of the bytes is byte i of the number, the first lowest, so reading through `Bits` is O(1). The number has a byte 1 above its last byte; up to 7 bytes it is a `Small`, so every primitive takes both forms.
- **Length.** In bytes it is `(BitLen - 1) / 8` less the start. The string is empty when that is 0, so there is not one empty value but many, and no code may test for it by comparing the number with 1.
- **Equality** compares the bytes from each start: lengths first, then the words. Only when both start at 0 is it the comparison of the two integers, and `eq` can no longer treat a `Str` as its number.
- **Ordering and keys** compare bytes from each start, which for UTF-8 is code point order. Two strings with the same bytes left are one key, whatever they were cut from.
- Primitives, for the library only: byte length; code point and width at a byte position, counted from the start (given as one integer, `cp * 8 + width`, to build nothing); slice; join of a list; compare. `chars` and `of` stay, as one pass in Go. The patterns need forms of their own, which the compiler emits in any program.
- Equality, slice, join and compare work on `Bits` and `SetBits`, never `Rsh`. With a start that is not a multiple of the word size they read words that straddle two.
- A literal is a constant, with start 0. The compiler gives the module its code points, and the Go linker packs them, so the compiler never does. The binary format and the formatting and encoding of values write only the bytes from the start.
- **Memory.** A `rest` keeps the whole string alive, so a few bytes kept from the end of a large input hold all of it. Slicing copies, so only the patterns share. See open question 5.
- `std/str.l3` and the prelude's `concat` and `interpolate` are rewritten on the primitives, so joining no longer recurses.
- **Copying.** `s .. t` copies both. Appending in a loop is quadratic, as it is now (with `memcpy` for a walk of cells). Prepending in a loop (`c .. s`) is linear now, since the old string is shared, and **becomes quadratic**. `str.join` and backtick strings must be one pass. No code in the repo's programs builds output by repeated `..`: the JSON printer builds a list and calls `str.of` once.

### Patterns on a `Str`

- **Which `::` it is** depends on the type of what is matched, as `name + 1` does on a `Natural`. Where the type is not known, `::` is a list's, as today. `[]` and `[a, b]` stay patterns of lists only.
- **Coverage.** To the checker a `Str` is a list of code points: `""` is the empty one, `c :: rest` a longer one, a literal `"ab"` is `'a' :: 'b' :: ""` and `"ab" .. rest` is `'a' :: 'b' :: rest`. So the check of lists gives both answers exactly: `""` with `c :: rest` is exhaustive, and `"->" .. _` after `"-" .. _` is never reached. The literal patterns of today, which the checker takes as opaque values of a type with no end of them, become part of this.
- **`as`, or-patterns and `is`** follow the rules of other patterns: `as` only after a pattern in brackets or one that needs none, as in `(c :: rest) as whole`; the alternatives of an or-pattern bind the same names; after `is` no names are bound, as in `s is "--" .. _`.
- **Code.** A match asks whether the string is empty, what its first code point and its width are, and whether it begins with a literal's bytes. It builds a `Str` only for a `rest` that is used: the same bytes with a later start, one small allocation and no copy.
- **To settle when built** (suggested): after `::`, any `Str` pattern, so `'a' :: 'b' :: rest` and `c :: ""` work; after `..`, only a name or `_`, so `"ab" .. ""` is refused in favour of `"ab"`; `"" .. rest` is refused, as it says nothing; a head that no code point can be, such as `-1`, is refused as never matching.

### Switch

- A form `switch e [tag: body …] default`, and a form `fall` that goes to the default of the switch it is in, for an arm whose nested test or guard fails. So later arms are written once, and tail calls stay tail calls.
- The lowering takes each run of arms that start with a constructor, groups them by tag keeping their order, and makes what follows the run the default.
- A match with a `?` goes through the same code (`lower.cps`).

### Maps

`get` as it is hands out the stored `Some`. Unwrapped, it must build one for each key found. So the lowering should also handle `match map.get m k` and `option.or_else d (map.get m k)` without building an `Option`, with a form that looks a key up and either binds the value or takes the other branch. `has` uses it too. Without this, leave the wrapper.

### Own stack

- `eval` becomes a loop over a slice of continuations (node, frame, how far it has got) beside the operand stack. A tail call replaces the top.
- The stack is capped by memory, 1 GB by default (decision 9): going over it ends the run `host_limit`, with a message that gives the limit and how to change it, rather than running out of memory. What is counted towards the 1 GB is to be settled when it is built.
- `deepEqual`, `order`, `isKey` and the formatting and encoding of values also recurse in Go. The first two need stacks of their own; the rest are to be checked with a tree a million deep.
- **Cost.** This rewrites `eval.go` (426 lines); my estimate is 200 to 300 lines more. It is self-contained and changes no compiler code, so I think it is not a major cost. The risk is speed. Keep it if the self-compile is within 10% of the recursive evaluator, and otherwise ask.
- Raising Go's limit instead is not enough: it takes 2.5 KB a level and dies, without recovery, before a million.

### Fuel and the tests' time limit

- Remove `test fuel n:`, the parser's messages about it, `TestDecl.fuel` (the Go code reads that record by place) and the `fuel` of the Go interfaces. `test fuel …` then parses as an ordinary expression.
- A test is stopped by the clock (decision 8). The machine has to look at it often enough to stop a run soon after its time, and seldom enough to cost little.
- A test that timed out is not kept in the cache of test results, so it runs again next time. Its message says that it timed out, after how long, and which flag raises the limit.
- Property shrinking is bounded today by 2,000 runs and by 20 times the test's fuel in steps. The cap on runs stays; the step budget gives way to the time bound.
- `core.l3` has a test of 13 million steps, about a third of a second at today's 40 million a second, well inside the limit.
- 30 uses of `test fuel` in `.l3` files, and the `out_of_fuel` outcomes in `behaviour.jsonl`, change. A recorded outcome must not depend on the clock, so none should be a timeout that takes the full 10 seconds: record those with a short limit, or drop them.

## Bootstrap

Prototype 11 starts as a copy of Prototype 10, seed included, and changes in steps with the two-generation rebuild that `TestL3Seed` already does. No separate compiler built by Prototype 10 is needed. In each step:

1. the machine learns the new form, keeping the old;
2. the compiler emits it;
3. `P10_SEED_WRITE=1` (renamed) rebuilds the seed to its fixed point;
4. the old form is removed.

Two places need care:

- **Strings.** The old seed builds literals as lists under the tag 2^30 and reads them with `payload`. While it is in use, let that `con` pack, with start 0, and that `payload` unpack from the start. It then runs unchanged on the new representation. The Go code that reads strings out of the compiler's output, names among them, must go by the start too.
- **The patterns** are new syntax, so the compiler's own sources and the library can use them only once the seed compiles them: first the compiler learns them without using them, the seed is rebuilt, and then they are used.
- **Products.** The first generation is still laid out as cells but emits `make`; the second is flat. The Go readers must take either until the old seed is gone.

## Order of work

Each step ends with `go test ./...` passing, the seed a fixed point, the recorded outcomes unchanged (but where the step says), a commit, and the counts of steps and allocations noted.

1. Copy to `Prototypes/11`, rename the module and command, keep the counters as a build-tagged or test-only tool.
2. Remove L2: its folder, seed, pipeline and program files, and `l3lift_test.go`. Keep what the L3 code shares with them.
3. Remove fuel and bound tests by time. Outcomes change.
4. Own stack, with the 1 GB limit. Go only. Go or no-go by the measure above. If it is not kept, how to meet the limit on Go's stack has to be worked out, as going over Go's own limit cannot be recovered from.
5. Constants for constructors with no value, and no tuple for a matched tuple.
6. Switch and `fall`.
7. Flat products: machine and Go readers, then the lowering, then remove the old layout.
8. Packed strings with a starting position, under the old seed's forms.
9. String literals as constants.
10. String primitives and the library on them.
11. Patterns on a `Str`: the machine's forms, then the parser, types, coverage and lowering. Outcomes change only where new cases are added.
12. The library, `ty.short`, `ty.isRigid` and whatever else in the compiler reads a string through `str.chars`, on the patterns or the primitives.
13. Maps: the lookup form first, then unwrap the values.
14. Measure again; write `SPEC.md`, `DESIGN.md` and the README.

`str.of` returning `Option Str` is done in Prototype 10, so it comes with the copy of step 1.

## Risks

- **No second implementation.** With L2 gone, the comparison of the two lifts goes too. What is left is the recorded outcomes, the fuzzers and the fixed point, and the outcomes are thin on behaviour.
- **A wrong seed.** A fixed point can be wrong and stable. Commit each generation, so there is always one to go back to.
- **The Go code reads layouts by place**, so changing products breaks quietly. Read them through one helper that checks the number of fields.
- **Own stack** may be slower than Go's.
- **Results that depend on the machine.** A test near the time limit can pass on one machine and fail on another, or under load. Not caching a timeout stops a slow moment from being remembered, but not from failing a build.
- **A limit in bytes** is only as good as the count of what the stack holds. Counting too little lets a run use far more than 1 GB; the heap that the values take is apart from it.
- **Packed strings** may make word-by-word programs no faster, or slower where they call `str.chars` often.
- **A starting position** makes every reader of a `Str` carry an offset. One that forgets it is right on every string that starts at 0, so the tests need strings cut by a pattern at each primitive, as keys and in comparisons.
- **Retention.** A program that keeps small tails of many large strings can use far more memory than its values appear to need. The only way to copy one on purpose is a roundabout one, such as `str.of (str.chars s)`.
- **The figures are from three programs**, one of them the compiler. Other programs may mix differently.

## Open questions

1. **Decided:** `str.of` gives `Option Str`, `None` for a list with a number that is no code point (negative, above 0x10FFFF, or a surrogate), so a `Str` holds only code points. Done in Prototype 10. For Prototype 11 the packed form never has to hold anything else.
2. **Resolved:** faster reading of strings. A program walks a `Str` without building a list by the patterns of decision 11. The byte primitives stay for the library only.
3. Take the two cheap changes of step 5? Suggested: yes.
4. Maps: build the lookup form, or drop the unwrapping? Suggested: build it, last, and drop it if it gains nothing.
5. Should a small tail be copied, so that it does not keep a large string alive? Suggested: copy a string when it is stored as a map's key or value, if measuring shows a program that needs it, and nothing before that.
6. Does the rule for keeping a change (5%) apply to packed strings now that the patterns need them? Suggested: no, they are needed whatever they measure.
