# Prototype 11: plan

An L3-only machine and toolchain. Prototype 10 stays as it is. The machine is specified in [`SPEC.md`](SPEC.md). The plan has been carried out: [`DESIGN.md`](DESIGN.md) says what was built and what it costs, and [`REVIEW.md`](REVIEW.md) where it differs from this plan. What follows is the plan as it was made. Figures are from `MEASUREMENTS.md`; "at most" means an upper bound from counts, not a measured speed-up.

## Decided

1. L3 only: L2 is left behind.
2. Records, tuples and constructors are flat blocks with direct field access. The empty list and pairs are blocks too, of none and of two, so the machine's values are integers, bytes, blocks, maps and functions. Tags are the compiler's: a constructor is a block with its tag as the first item, and the machine has no constructors of its own.
3. The machine has a type of **bytes** and no strings. `Str` is L3's: bytes that it keeps valid UTF-8. The machine knows nothing of text or Unicode. The language still counts code points.
4. A map's values are not wrapped in `Some`. The machine looks a key up with the form `lookup` and has no `get` primitive; `map.get` and `map.has` are library functions on `lookup`. Taken before measuring: see "Maps".
5. A switch on an integer, used for a constructor's tag, with the compiler grouping arms.
6. The machine keeps its own stack, if that is not a major cost in complexity.
7. No fuel in the language, `test fuel n:` included.
8. Tests are bounded by time, not steps. A test that runs out of time fails with a clear message, and that result is never cached. The limit is per test, 10 seconds by default, and a flag changes it. Property shrinking keeps its deterministic cap on the number of runs and also stops at the time bound. So a result can depend on the machine and on its load. Step counts remain only as a measurement tool.
9. The depth of recursion is bounded by a memory limit, 1 GB by default and adjustable. Going over it ends the run with a clear message.
10. A value that needs itself is a compile error. Done in Prototype 10.
11. Patterns on the front of a `Str`: `""`; `c :. rest`, where `c` is an `Int` code point and `rest` a `Str`, and the head may be a character literal, as in `'(' :. rest`; and `"--" .. rest`, a literal beginning. Only the end may be a name or `_`: a name before the literal, or matching a suffix, is refused. `""` with `c :. rest` is exhaustive. An arm that is never reached is refused, and the patterns work with `as`, or-patterns and `is`. See "Patterns on a `Str`".

**What may be in the machine:** an operation belongs to it only if it can be described without naming a language or an outside standard. What matters for speed is an ordinary part of the machine's specification, which every runtime provides: there are no jets and no hints from a language.

**When a change is kept:** if it saves at least 5% of time or memory on one of the measured programs, and costs no more than 5% on any of the others. Otherwise it is dropped. Removals (L2, fuel) are exempt, and the own stack keeps its own measure (below). The rule does not decide `lookup` and the unwrapped values for now: they are to be measured later.

## Findings

| Change | Could save at most (self-compile) | Note |
| --- | --- | --- |
| Strings as bytes | literals: 42% of allocations, 6% of steps | From literals being constants. Computed strings are about 6%. Measured for packed strings; bytes are not measured. |
| Flat products | 12% of allocations; 3.5% of steps (the `tail`s) | A 2-field record is one allocation before and after, and a larger one after. |
| Switch | 13% of steps | Constructor tags only. Lists and numbers are unaffected. |
| Map values unwrapped, `lookup` | not known | By itself it moves the allocation from `put` (80k) to a `get` that finds (at most 104k, `has` included). See "Maps". |
| Own stack | no speed | Lifts a real limit: recursion over 100,000 items, or `..` on a string that long, fails today. |
| No fuel | little or nothing | A step count stays, for measuring only. |

Two cheap changes not on the first list, both to be made (the 5% rule still applies):

- **Constructors with no value as constants.** 3% of the self-compile's allocations, 20% of words'.
- **Not building a matched tuple** (`match (a, b)`). About 14% of words' allocations. Not counted for the compiler.

Not worth doing: caching boxed integers (1%), anything for big integers or frames (near none), `entries` for its own sake, a switch on numbers or on empty/pair.

Where bytes do **not** help:

- `str.chars` is free today and will build a list, decoding in L3. For an input, Go builds that list now. The checker's calls on names (0.6 million cells) are new cost unless `ty.short` and `ty.isRigid` walk the bytes instead.
- Map comparisons read under 2 code points each, so faster comparing is worth little. The gain is memory: n + 1 bytes against n cells of 32 bytes.

## Design

The form that reads a frame slot, `arg`, is renamed `local`: it reads arguments and the values of `let`s alike.

### Blocks

- A block is a row of values with no tag. Forms `make e1 … en` and `field i e`, in place of `cons`, `head`, `tail`, `con`, `payload` and chains of them.
- **Primitives that go.** The machine does not ask what sort a value is: L3's types have settled it.

  | Gone | Instead |
  | --- | --- |
  | `cons` | `make h t` |
  | `head`, `tail` | `field 0`, `field 1` |
  | `payload` | `field`, the values of a constructor being from 1 up |
  | `tagof` | `field 0`, then `switch` |
  | `kind` | a comparison with the empty block, `make` |

  A field a block does not have still ends the run. Reading a constructor where a list was meant does not, so a mistake of the compiler's can give a wrong answer where it used to stop.
- **One compound value.** `[]` is the block of none, which `~` is too, and `h :: t` the block `[h, t]`. A test for the empty list compares with it. Go may keep a type of its own for blocks of two, so that lists take no more memory, which a program cannot see.
- A tuple or record is the block of its fields; `~` is the block of none, and a tuple or record of one is still the value itself. A constructor is always a block, of its tag and then its fields, so one with no fields is `[tag]`, a shared constant. A bare integer would sort before every block, against the order of declaration.
- One Go type, `Block{Fields []Value}`, whatever the size. For the small sizes (up to 4 or so), build it as a struct that embeds the `Block` with a fixed array beside it, and point `Fields` at that array: one allocation, at the cost of the slice header. Larger ones may take two.
- Keys order blocks item by item, so constructors go by tag and then by fields, which is the order L3 gives now.
- The machine cannot tell a constructor from a tuple. The Go code that shows values goes by their types.
- A tag costs one more slot in a block. Go need not allocate for an integer under 256.
- The Go code that reads the compiler's output by cells (`l3.go`, `l3boot.go`, `property.go`), the binary format and `eq` change with it.

### Constants

- A program's `lit` holds only an integer or bytes. Everything else, lists among them, is built with `make`, so programs need no format for other values.
- The machine may build a constant `make` once and reuse it, which a program cannot see.
- A format for moving values in and out, if one is kept, is apart from this and can stay compact. Whether to keep it is decided later, after checking what uses it.
- Large constant tables take more bytes as instructions, by a guess up to twice as many. Compare the size of the compiler's program before and after, and if it has grown noticeably, add a compact form for constant data that means the same.

### Bytes and `Str`

The machine's bytes are an immutable run of bytes, held in Go as a `string`, so a slice shares them and copies nothing.

| Primitive | Gives |
| --- | --- |
| length | how many bytes |
| at `i` | the byte at `i`, as an integer |
| slice | the bytes from one position to another |
| join | the bytes of a list of runs, one after another, in one pass |
| pack | the bytes of a list of integers from 0 to 255 |

- **Two comparisons, one order.** The order of keys is also what `lt` follows: integers, then bytes, then blocks; integers by value, bytes byte by byte and blocks item by item, a shorter beginning first. So there is no primitive to compare bytes. Maps and functions have no order, and `lt` on one ends the run. `eq` stays a primitive of its own: it covers maps, and can stop sooner, as on a difference of length. L3's `<` takes the same types as before.
- `eq` and the order of keys take bytes as they are. They are a kind of value of their own, so need no wrapper or reserved tag.
- A `Str` is bytes that L3 keeps valid UTF-8. Byte order is then code point order, so keys and `<` are right with the machine knowing nothing of it.
- Decoding and encoding are L3's, in the standard library. The primitives are for the library only.
- A string literal is a bytes constant of the module. The compiler encodes it.
- The tools, not the machine, check that input is UTF-8 and show a `Str` as text, going by its type.
- **Cost of decoding.** A code point takes several steps in L3 where Go would take one call. ASCII is one read and one comparison. Measure `str.chars`, `str.of` and the lexer before and after.
- **Memory.** A slice keeps the whole run alive, so a few bytes kept from a large input hold all of it. This is accepted until measuring shows a program that needs otherwise.
- **Copying.** `s .. t` copies both. Appending in a loop is quadratic, as it is now. Prepending in a loop (`c .. s`) is linear now, since the old string is shared, and **becomes quadratic**. `str.join` and backtick strings must be one pass. No code in the repo's programs builds output by repeated `..`.

### Patterns on a `Str`

- **Each cons has its symbol** (decided after the plan was carried out; it first said `::` for both, by the type of what is matched). `:.` is a `Str`'s and only a pattern; `::` is a list's, in patterns and expressions. `[]` and `[a, b]` stay patterns of lists only.
- **Coverage.** To the checker a `Str` is a list of code points: `""` is the empty one, `c :. rest` a longer one, a literal `"ab"` is `'a' :. 'b' :. ""` and `"ab" .. rest` is `'a' :. 'b' :. rest`. So the check of lists gives both answers exactly: `""` with `c :. rest` is exhaustive, and `"->" .. _` after `"-" .. _` is never reached. The literal patterns of today, which the checker takes as opaque values of a type with no end of them, become part of this.
- **`as`, or-patterns and `is`** follow the rules of other patterns: `as` only after a pattern in brackets or one that needs none, as in `(c :. rest) as whole`; the alternatives of an or-pattern bind the same names; after `is` no names are bound, as in `s is "--" .. _`.
- **Code.** A match asks the length, reads bytes to decode the first code point and its width, and compares a literal's bytes with the beginning. It takes a slice only for a `rest` that is used, which shares the bytes.
- **Decided:** after `:.`, any `Str` pattern, so `'a' :. 'b' :. rest` and `c :. ""` work; after `..`, only a name or `_`, so `"ab" .. ""` is refused in favour of `"ab"`; `"" .. rest` is refused, as it says nothing; a head that no code point can be, such as `-1`, is refused as never matching.

### Switch

- A form `switch e [n: body …] default`, on an integer, and a form `fall` that goes to the default of the switch it is in, for an arm whose nested test or guard fails. So later arms are written once, and tail calls stay tail calls. A match on constructors switches on `field 0`.
- The lowering takes each run of arms that start with a constructor, groups them by tag keeping their order, and makes what follows the run the default.
- A match with a `?` goes through the same code (`lower.cps`).

### Maps

- The form `lookup m k found missing` of `SPEC.md` replaces the primitive `get`. A value is stored as it is.
- `map.get` and `map.has` are built into the map's library file on `lookup`: `get` gives `Some` of what is found or `None`, `has` gives `True` or `False`. `map.entries` is the primitive, with nothing to unwrap.
- `map.get` builds a `Some` for each key found. So that this is not only the old allocation moved, the lowering turns `match map.get m k`, with arms for `Some` and `None`, and `option.or_else d (map.get m k)` into `lookup` itself, building no `Option`. `d` is still evaluated first, as an argument is.
- The Go code that makes and reads maps (`property.go`, and the showing of values) stops wrapping.
- **To measure later.** Whether this gains is not known. After step 13, and again at the end, compare allocations, steps and time on the self-compile and words with what they were before it. The 5% rule does not decide it for now.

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

Four places need care:

- **Numbering.** The program format of `SPEC.md` numbers its tags and primitives densely from 0, unlike the old seed, and is done at step 14, when no primitive or form is left to remove. Until then new ones take unused numbers. The two formats differ in their first byte. In that step the reader takes both, the writer writes only the new, and the compiler's sources get the new primitive numbers. The primitive numbers in what a seed compiles are its own, so the linker reads them by the format its seed was in. The first generation is read by the old numbers and written in the new format, the second is the fixed point, and then the old reader goes.

- **Maps.** The seed looks up with `get` and stores values in `Some`, and it types the library by its own built-ins, so the built-ins and `std/map.l3` cannot change under it together. At step 13:
  1. the machine gets `lookup`, keeping `get`, and the compiler learns to carry it to the module without using it; the seed is rebuilt;
  2. the built-ins change (`get` and `has` on `lookup`, `put` storing the value, `entries` giving plain pairs). One generation of the seed is written with `std/map.l3` as it was. It is not a fixed point: it still calls `get` and wraps, in all its stages alike;
  3. `std/map.l3` loses `unwrap` and its own `entries` and `has`, the Go code stops wrapping, and the seed is rebuilt to its fixed point, which uses `lookup` only;
  4. `get` is removed from the machine.

  Step 2 needs the seed test to write a single generation on request.
- **Strings.** The old seed builds literals as lists under the tag 2^30 and reads them with `payload`. While it is in use, let that `con` give bytes and that `payload` give the list back. The Go code that reads strings out of the compiler's output, names among them, takes bytes.
- **The patterns** are new syntax, so the compiler's own sources and the library can use them only once the seed compiles them: first the compiler learns them without using them, the seed is rebuilt, and then they are used.
- **Blocks.** The old seed's `con` and chains of cells stay until the new seed emits `make` with the tag first. The first generation is still laid out as cells but emits blocks; the second is flat. The Go readers must take either until the old seed is gone.

## Order of work

Each step ends with `go test ./...` passing, the seed a fixed point, the recorded outcomes unchanged (but where the step says), a commit, and the counts of steps and allocations noted.

1. Copy to `Prototypes/11`, rename the module and command, keep the counters as a build-tagged or test-only tool. Add a test that runs the same L3 programs on Prototype 10 and 11 and compares their results and error messages: example programs, recorded sources and generated ones. It runs through every later step.
2. Remove L2: its folder, seed, pipeline and program files, and `l3lift_test.go`. Keep what the L3 code shares with them.
3. Remove fuel and bound tests by time. Outcomes change.
4. Own stack, with the 1 GB limit. Go only. Go or no-go by the measure above. If it is not kept, how to meet the limit on Go's stack has to be worked out, as going over Go's own limit cannot be recovered from.
5. Blocks, with the tag as the first item, pairs and the empty list among them: machine and Go readers, then the lowering, then remove the old layout.
6. Constants for constructors with no value, and no tuple for a matched tuple.
7. Switch and `fall`, on `field 0` of a block.
8. Bytes and their primitives in the machine, under the old seed's forms.
9. `Str` as bytes: the decoding and encoding in the library.
10. String literals as constants.
11. Patterns on a `Str`, with the forms and primitives there are: the parser, types, coverage and lowering. Outcomes change only where new cases are added.
12. The library, `ty.short`, `ty.isRigid` and whatever else in the compiler reads a string through `str.chars`, on the patterns or the primitives.
13. Maps: `lookup`, unwrapped values, `get` removed, as under Bootstrap; then the lowering's two shortcuts. Count before and after.
14. Renumber the program format as in `SPEC.md`.
15. Measure again; bring `SPEC.md` up to date, and write `DESIGN.md` and the README.

`str.of` returning `Option Str` is done in Prototype 10, so it comes with the copy of step 1.

## Risks

- **Prototype 10 as the second implementation.** With L2 gone, the comparison of the two lifts goes too, and the recorded outcomes are thin on behaviour. So Prototype 10 is compared with, as in step 1. Where 11 is meant to differ (fuel and time limits, patterns on a `Str`, the depth that can be reached), the comparison names the case and leaves it out. It cannot check what only 11 has, and a mistake both share passes.
- **A wrong seed.** A fixed point can be wrong and stable. Commit each generation, so there is always one to go back to.
- **The Go code reads layouts by place**, so changing products breaks quietly. Read them through one helper that checks the number of fields.
- **Own stack** may be slower than Go's.
- **Results that depend on the machine.** A test near the time limit can pass on one machine and fail on another, or under load. Not caching a timeout stops a slow moment from being remembered, but not from failing a build.
- **A limit in bytes** is only as good as the count of what the stack holds. Counting too little lets a run use far more than 1 GB; the heap that the values take is apart from it.
- **Bytes** may make word-by-word programs no faster, or slower, since decoding is in L3.
- **Valid UTF-8 is a promise of L3's,** not of the machine's. Only the library may make a `Str` from bytes, and a slice must not cut a code point.
- **Retention.** A program that keeps small slices of many large strings can use far more memory than its values appear to need.
- **Maps are changed without a measured gain.** A program that keeps the `Option` of `map.get` allocates at each key found, where it did at each `put`.
- **The figures are from three programs**, one of them the compiler. Other programs may mix differently.

## Open questions

1. **Decided:** `str.of` gives `Option Str`, `None` for a list with a number that is no code point (negative, above 0x10FFFF, or a surrogate), so a `Str` holds only code points. Done in Prototype 10. For Prototype 11 this keeps its bytes valid UTF-8.
2. **Resolved:** faster reading of strings. A program walks a `Str` without building a list by the patterns of decision 11.
3. **Decided:** the two cheap changes of step 6 are made.
4. **Decided:** `lookup` is built and replaces `get`, and is measured later.
5. **Resolved:** a small slice may keep a large run alive until measuring shows a need to copy.
6. **Resolved:** the 5% rule does not apply to bytes, which the patterns need.
