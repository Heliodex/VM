# Choices to review

What was decided without asking while doing the steps of `PLAN.md`, and what did not go as expected.

## Own stack (step 4)

**Kept.** Seven alternating runs of the recursive evaluator (step 3) and the own stack, on 4 cores with a load of 4 to 6.5 from other work. Medians:

| | recursive | own stack |
| --- | --- | --- |
| self-compile | 4.18 s, 426 MB | 3.70 s, 427 MB |
| words | 1.24 s | 1.12 s |
| json | 0.52 s | 0.46 s |

The own stack was faster on the self-compile in every pair. Steps (195.4 million) and allocations (13.47 million) are unchanged. An earlier set of timings was thrown away, as two runs overlapped. To reverse: revert the step 4 commit.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The 1 GB counts the stack's entries, the parts evaluated, and the frames and extra arguments of the calls that wait. Values are not counted. | It is what grows with depth, and is cheap to count. A runaway recursion reached a peak of 1.34 GB of process memory. | Bound the whole heap, which would need Go's memory statistics. | `room` in `fast/eval.go` |
| The stack is kept in chunks of 4,096 entries. | One slice, copied as it grew, peaked at 3.7 GB before reaching the 1 GB limit. | One slice. | `push` and `pop` |
| A part that calls nothing and is at most 16 forms tall is still evaluated by Go's recursion. | It is faster, and its depth is bounded. | Everything on the own stack. | `maxHeight` |
| The flag is `-stack-mb`, and the limit is one Go variable, `StackLimit`, for every run. Tests that lower it do not run beside others. | Smallest interface. | A field on the compiled program. | `fast/eval.go`, `cmd/p11/main.go` |
| `FormatValue` still recurses, and takes quadratic time on a deeply nested value. | Only tests use it. | A loop. | `fast/format_value.go` |
| The encoder and decoder of values and programs still recurse. | A value a million deep was written and read without trouble; Go's stack grows to 1 GB. A value several times deeper would crash. | Stacks of their own. | `fast/format.go` |

## Time limit (step 3)

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A property's runs and its shrinking share the 10 seconds. `main` has no limit. | The limit is per test. | A limit per run. | `RunTest` in `fast/l3.go` |
| A run that times out is not shrunk; it reports the values being tried. | There is no time left. | Shrink with more time. | `fast/property.go` |
| `-timeout` refuses 0 and less. | No way to switch the limit off by accident. | 0 means no limit. | `cmd/p11/main.go` |
| A pass kept under a larger limit is read under a smaller one. The same holds for `-stack-mb`. | A pass is a pass. | Keep the limits in the cache key. | `fast/l3tests.go` |
| Recorded outcomes get a minute per test unless the case sets its own limit. | With a load of 12, a test of `library.l3` that takes under 2 s alone failed the full run. | 10 s, as in the command. | `fast/l3expect_test.go` |
| Three recorded outcomes changed with fuel: two error columns moved, and one test that ran out of fuel now passes. | `test fuel n:` became `test`. | | |

A timed test can still fail on a loaded machine. That follows from decision 8 of the plan.

## Steps 1 and 2

- The comparison test imports Prototype 10's Go package directly (`replace proto10 => ../10` in `go.mod`), so changes there would show up here.
- 10's `SPEC.md` and `DESIGN.md` were not copied; 11 points to them.
- Steps measured for the self-compile (196.4 million at step 1) differ from `MEASUREMENTS.md` (173.4 million): the inputs and code are not the same.

## Blocks (step 5)

Before (commit 3ab8564) and after, medians of 7 alternating runs:

| | time | steps | allocations | allocated |
| --- | --- | --- | --- | --- |
| self-compile | 3.47 → 3.09 s (−11%) | 195.4 → 188.3 M | 13.47 → 12.16 M (−10%) | 427 → 458 MB (**+7%**) |
| words | 1.09 → 1.07 s | 62.3 → 62.6 M | 2.81 → 2.81 M | 106 → 119 MB (**+12%**) |
| json | 0.46 → 0.42 s | 33.6 → 33.7 M | 0.89 → 0.89 M | 29 → 30 MB |

**Kept, although it fails the 5% rule's second half on memory:** it is decision 2, and the switch needs it. A constructor is now one item larger than it was, and one with no value is 40 bytes where it was 24; step 6 makes those constants. To reverse: revert the step 5 commit.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A block of none is Go's `NilT`, one of two a `*Cell`, any other a `*Block`. | Lists take no more memory, as the plan allows. | One Go type. | `fast/block.go` |
| `lt` is the general order of `SPEC.md` 5.1 already: it no longer knows a `Str`. | A `Str` is an ordinary block now. | Keep the special case until bytes. | `less` in `fast/prim.go` |
| Recorded `obs` lines were re-recorded (29 of them). `FormatValue` cannot tell a constructor from a tuple, and prints both as `⟨…⟩`. Each line holds the same integers and strings in the same order as before; every other line is unchanged. | The values are laid out differently. | Print by type. | `fast/format_value.go` |
| The value format gained a block (tag 5) and lost the constructor (tag 4). | The cache holds values. | | `fast/format.go` |
| Primitives keep their old numbers, with −1 arity for those removed. | As the plan says, until step 14. | | `primArity` |

## Constants and matched tuples (step 6)

Medians of 7 alternating runs.

| | time | steps | allocations | allocated |
| --- | --- | --- | --- | --- |
| **Constants**, before → after | | | | |
| self-compile | 3.38 → 3.26 s | 188.3 → 188.0 M | 12.16 → 11.84 M | 458 → 443 MB |
| words | 1.15 → 1.05 s | 62.6 → 62.1 M | 2.81 → 2.33 M (−17%) | 119 → 96 MB (−19%) |
| json | 0.42 → 0.43 s | 33.7 M | 0.89 M | 30 MB |
| **Matched tuple**, before → after | | | | |
| self-compile | 3.12 → 3.09 s | 188.0 → 187.5 M | 11.84 → 11.70 M | 443 → 438 MB |
| words | 1.05 → 1.04 s | 62.1 → 61.6 M | 2.33 → 2.29 M | 96 → 95 MB |
| json | 0.43 → 0.42 s | 33.7 → 33.5 M | 0.89 → 0.88 M | 30 → 29 MB |

- **Constants: kept.**
- **Not building a matched tuple: dropped** by the 5% rule. The plan counted on 14% of words' allocations, from a `match (word, text)` that `words.l3` no longer has. It is committed and then reverted: `git revert` of the revert brings it back (the seed is then rebuilt). The other choice is to keep it, as it is cheap (about 40 lines of L3) and helps programs that match tuples in loops.
- **Only constructors with no value are constants.** `SPEC.md` lets the machine build any constant `make` once, which would include today's string literals. That is left to steps 8 to 10, which make literals bytes. To change: `mark` in `fast/value.go`.

## Switch and fall (step 7)

**The self-compile's sources grow with a step**, so before and after also differ in what is compiled. For this step both seeds were also timed on the same (step 6) sources; words and json are the same programs either way.

| | time | steps | allocations | allocated |
| --- | --- | --- | --- | --- |
| self-compile, same sources | 3.55 → 3.31 s | 188.0 → 176.6 M (−6%) | 11.84 M | 443 → 447 MB |
| self-compile, its own sources | 3.22 → 3.19 s | 188.0 → 179.4 M | 11.84 → 12.03 M | 443 → 454 MB |
| words | 1.10 → 1.07 s | 62.1 → 60.2 M (−3%) | 2.33 M | 96 MB |
| json | 0.45 → 0.43 s | 33.7 → 33.4 M | 0.89 M | 30 MB |

Times in the first, third and fourth rows are medians of 13 alternating pairs on 4 cores with a load of 4 to 7.

**Kept, though it is right at the 5% bar.** The self-compile was faster in 12 of 13 pairs: 4.6% by the median of the paired ratios, 6.8% by the ratio of the medians, and 8% in an earlier set of 7 runs. It is decision 5 and part of `SPEC.md`. The other choice is to drop it under the rule; to reverse, revert the step 7 commit.

It saves half of the 13% of steps that the plan gave as the most it could. Why was not looked into; what the lowering leaves as tests may be some of it (below).

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A switch is made only for a run of arms with two tags or more. | A run of one tag is one test either way. | Switch always. | `arms` in `l3/compiler/lower.l3` |
| An or-pattern ends a run, and is tested as before. | Cases of several tags would copy the arm's body. | Copy small bodies, or let cases share one in the machine. | `tagged` in `pattern_code.l3` |
| Constructors inside a tuple, such as `match (a, b)`, are not switched on. | The plan speaks of arms that start with a constructor. | Switch on the first part. | |
| Where nothing follows the run, the last tag's arms are the default. | It saves a case. | A default that is never taken. | `switched` |
| A `fall` is resolved when a program is loaded, to its default and slot count. | It then costs one jump. | Keep a stack of switches. | `fast/switch.go` |
| A slot that does not exist is still an error of the run, not refused when loading as `SPEC.md` 3.1 says. | Not part of this step. | Check it in `resolve`. | Done in step 14 |

The sources of the step 6 comparisons also differ a little; on the same sources the dropped matched-tuple change saves 1.9% of the self-compile's allocations (11.84 → 11.62 M) and 1.6% of memory, so it stays dropped.

## Bytes, `Str` and literals (steps 8 to 10)

Medians of 5 alternating runs, 4 cores with a load of 3 to 7. The self-compile's sources change with each step, so its two sides also differ in what is compiled. "Step 9" is its first commit, "9b" the second.

| | time | steps | allocations | allocated |
| --- | --- | --- | --- | --- |
| **Step 8**, before → after | | | | |
| self-compile | 3.56 → 3.53 s | 179.4 → 180.2 M | 12.03 → 12.08 M | 454 → 456 MB |
| words | 1.12 → 1.07 s | 60.2 M | 2.33 M | 96 MB |
| json | 0.46 → 0.44 s | 33.4 M | 0.89 M | 30 MB |
| **Step 9** | | | | |
| self-compile | 3.81 → 3.67 s | 180.2 → 188.6 M | 12.08 → 7.69 M | 456 → 295 MB |
| words | 1.14 → 1.52 s | 60.2 → 93.2 M | 2.33 → 3.94 M | 96 → 125 MB |
| json | 0.45 → 0.79 s | 33.4 → 58.1 M | 0.89 → 1.94 M | 30 → 55 MB |
| **9b**, ASCII packed as it is | | | | |
| self-compile | 3.60 → 3.40 s | 188.6 → 176.0 M | 7.69 → 7.25 M | 295 → 282 MB |
| words | 1.55 → 1.16 s | 93.2 → 66.5 M | 3.94 → 3.07 M | 125 → 98 MB |
| json | 0.79 → 0.72 s | 58.1 → 54.6 M | 1.94 → 1.81 M | 55 → 51 MB |
| **Step 10** | | | | |
| self-compile | 3.05 → 3.16 s | 176.0 → 167.9 M | 7.25 → 6.71 M | 282 → 260 MB |
| words, json | the same | | | |

**Over steps 8 to 11** (7 runs): self-compile 3.15 → 2.89 s and 454 → 275 MB; words 1.03 → 1.07 s and 96 → 98 MB; **json 0.43 → 0.69 s and 30 → 51 MB.** The 5% rule does not apply to bytes, but json is the clear cost: the library now decodes its input and, as its output is not ASCII, reverses and encodes it. The compiler's seed shrank from 160 KB to 103 KB.

`str.chars` and `str.of`, on a `main` that does only that, best of 7, before (step 8) → after (step 11). Before, the input was a list already, so the old figures for "chars" include Go building it.

| input | `chars` | `chars` and `of` |
| --- | --- | --- |
| 360,000 characters of ASCII | 77 → 201 ms | 159 → 221 ms |
| 390,000, with 1 to 4 bytes each | 80 → 297 ms | 153 → 661 ms |

The lexer on eight of the compiler's files: 441 → 375 ms, 76 → 33 MB.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The new primitives are 7 `length`, 8 `at`, 9 `slice`, 10 `join`, 12 `pack`. | Unused numbers, as the plan says, until step 14. 11 and 20 still meant `chars` and `of` to the older seed. | | `node.go`, `builtins.l3` |
| Bytes are tag 6 in the value format. | 4 was the constructor until step 5. | | `format.go`; step 14 replaces the format |
| `Bytes` is a Go `string` type, so one that is made at run time costs an allocation of 16 bytes beside its contents. | It is what the plan says. | A pointer to a struct. | `value.go` |
| `concat` and backtick strings are `join`, and `str.join` puts the separators between the parts and joins once. | One pass, as the plan asks. | | `std/` |
| `str.of` and the library's packing give ASCII to `pack` as it is (9b). | It was most of what step 9 lost. | Encode always. | `ascii` in `std/str.l3` |
| `split` and `lines` still go through `chars`. | Step 12 is about such uses. | | `std/str.l3` |
| The seed took three generations for step 9: without the built-ins `chars` and `of`, then with the new library, then with Go on bytes. The first two are not committed. | The old seed refuses a definition named `chars` in `str`. | Rename the functions for a while. | |

## Patterns on a `Str` (step 11)

On the same sources, the step costs the self-compile 0.9% of its allocations and no time that could be measured. On its own sources, which are longer, it takes 6.71 → 7.10 million allocations.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A match that names only whole strings says it misses `_`, as before, not `""` or `(_ :. _)`. One with `:.` or `..` on a `Str` says what it misses. | The plan says outcomes change only where cases are added, and three recorded or compared ones changed. The new messages say more. | Always the list view, and record the three again. | Remove `asNumbers` in `cover.l3` |
| ~~`::` is a `Str`'s only where the type is known.~~ Changed after review: a `Str` has its own symbol, `:.` (below). | | | |
| A head that is no code point is looked for through `as` and `or`, and reported at the head. | An alternative that never matches is refused too. | | `noCode` in `binding.l3` |
| `'a' \| 'b'` as a head is checked for dead alternatives like any or-pattern. | It is one. | | |
| A literal beginning of up to 8 bytes is compared byte by byte; a longer one takes a slice. | A slice is an allocation at every test. | Always one or the other; a primitive that compares in place. | `prefixed` in `pattern_code.l3` |
| The first code point is decoded by forms written in place, not by a call to the library. | It needs nothing new between checker and lowering, and ASCII is one comparison. It makes code larger at each use. | Private functions in the prelude. | `first` in `pattern_code.l3` |
| Code worked out from a part of a value holds it in variable 999998. | Like 999999 for a match's value. | Number them. | `held` in `pattern_code.l3` |
| The comparison with Prototype 10 leaves out a program with `:.`, or whose `::` is refused for a `Str`. | Only Prototype 11 has the one, and it words the other differently. | | `strSymbol` in `same_test.go` |

## Reading strings without `str.chars` (step 12)

Same sources, medians of 7 alternating runs.

| | before → after |
| --- | --- |
| `ty.short`, `ty.isRigid`, types in messages, prefix patterns: self-compile | 2.95 → 2.82 s, 7.08 → 6.91 M allocations, 274 → 269 MB; words and json the same |
| `str.split` at spaces and `str.lines` of 333 KB, best of 5 | 1.22 → 0.43 s, 36 → 20 MB |
| the lexer on the compiler's files (tried, **dropped**) | 0.99 → 1.07 s, 2.44 → 3.76 M allocations, 78 → 86 MB |
| self-compile with that lexer (tried, **dropped**) | 3.23 → 3.46 s, 6.95 → 8.53 M, 270 → 280 MB |

**Step 12 wins back nothing of what step 9 lost on json and words.** Their cost is `str.chars` and `str.of` as the programs call them, and the plan's step is about what else reads a string.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| **The lexer stays on `str.chars`.** | By patterns it allocates a slice at nearly every step, some more than once, where the list costs one cell a character. It fails the 5% rule. | Change the types of the text in `lex.l3`, `token_reader.l3` and `chars.l3` from `[Int]` to `Str`; only `negation` needs rewriting. Worth it once a slice costs no allocation. | |
| `str.split` searches the bytes for the separator's, from the end. `str.parse_int` reads bytes. | No list, and a slice for each part only. The parts now keep the whole text alive, which the plan accepts for slices. | Decode as before. | `std/str.l3` |
| `ty.short` is the last of `str.split ':'`. | A handful of allocations, whatever the length. The primitives are the library's only. | A library function that searches from the end. | `ty.l3` |
| A prefix pattern keeps its text as a `Str` in the checked program. | Coverage walks it by patterns. | The list of code points. | `CPrefix` in `core.l3` |

The test that makes changed declarations did not know the syntax of `name + 1` and `"ab" .. rest`, which the compiler's sources had not used before; it does now (`l3Syntax`).

## Maps and `lookup` (step 13)

The measure the plan asked for: before `lookup` was used (commit dfbf2e7) and after the two shortcuts. Times and allocations are of the same sources, medians of 7; steps are of each version's own.

| | time, s | steps, millions | allocations, millions | MB allocated |
| --- | --- | --- | --- | --- |
| self-compile | 3.23 → 3.10 | 175.4 → 172.0 | 7.05 → 6.93 | 274 → 270 |
| words | 1.12 → 1.08 | 66.5 → 65.2 | 3.07 → 3.00 | 98 → 95 |
| json (no maps) | the same | | | |

A small gain, under the 5% that would decide it, had the rule applied.

**The two shortcuts were measured on their own after review, and removed.** A `match` of `map.get`, and `option.or_else` of it, were lowered straight to `lookup`, each recognised by the shape of its code. The same code without and with them, medians of 7 alternating runs, steps counted once:

| | time, s | steps, millions | allocations, millions | MB allocated |
| --- | --- | --- | --- | --- |
| self-compile, without → with | 2.88 → 2.86 | 173.25 → 172.40 | 6.73 → 6.69 | 273 → 272 |
| words | 1.11 → 1.08 | 65.42 → 64.33 | 2.65 → 2.59 | 94 → 92 |
| json | 0.65 → 0.66 | 53.37 | 1.41 | 42 |

Under 5% everywhere, as the user had agreed. To bring them back: revert the commit that removed them, and rebuild the seed. The seed took the generations of the plan, and only the fixed point is committed. 15 recorded `obs` lines of `generated.jsonl` were recorded again: a map now shows its values without `Some`.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| `map.has` is built in beside `get`, and `std/map.l3` is only a comment. | The plan puts both in the library's file of built-ins. | `has` in L3 on `get`, which builds a `Some`. | `builtins.l3` |

## The program format (step 14)

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The reader of the old format and the mapping of its primitive numbers were in the working tree for one rebuild, and are not committed. | The committed seed is all new, and the plan removes them in the step. | Commit them and remove them after. To redo: translate the old tags and numbers in `reader.form`, and the numbers in `linker.form` while an old seed runs. | |
| The value format, which the cache uses, keeps its header 1 and tags. | `SPEC.md` leaves it open. | Drop it, or give it the new constants' tags. | `format.go` |
| A constant in a program is an integer or bytes: the writer refuses any other. | `SPEC.md` 3. | | `writer.constant` |
| A `local` with no slot is refused when a program is loaded. | `SPEC.md` 3.1. | | `resolve` in `switch.go` |

## Documents (step 15)

- `SPEC.md` section 7 asks that no nesting crash an implementation. It first did: reading a program, the linker, and the tools' reading, writing and showing of values recursed in Go. They now keep what is left in a slice (`reader.form`, `writer.form`, `resolve`, `mark`, the value format, `linker.form`, `FormatValue`, the loading of used files), and `fast/deep_test.go` runs them on a stack too small for recursion. The recursion left in Go is bounded: `quick` by `maxHeight`, a map's walks by its tree, the reading of a property's types by `maxTypeSize`, and making and shrinking a property's values by their depth limit.
- `PLAN.md` is kept as it was made, but for a line at its top.

## Compiling deeply nested source

`let xs = [[…1…]]` with `xs == xs` took 0.9 s to compile at depth 500, 4 s at 1,000 and 16 s at 2,000. The checker's `need`, which asks a class of every part of a type, built the error message, the whole type as text, at every part before it looked: roughly cubic. It now does so only when it refuses. The same programs take 0.08, 0.15 and 0.25 s (4,000: 0.43 s). `Some (Some …)` and tuples at 1,000 went from 16 s and 11 s in the checker to under 0.1 s.

**Known limitation: what is left is quadratic.** Comparing deeply nested literals compiles in time quadratic in their depth: a type written out against one that is already known (two deep literals compared with each other, or passed as two arguments of one type) is looked through at every binding, by `state.occurs`. 1,000 deep takes 0.8 s for lists and 1.5 s for tuples. It is left, as only source nested hundreds deep feels it: the user decided after review to leave it for now and note it. To remove it: not to make a fresh unknown in the checking of a literal whose type is known, or to have `occurs` skip an unknown that has just been made.

## `str.chars` and `str.of`, after the plan

json lost time and memory to bytes (steps 8 to 10). These changes to `std/str.l3` win back part of it; the machine is unchanged, and has no new primitive.

- `of` checks a list that is not ASCII without calling a function at each code point.
- `of` encodes runs of 255 code points, each by a recursion that is not in tail position, and joins them. So it no longer makes a reversed copy of the list to walk.
- `chars` walks down by the byte it is at, not the end before it, which was worked out twice at each character.

| Measured programs, one run of `Measure` | before → after |
| --- | --- |
| json | 0.70–0.74 → 0.65 s, 54.6 → 53.4 M steps, 1.81 → 1.41 M allocations, 51 → 42 MB |
| words | 1.05–1.12 → 1.09–1.13 s (noise), 65.2 → 64.3 M steps, 3.00 → 2.59 M, 95 → 92 MB |
| self-compile | the same: 3.1 s, 6.92 → 6.65 M, 272 → 270 MB |

| A `main` that does only this, best of 9, three rounds | before → after |
| --- | --- |
| `chars`, 360,000 characters of ASCII | 144 → 133 ms, 17.6 → 14.8 MB |
| `chars` and `of`, the same | 232 → 223 ms, 18 → 15 MB |
| `chars` and `of`, 312,000 characters of 1 to 4 bytes | 556 → 480 ms, 43 → 32 MB |
| `chars` and `of`, 360,000 of ASCII with one `é` in 30 | 515 → 435 ms, 42 → 29 MB |

json is still behind what it was before bytes: 0.55 s and 29 MB at step 1.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| **The runs are kept, though they cost time on one input.** Against the same code encoding a reversed list, they save 16% of json's memory and 22 to 26% on the last two rows above, at the same time on json, but take 4% more on the third row and 9% more on the fourth. | The 5% rule is about the measured programs, and json's memory is what was lost. | Encode from a reversed list: simpler, 4 million steps fewer on json, and faster on mostly ASCII text. | `runs`, `encoded` and `of` in `std/str.l3` |
| `valid` says what a code point is in place, as `isCode` did. | A call at each costs what the change saves. | | `std/str.l3` |
| No primitive was added for text. | Nothing generic was found that would gain much. About half of what `chars` still allocates on ASCII is the position, an integer past 255 boxed at each step: a table of small boxed integers in the machine would save it, and has not been measured for this. | | |

## `:.` for a `Str` (after review)

The user decided that `::` is for lists only, in patterns and expressions, and that the first code point of a `Str` and the rest are `c :. rest`, a pattern only, grouping as `::` does. The choice by type is gone.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| `:.` where the type is not yet known makes it a `Str`. `::` there stays a list's. | The symbol says which. | | `binding.l3` |
| `:.` is a token everywhere, spaced like the other binary operators, so that a line may start with it. | As `::`. | A token in patterns only. | `token_reader.l3`, `layout.l3` |
| An expression with `::` where a `Str` is wanted, or with a `Str` after it, says that `::` is for lists and names `str.of`, `..` and the pattern `:.`. A `Str` after it is found by checking it again once it was not a list. | No expression form of `:.` can be named. | The general type error. | `tailOf` in `operators.l3` |
| A missing case of a `Str` is written `(_ :. _)`. | It is what would be written. | | `cover.l3` |

The seed took two generations: first the compiler learnt `:.` while `::` still went by type, then its sources took it and the choice was removed.

## Slices without an allocation each, removed (after review)

**Removed by the user's decision.** Each slice made at run time is allocated alone again, and keeps only its own bytes.

It gave out the 16-byte headers of slices, and the integers of `length`, from arrays of 16 (`fast/box.go`). Walking a `Str` by `:.` went 0.72 → 0.68 s and 5.40 → 2.02 million allocations, by prefix patterns 0.91 → 0.80 s and 4.80 → 0.41 million, and `str.split` with `str.lines` 0.89 → 0.83 s. Self-compile, words and json did not change. It was removed because it used `unsafe` to make interface values by hand, and one short slice could keep up to 15 others and their bytes alive. It is in the history ("slices of a Str take no allocation each").

The lexer on `Str` patterns was tried again on those arrays, and **dropped**. With names built as before it made 2.25 → 1.91 million allocations but took 77 → 87 MB and 1.07 → 1.18 s. With names taken as slices, by a new `str.upTo`, it made 2.25 → 1.59 million, lexed 4.5% faster and compiled itself 1.9% faster, under the 5% rule. Without the arrays that form made 3.61 million and gained no time. It is in the history too ("the lexer walks the source by patterns on a Str", and its revert).

## The machine as its own package (cleanup)

A pass over all the Go code, for smaller and better divided code, with the language, the program format and the machine's behaviour unchanged. Files named in the sections above are as they were then: `eval.go`, `value.go`, `switch.go` and `format.go` are now in `fast/machine`, `l3.go`, `l3boot.go` and `l3tests.go` are `compile.go`, `boot.go` and `runtests.go`, and the test files have lost their `l3`.

Medians of 7 alternating runs, before → after the split, 4 cores with a load of 2 to 6:

| | time, s | allocations, millions | MB allocated |
| --- | --- | --- | --- |
| self-compile | 2.87 → 2.68 | 6.64 → 6.45 | 270 → 263 |
| words | 1.09 → 0.98 | 2.65 → 2.65 | 94 → 94 |
| json | 0.64 → 0.60 | 1.41 → 1.40 | 42 → 42 |

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The step counting is gone, with `-tags p11count`. | The measuring it was for is done, and it was in every path of the evaluator. | Keep it. | Revert "remove the step counting" |
| The format of values is the cache's own, in `fast/valuefmt.go`, with no maps or functions. It is not the old one: the cache is read again. | `SPEC.md` has no format of values, and the compiler keeps no map. A map in what it gives would make the cache keep nothing of it, which the cache's tests would show. | A format in the machine. | `valuefmt.go` |
| A run's `At` is every definition on the stack, once; the tooling keeps the lines and takes four. | The machine knows no lines. | `Def.Line` in the machine. | `Places` in `compile.go` |
| Any `make` of constants is made once, not only a constructor with no value. | It needs nothing of how a compiler lays values out, and `SPEC.md` 1 allows it. | None at all. | `constant` in `machine/check.go` |
| `StackLimit` is still one variable for every run. | As before; the compiler's stages take it too. | A limit given to `Run`. | `machine/run.go` |
| `quick` is kept beside `run`, though each form is then said twice. | Without it (`maxHeight = 0`) the self-compile takes 43% longer, words 45% and json 66%, medians of 3. | Everything on the own stack. | `maxHeight` in `machine/check.go` |
| `fast` keeps its name, though the machine has left it. | Renaming it changes every path in the documents. | `l3`, or `tool`. | |

## A definition that ends in `match`

`../l3/SPEC.md`, "A function that matches its last parameter". The parser gives it a last parameter called `match`, a keyword, which nothing written can name, and a body that matches it, so nothing after the parser is new. The error for the other way of writing it is the checker's (`written` in `definitions.l3`). 133 definitions of the compiler, the library and the programs were rewritten. The seed took two generations: the parser first, then the error and the sources.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The arms are indented by exactly one tab. The arms of an ordinary `match` may be further in. | The spec says one tab. | Any depth, as `match`. | `lastMatched` in `parse.l3` |
| The error is only for a last parameter that is a name. `f (_ as x) = match x` is still accepted. | A pattern cannot be left out with the name: what it binds or says would be lost. | Refuse `_ as name` too. | `written` |
| The error is for the match on the line of the `=` as well as below it, and a guard is a part of its arm, so one that reads the parameter counts as that arm reading it. | Both are the whole body. | | |
| An arm whose whole pattern is `_` may read the parameter and the definition still has to end in `match` (decided by the user): the arm binds it. `_ as p` and alternatives with `_` are not the pattern `_`. | The name costs nothing in that arm. | | `endsInMatch` |
| The message says to write the parameter's name in place of `_`, which is free once the parameter is gone, so no body changes. | | | |
| It is reported once the parameters are bound and before the body is checked, so before any mistake in the arms' types or coverage. | The arms are to be rewritten anyway. | After the body. | `definition` |
| `name p1 … match` is on one line. A `match` on the next line is "expected a parameter or =". | As the parameters are. | | `defParams` |
| The comparison with Prototype 10 gives it `name … matched_ = match matched_`, and leaves out a program that is refused for the form. | Only Prototype 11 has it. Lines stay numbered alike. | Leave out every program that uses it, the compiler's own examples among them. | `writtenOut`, `endsInMatch` in `same_test.go` |

## Constructors named with their type

`../l3/SPEC.md`, "Constructors are named with their type". The parser makes the name of a constructor `Type.Name`, one string, and a built-in one stays `Name`, so the syntax tree and everything after it are as they were: only how a constructor is looked up, shown and said to be wrong changed (`ctorFind` in `env.l3`). The compiler's own constructors lost the letters that kept them apart. The seed took two generations: the compiler first learnt the names, then its sources took them.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A user's constructor still may not be called `Some`, `None`, `Ok`, `Err`, `True` or `False`, though `T.Some` would not be mistaken for one. | The spec says nothing, and refusing is easy to lift. | Allow it. | `addCtors` in `typedecls.l3` |
| A property's value has the prefix that the test's file uses for the constructor's file. A file that it does not use is given the last part of its path, which the test's file could not write without a `use`. | It is what would be written. | The whole path, or no prefix. | `prefixOf` in `properties.l3` |
| A record in a failed value, a message or a record pattern is named as before, without a prefix. | The spec says records are as they were. | Prefix them too. | `definitionOf` in `properties.l3` |
| A missing case names a constructor with the prefix that the matching file wrote, taken from the pattern at hand. | It is what would be written. | | `writtenSiblings` in `binding.l3` |
| The advice to "write (Some x) as y, (h :: t) as xs or (A \| B) as c" is unchanged. | `A` and `B` stand for any pattern. | Use numbers in the example. | `asMessage` in `stream.l3` |
| A constructor's name alone is answered with every way to write one of that name: the file's own and those of `pub(all)` types of the files it uses. | There may be several. | The first. | `writings` in `env.l3` |
| `T.Name { … }` is read as a record, and refused as `T.Name is not a type`, as `Name { … }` was. | Constructors have no named fields. | A message of its own. | `constructor` in `exprs.l3` |
| The comparison with Prototype 10 gives it constructors without their types, and takes the types off what Prototype 11 says. It leaves out what Prototype 11 refuses in words of its own, and what Prototype 10 refuses for two constructors, or a constructor and a record, of one name. | Only Prototype 11 has the names. | | `namesApart` in `same_test.go` |

## Chained comparisons

`../l3/SPEC.md`, "Chained comparisons". The parser makes a `Chain` of the two, and the checker lowers it to an `If` of the two comparisons, with the outer sides bound to locals where the middle computes something (`chain` in `operators.l3`). The rule for ranges is checked at each `and`, between each operand on its left and each on its right, and in a condition whose `is` binds, between each operand and those after it.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A third comparison, or `>`, `>=`, `==`, `!=` or `is` in a chain, gets the message there was: "comparisons do not chain: use and, or brackets". | The spec gives none. | One that names `a < b <= c`. | `unchained` in `exprs.l3` |
| Any two operands of one chain of `and`s, across brackets, not only neighbours (decided by the user: the order of evaluation is no concern in a pure language). Operands under `or` or `not` are not of the chain. | | | `unrangedSides`, `unranged` |
| **With a `?` between the two comparisons, rewriting can change which result is returned**, as the `?` may then run after both comparisons, or not at all where before it did (noted to the user). The same goes for an operand that stops the run, such as a division guarded by an operand between. | The rule is on every pair. | Let such pairs be. | `bothWays` |
| Where an `is` between the two binds a name that a bound reads, the message adds that the chain goes after it. Else it gives the chain only, and where to put it is the writer's. | A chain before that `is` would not compile. | Write out the whole `and`. | `apart` in `comparisons.l3` |
| A name is a local's, or a top-level value's or constant's of this file or another (`list.limit`). A field, `r.x`, is no name. | The spec says where what is compared twice is not a name, `and` is as before. | Fields too. | `nameOfValue` |
| The message writes the bounds in full, from the syntax, so that the chain can be pasted: brackets only where needed, a pipeline as the call it is, and `_` fields of a pattern left out. | The checker has no source text. | Keep the text of the source. | `operand` in `rewrite.l3` |
| A bound that takes lines, which only a lambda with a block in brackets can be, is written `low` or `high`, and the message says that a `let` before names it. | It cannot be pasted on one line. | Write it over lines. | `apart` in `comparisons.l3` |
| The range rule is reported after both sides are checked, so after their other mistakes, and also where the rewritten chain would compute the upper bound later or earlier than the `and` did. | The spec asks for the chain wherever the name is bounded from both sides. | | `binary` |
| The comparison with Prototype 10 gives it a chain of names and literals as two comparisons, and leaves out what Prototype 11 refuses for a range, and any other refusal of a source with a chain. | Only Prototype 11 has chains. | | `chainsApart` in `same_test.go` |

## A check on its own line

`../l3/SPEC.md`, "A check on its own line". The parser makes it a `Line`, as it does a marked call with no `let`, and the checker a `Let` of a variable that nothing reads (`checking` in `matching.l3`). The error for `let _` and `let ~` is beside it (`needsLet`).

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The `?` is the last thing on the line: `(check n ?)` is not a check, and gets "a block is any number of lets and then one expression". | The spec says the line ends with `?`. | Look through brackets. | `asks` in `exprs.l3` |
| A value that nothing gives a type, as of `stop : Str -> Result a e`, is a check's, and `let _` of one is refused. | It can be written as a line, which is to be the only way. | Keep `let _` for it too. | `needsLet` |
| `let _ = (e ?)` is refused like `let _ = e ?`, though the line then needs its brackets off. | The brackets change nothing. | | |
| A line with marks is as before, and so is `let _ = f @st x ?`, also where the value beside the state is `~`: the line `f @st x ?` would give back the state only. | The spec says a line with state marks is as before. | | |
| The comparison with Prototype 10 gives it a check as `let _ = …`, and leaves out what Prototype 11 refuses in words about a check. | Only Prototype 11 has them. | | `checkLines`, `checksApart` in `same_test.go` |

## A check that runs only when a condition holds

`../l3/SPEC.md`, "A check on its own line". Decided by the user that there is one way to write it. It is looked for where a check line is typed (`conditionalCheck` in `matching.l3`), and in the parser for `if c then check x ? else ~` (`ended` in `parse/exprs.l3`).

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| Refused only where one of the two outer branches gives nothing. `(if c then check x else if d then check y else Ok ~) ?` stands, and so does an `if` with checks in both branches. | Without `else`, each would need its condition written twice. | Refuse any branch that gives nothing, however deep. | `conditionalCheck` |
| `match` arms that give `Ok ~` stand (decided by the user). | | | |
| Only on a check line: `let a = (if c then check x else Ok ~) ?` stands. | It is not a check line. | Refuse it where the value is `~`. | |
| The message writes the condition, as `not (c)`, `c` for `not c`, and `is not` for `is`, and no check. | The branch may take lines. | Write the lines. | `asIf`, `negated` |

## Alternatives that differ in one part

`../l3/SPEC.md`, "Alternatives that differ in one part". It is looked for in the syntax (`joined.l3`), after the reachability of the pattern's alternatives (`live` in `binding.l3`).

**Only neighbouring alternatives are merged (decided by the user).** The rule first took any two, and writing what it said could then try alternatives in another order: `(1, x, _) | (x, _, 2) | (3, x, _)` was to be `(1 | 3, x, _) | (x, _, 2)`, and `(3, 4, 2)` then gave `x` as 4, not 3.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The alternatives of an or-pattern in brackets among others count as of the one or-pattern: `((1, 2) \| (3, 4)) \| (1, 5)` is refused. | The brackets change nothing. | Only those written side by side. | `flattened` |
| The message writes the whole or-pattern, the outermost first, with each two merged that can be, from the left. There can be other ways to merge them. | One message says all that is to be done. | Only the first two. | `unjoined` |
| A record whose every field is `_` is written `R {}`, not `_`. A record written in any message that says what to write leaves out its `_` fields. | The fields are left out one at a time, and `R {}` still says the type. | `_`. | `within` in `rewrite.l3` |
| A differing part with `_` is `_` also where the `_` is one of several alternatives there, as `(3, 0) \| (1 \| _, 0)`. Alternatives with `_` that no neighbour is merged with, as `Some (1 \| _)`, stand as before. | Only the merge is changed. | | `oneOf` in `joined.l3` |
| A number and a character of the same value are alike. A list and a `::`, or a string and `:.`, are different heads. A field left out of a record pattern is `_`. | The first says what is matched; the others are other ways to write a pattern, which the spec says nothing of. | Compare what is matched. | `same`, `aligned` |
| It is reported after "this alternative is never reached", so `(1, _) \| (1, 2)` gets that. | The merged pattern would be refused for it. | First. | `live` |
| The comparison with Prototype 10 leaves out a program with such alternatives; `TestStrPatternsRandom` counts them. | Only Prototype 11 refuses them. | | `unjoinedApart` in `same_test.go` |

## The L3 code tidied

A pass over all the L3 code: the compiler, the library and two of the example programs, with the language, the messages and the machine unchanged. The compiler's files are now in a folder for each stage (`fast/README.md`). Files and names in the sections above are as they were then: `token_reader.l3` is `lex/reader.l3`, `ctorFind` is `find` in `check/constructors.l3`, `written` in `definitions.l3` is `endsInMatch`, and `operators.l3` has `check/arithmetic.l3` and `check/comparisons.l3` beside it.

The new compiler was compared with the one before: it compiles the old compiler's sources, and each program of `l3/programs`, to the same bytes.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| Folders by stage. | Splitting the large files gave about 50, too many to find one's way in. | One folder. | `git mv` and the `use` lines |
| A walker matches its last parameter where no arm reads it, but for the checker's own entry points, which take the context, the state, what is checked and the type it must have, in that order, and the parser's, which take the tokens first. | One order for all of a kind reads better than the shorter form. | Reorder them too. | |
| The behaviour programs, and `core`, `edges`, `layout`, `props` and `count`, are as they were. | They are what the tests run, written to go through constructs, and `count` is the example of the specification. | Tidy them too, and record again. | |
| `testdata/l3expect/programs.jsonl` was recorded again for `words.l3` and `json.l3`. | Their tests moved to other lines; nothing else changed. | | |
| The `Str` forms of the lowering still decode and encode UTF-8 apart from the library. | What the library encodes with is private to it, and making it `pub` would add to what every program can use. | A `pub` `str.bytes`. | `lower/utf.l3` |

## A mark on a field

`../l3/SPEC.md`, "State marks". The parser reads fields after `@name`, so a mark is `.field`s on an `At`, and nothing of the syntax tree changed. The checker passes the field to the call, and then binds the local again to a copy with each new state in its place, made as a `with` with paths is (`again` in `stating.l3`).

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| "Another argument may not read it" is about an argument that is the local or a field of it, also in brackets. A call inside an argument, `f (g w) @w.a`, is allowed and sees the old value. | As `x @a (f a)`, which the section allows. | Refuse any mention of the field. | `clash` in `stating.l3` |
| A whole local's mark is beside no argument that is the local, as before, so `f w.a @w` is still allowed. | The rule on fields is under marks of a field. | Refuse it too. | `clash` |
| Each field on the way to a marked one counts as read, also for unused fields. | The call is given `w.a.b`, which reads both. | Count the last only. | `reading` |
| The record's type must be known where the call is checked, as for reading the field. | As `.field`. | | |

## An `if` without `else`

`../l3/SPEC.md`, "An `if` without `else`". The parser takes a line that starts with `if` and has no `else` after the block below its `then`, and makes a `Line` of a new `When`, whose body ends in `End`. The checker checks it as an `if` that gives the locals that the body marks (`whenever` in `matching.l3`), and binds them again, so nothing after the checker is new.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| What the `if` binds again must be read after it, also where the body itself read the new value: `the new n that @n binds in this if is never used after it`. | The meaning given is `let n = if …`, whose `n` would be unused. | Count a read inside the body. | `walkWhen` in `references.l3` |
| A `let` with `?` or one with neither is not "a mark or a check": a body needs a marked line or a check, though a marked `let` counts. | The spec names those two. | Count any `?`. | `acts` in `parse/exprs.l3` |
| The body is indented by exactly one tab. | The spec says one tab. | Any depth. | `whenever` |
| `if c then x` on one line, and an `else if` after a body of state lines, get the messages they got before. | An `if` with `else` is as before. | Say that one may leave out `else`. | `elseless` |

## Conditions under one pattern, and names bound by `is`

`../l3/SPEC.md`, "Conditions under one pattern". The parser makes a group the body of its arm, an `if` for each condition, each the `else` of the one before (`group` in `parse/exprs.l3`); where no `else` is written, the last has `Pass` in its place, and the checker makes an arm with a guard of each condition (`passing` in `matching.l3`), so coverage, reachability and the lowering see guarded arms. An `if` or a guard whose `is` binds names is checked operand by operand of its `and`s (`conditionsOf` in `matching.l3`), and becomes `When`, or conditions of the arm. The lowering writes what follows a failed condition once: as what a `fall` leads to, or as a function where a `?` is in the way (`steps` and `asking` in `lower.l3`).

`else` is optional: a group without it falls through to the arms that follow, so that guarded arms of one pattern can still share a later arm of another. To keep one way to write things, such a group needs two conditions (one is a guard), and an arm of the same pattern straight after it is refused (it is the group's `else`).

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The same pattern means the same shape (decided by the user): a name is `_`, and `p as name` is `p`. A field left out is `_`, and a number and a character of one value are alike. Alternatives are compared in order, so `1 \| 2` and `2 \| 1` are two patterns, and so are `R {}` and `_`. | Neighbouring arms of one shape match the same values. | Compare what is matched. | `bare` and `same` in `joined.l3` |
| So after a guard on a name or `_`, a catch-all is not an arm of its own: the two are a group with `else`. A guard stays on the line of its pattern only before an arm of another shape. | It follows from the rule. | | |
| The error says to use one set of names, and does not write the group out. | Which names to keep is the writer's choice, and the bodies would have to be rewritten. | Write the pattern. | `arms` in `matching.l3` |
| A `?` is refused in a condition under a pattern, as in a guard, though the condition of an `if` may have one. | The spec says nothing, and refusing is easy to lift. | Allow it. | `unasked` in `matching.l3` |
| A pattern with a guard has no conditions below it. | The spec speaks of a pattern with no `=>`. | Let the guard hold for all of them. | `arms` in `parse/exprs.l3` |
| The lines of a group are indented by exactly one tab more than their pattern, and `else` alone is no group. | The spec says one tab, and one or more `if`. | | `group`, `conditions` |
| A pattern after `is` that every value matches is refused, with names or without (decided by the user). `every value matches` is the checker's own irrefutability, so a constructor of a type with one constructor and alternatives that together cover count. | It tests nothing. | | `telling` in `matching.l3` |
| With names, the message names `==`, `let` and writing the value out, and does not write the code. | The value may not be one that a `let` before can give, as in a guard. | | |
| `value is not pattern` is a node of its own, so that it is not taken for an `if` on an `is`. | It binds nothing. | | `Denied` |

A guard of a `match` that has a `?` and is followed by more code gave its value to what followed the `match`, and the run stopped with `if needs an integer condition`. This was so before these changes, and is fixed in its own commit.

## Brackets over several lines

`../l3/SPEC.md`, "Brackets over several lines". The shape of brackets is looked at in the tokens after layout (`lex/brackets.l3`); that a record with fields is broken, and a record pattern is not, in the parser (`broken` and `unbroken` in `parse/braces.l3`). The user added that a record with fields is always broken. What was decided without asking:

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| Where two brackets open on one line and close on later lines, with nothing between the closers taking a line, they close on one line: `})`. This amends "the closing bracket is on a line of its own". | `(R {` … `}` / `)` is a common shape, as `Ok (` a record `)`. | A line for each closer. | `closed` in `lex/brackets.l3` |
| A record pattern is written on one line, however long. The user is being asked. | It is what the user said for now. | Break them as values are. | `unbroken` |
| A record with fields in the braces of a backtick string is refused: it is named with `let` first. | The braces cannot take lines. | Allow one line there. | `broken` |
| The `with` of an update is on the line of the `{`, with what it updates. So `{ R { … } with … }` and `{ { r with … } with … }` cannot be written: name the base first. | The spec's shape has `x with` on the first line. | Let the base take lines, with `with` on the line that closes it. | `closed` |
| A record in a condition, a guard's condition, a `test` line or a one-line `if` is allowed, and breaks the line there. | Nothing new is needed, and it is refused nowhere. | Refuse, and ask for a `let`. | |
| `(…)` round one thing has no items: no rule for what is on its lines, only for its closing bracket. `(x,)` is refused only when the `(` and `)` are on different lines; on one line the `,` is, as any last `,` there. | It is how a long expression is wrapped. | | `separates` |
| A `,` ends a lambda's body that has its lines below, so any item may be one. The older text, that only the last may be, is gone. | One item to a line needs it. | | `comma` in `lex/layout.l3` |
| No line starts with spaces, inside brackets too, and so no line starts with `,`. | Items are indented with tabs. | | |
| What a failed test shows, and `p11`'s other output, writes records on one line. The range error writes `low` or `high` for a bound that holds one. | It is not source that is read back. | Write output broken too. | |
| Record types are broken in `type` declarations. A signature or `alias` has no syntax for one. | | | |

In the recorded cases of `fast/testdata/l3expect`, updates whose base was itself a record were given a function or a constant for it, so that they still run. Some cases that were refused before for another reason are now refused for their brackets.

The self-compile takes 4.75 s where it took 4.29 (9.86 million allocations for 9.14), on compiler sources that are 10% more lines. words and json are within noise.

## Where to go next

Speed, roughly by what there is to gain:

1. **`str.chars` and `str.of`** are still most of what json lost (above).
2. **Integers without an allocation.** An integer past 255 is allocated wherever arithmetic makes it, such as a counter or a position (measured since: A performance pass).
3. **Patterns on a `Str`** slice wherever a `rest` is bound and take `length` for it. A primitive for the end of bytes from a position would spare the second.
4. **`Some` built to be taken apart** elsewhere: `match` on `list.find`, `list.nth` and the programs' own functions. Putting small functions in place would cover `map.get` too.
5. **Matched tuples** (`match (a, b)`) were dropped by the 5% rule; a program that matches them in loops would gain.
6. **A decision tree** for arms inside a tag and for tuples of constructors.

Simplicity:

1. `quick` and `run` in `machine/` say each form twice.
2. The `Str` pattern lowering decodes and encodes UTF-8 itself (`lower/utf.l3`), apart from the library's (`std/str.l3`): one of them could use the other.

## What a failed test says

Asked for: the values of the comparison that failed. What was decided without asking:

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The test's code gives the values when it is False. A passing test runs the same comparisons in the same order, with a side that computes something held in a local. | Nothing is run twice. | Run a failed test again, with other code. | `l3/compiler/check/shown.l3` |
| Told: comparisons that make the value, through `and`, `let`, `if` branches and `match` arms. Not `or`, `not`, `is`, or a comparison inside a function the test calls. | With `or` two comparisons failed, and `is` has one side. | Tell both of `or`. | `roots` and `stepOf` there |
| Values of another file's types are written in full, also where its constructors are not `pub`. | It is a message for whoever is at the code. | Write `…` for them. | `seenBy` in `check/properties.l3` |
| A map is written `{key: value}`, as a property's failure already did. | L3 writes no map. | `[(key, value)]`. | `fast/write.go` |
| More than 200 characters of a value are cut, from 60 before the first that differs. A value is written to 200 deep and 65,536 parts, and a type read to 200 names. | A value can be any size. | Show all. | `fast/compared.go` |
| A record of another file is now written with its prefix, in a property's values too. | It is what source writes. | | `definitionOf` in `check/properties.l3` |

## What `as` and an undefined name say

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The pattern is printed from its syntax with the brackets it needs. Where alternatives follow the name, the message writes `(p \| …) as name`. | The others are not read yet. | Read on, and write them all. | `l3/compiler/parse/patterns.l3` |
| `add use str` is said only where the name is before a `.`, and for the library's files by a list, which a test holds to the folder. It is said whether or not the file has what follows the `.`. | A bare `str` is rarely meant as the file, and a file that is not used is not read. | Read the library's files to see. | `notDefined` in `l3/compiler/check/infer.l3` |

## A pipeline and its call

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| Calls of calls are typed as one call, however they are written: `(f a) x` too, not only `\|>`. The code is unchanged. | A pipeline is `(f a) x`, and the two were to type alike. | Mark a pipeline in the syntax, and join only that. | `apply` in `l3/compiler/check/calls.l3` |
| Evaluation is not made the same: `x \|> f a` runs `f a` before `x`, `f a x` runs both arguments first. So only which of two stops is reported can differ. | The fix asked for is of typing. | Lower a pipeline to the one call. | `lower/` |
| Still so, both written ways: a lambda that is itself the function, `p \|> (\x -> x.f)`, is checked before `p`, so `p`'s type is not known in it. | The spec says so. | Check the argument first. | `called` in `check/calls.l3` |

## More of the library

Asked for: `str.find`, `span`, `span_end`, `strip_prefix`, `split` at a `Str`, `list.range`, `filter_map`, `try_map`, `try_fold` and `map.remove` (primitive 15). What was decided without asking:

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The mark, or prefix, comes first: `str.find "](" text`, `str.strip_prefix "- " line`. `find ""` finds `""` at the start. | As `split`, and it reads with a partial call. `""` is at the start of every text. | `None` for `""`. | `std/str.l3` |
| A mark of two bytes or more is searched for by two-way matching (Crochemore and Perrin). | The mark may come from the input, and the plain search takes the product of the two lengths. | The plain search: about 50 lines less. | `search`, `plan` in `std/str.l3` |
| `str.lines` has a loop of its own for the newline. | Through `split` it brought the two-way search into every program that reads lines. | `split "\n"`. | `lines_back` |
| The library's definitions that nothing reaches are left out before the check, by a pass of the checker. Types, aliases, tests and the prelude are kept. | Every definition added to a used file was checked and lowered: a small program took half as long again to compile. | Accept it; or drop them after the check, which saves less. | `check/prune.l3`, and `check all` in `check.l3` |
| A file of the library that lost definitions is not checked for unused things; a test compiles each by itself, which keeps it whole. | What only the lost definitions used would be reported. | Check before leaving out. | `unit` in `check/unused.l3`, `prune_test.go` |
| Prototype 10 is given the new functions written in L3, in a file of the comparison's. | Programs that use them stay compared, and it is a second account of what they give. | Leave such programs out. | `standIn` in `same_test.go` |
| `l3/programs/behaviour/` keeps its hand-written `range` and `somes`, and so do the programs' functions on lists of code points. | The first are there to go through constructs; the library's functions are on `Str`. | | |
| Commit 6891b4a has a test of `map.remove` that does not compile; the next one fixes it. | It was committed by mistake, and history is not rewritten. | | |

The self-compile is about 4.6% slower (3.66 to 3.83 s, six alternating runs), the pass included, on sources that are not quite the same. words and json are within noise. Reading 2 MB of lines went from 1.4 s to 0.9 s.

## Programs that read and write (`io.Step`)

The design is the user's: `io.Step` with `Done`, `Fail`, `Write`, `Read` and `ReadAll`, every `main` a `Str -> io.Step` of the command's argument, `io.filter`, `io.run`, no new form or primitive. What was decided without asking:

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| `io.try_filter` is added for a filter that may fail. | `json`, `interp` and four programs of `behaviour/` would each have written the same four lines. | Only `filter`. | `std/io.l3` |
| In `io.run`, `Fail text` adds a last item `"fail: "` and the text. | So a test can tell failing from writing. A `Write` of that text looks the same. | The text alone; or drop it. | `acted` in `std/io.l3` |
| In `io.run`, `ReadAll` gives the lines left, each with a newline, and a line is taken as given, even with a newline in it. | It is the input that those lines would be in a file. | Join without a last newline. | the same |
| `Fail` writes its text exactly, with no `p11:` before it and no newline added. `json` adds the newline itself. | As `Write`. | Add one. | `cmd/p11/l3.go` |
| `p11 file.l3` still runs the tests, and `main` runs when there is an argument, which may be `""`. `-stdin` is removed. | One way to say each. | A flag that runs `main` with `""`. | `cmd/p11/main.go` |
| A `\r` before a newline stays in the line `Read` gives. | As `str.lines`. | Take it off. | `line` in `host.go` |
| Input that is not UTF-8, or cannot be read, ends the program with a message and status 1. | As a run's input was refused. | Give the program an error. | `host.go` |
| A closed pipe on the standard output ends `p11` by the signal, with no message, as Go does by itself. Other write errors are reported. | What other commands do. | Report it too. | |
| There is no time limit on a program, as before. | One that waits for a person has none to give. | A flag. | |
| The stack limit is per application: each starts with an empty stack. | It is what waits for a value, and nothing does between two. | | `Apply` in `machine/run.go` |
| A stage of the compiler is still a `pub` function of any type, not a `main`. | It takes and gives values that are no text. | Make each stage a program that reads and writes. | `boot.go` |
| The interpreter's argument is `"prompt"`, or `""` to run all of the input as a program; the game's is the seed, and its command files no longer start with a `seed` line. | `main` has the one argument. | Pass the program as the argument. | `l3/programs/` |
| At the game's end it writes the map and stops, and reads no more commands. `quit` and `help` are commands of its loop only. | It is played a line at a time. | | `l3/programs/game.l3` |


Medians of five alternating runs, before and after (words and json now run through the host): self-compile 4.28 and 4.30 s, words 1.07 and 1.10 s, json 0.68 and 0.67 s; allocations unchanged. The game and the interpreter's prompt stay at 27 MB from 1,000 to 100,000 lines.

## The formatter

Asked for: a formatter of L3, written in L3, with one layout for every file, no limit on a line's width, and only the writer's choice of one line or broken kept. The rules are in `l3/FORMAT.md`. What was decided where what was asked was silent or pulled two ways, each time the strictest:

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A call with a broken argument is broken: in brackets, one argument to a line. `list.map (\x ->` … `) xs` is no longer written, and `Ok (P {` … `})` takes `Ok` and `P {…}` on lines of their own. | "What holds something broken is broken", and "one argument per line". | Let a call whose only broken argument is the last one keep it on its line. Much shorter, and a second layout for a call. | `applied` in `format/exprs.l3` |
| A broken body hugs `=`, `=>` or `->` only when it starts and ends with brackets, or is a lambda; operators, `match`, `if` and blocks go below. | Bodies that open a bracket read as one thing; anything else broken starts a line. | Every broken body below, records too. | `hugs` in `format/piece.l3` |
| A one-line `if` that is the body of a definition, arm or test goes below and is broken; as a `let`'s value, a lambda's body or an argument it stays. | A body that is an `if` goes below; the others are `if`s inside expressions. | Break the `let`'s too. | `lined` |
| Brackets stay where taking them away changes the syntax tree, even where the program would mean the same: `(f a) b`, `(x).y`. | The formatter reads no types or scopes, and what it writes is compared by tree. | Remove them, and compare after name resolution. | `format/exprs.l3` |
| `x?` and `(…)?`, but `f x ?`. | Both were written; one had to be chosen. | Always a space. | `tried` |
| A broken `or`-pattern has one alternative to a line, as a broken chain has one operator to a line: a long list of keywords becomes a tall one. | The same rule as for operators. | Keep the writer's lines. | `alternated` in `format/patterns.l3` |
| Types are written on one line, patterns too but for lists, tuples and alternatives. A `type` of constructors keeps the choice, with a leading `\|` only when broken. | They were not among what may be broken. | | `format/types.l3`, `typeDecl` |
| Tests stand together only when each is one line with no comment. | A test over several lines, or with a comment, reads as a definition. | Any neighbouring tests. | `spaced` in `format.l3` |
| All `use` lines go to the top. A comment above a `use` moves with it; those above the first stay. | Definitions are not moved, `use` lines are sorted. | Sort each run of `use` lines where it is. | `arranged` |
| Puns are left as written (`x` and `x = x`). | They are spelling, not layout. | Always the pun. | `field` |
| The formatter is a stage of the seed, run by `p11 -fmt` and `-fmt-check`. It takes only what parses, and `format.go` refuses what does not parse to the same tree with the same comments. | One binary, no files to find at run time. | A program run on the standard input, which could not be checked by itself. | `format.go` |

One empty line after a file's header is kept, which was asked for afterwards: the header is all the comments above the first line of code. Not kept: the empty lines between comments, and a `match` or `if` condition broken over lines is legal but reads poorly (the body is at the depth of the condition's second line), as the layout allows no deeper body.

Reformatting the sources moved lines, so the line numbers in `fast/testdata/l3expect` were recorded again (nothing else in them changed), and the Prototype 10 comparison now looks for a `:.` on the line in the text Prototype 10 was given.

## A performance pass

Asked for: the cost of the day's features, and the biggest wins. Machine: 4 cores, noisy (the same binary varies by 20%), so each figure is a median of alternating runs.

**Where the growth came from.** More source, not a slower compiler. On the same sources, the compiler before the formatter (167eb24) and after it (c53a4ed) differ by about 6%, in `lex` and `check`. From the `str.chars` change (0275409) to 167eb24 the sources grew 32% and the self-compile 39%. The formatter then added a sixth stage, which compiles `lex` and `parse` a second time: 4.1 to 6.1 s, 9.1 to 14.1 million allocations.

| Medians, before (c53a4ed) → after | time | memory |
| --- | --- | --- |
| self-compile | 6.3 → 4.8 s | 593 → 556 MB allocated, 14.1 → 13.5 million allocations |
| words (in `Measure`) | 1.01 → 0.74 s | 95 MB |
| json (in `Measure`) | 0.64 → 0.47 s | 43 MB |
| words, as `p11` runs it, 418 KB | 1.28 → 1.11 s | 32 MB peak |
| json, 148 KB | 0.79 → 0.60 s | 27 MB |
| a `Str` walked by `:.`, 2.1 million characters | 1.14 → 0.70 s | 18 MB |
| the same through `str.chars` and a list | 0.71 → 0.52 s | 20 MB |
| `markdown.l3`, 70 KB | 0.73 → 0.57 s | 18 MB |
| `interp.l3`, `fib(21)` | 0.83 → 0.76 s | 18 MB |
| `-fmt-check` of `parse.l3` and `lift.l3` | 0.70 → 0.30 s | 33 → 35 MB |
| the tests of `words.l3`, `-nocache` | 0.26 → 0.23 s | 30 → 25 MB peak |

What was done:

- **A simple form is a Go function** (`machine/quick.go`), made when the program is loaded, with shapes of their own for a slot, a literal, a field of a pair, integers that stay small and a comparison that is only tested. It was the big win: self-compile 17%, words 23%, json 28%. The format of programs and what they mean are unchanged.
- **A slice to the end of bytes** takes no integer for their length. A `Str` walked by `:.` is 23% faster, with half the allocations. It is the same two primitives, seen together by the machine; no new one.
- **Coverage** builds no second list of a type's constructors: 6.5% of the self-compile's memory.
- **`-fmt` and `-fmt-check`** do not parse a file twice more to compare it with itself when the formatter gives it back unchanged, which halves them.
- **The formatter's stage is decoded only to format.** Without this, the functions above cost a small compilation 4 MB, 13%; with it the peak is 5 MB below where it was.

Dropped, as under 5% or noise:

| Tried | Measured |
| --- | --- |
| The run's loop reads an argument in a slot without calling its function | words -7% to +6%, self-compile the same |
| One function for each of the first slots, shared | peak memory of a small compilation 34 → 34 MB |

Looked at and not tried:

- **Small functions put in place.** Calls (the frame, its mark, the pool) are now about 15% of a run, and only some are of functions that could be put in place. It would change which functions a run that stops reports.
- **A table of small integers, already boxed.** Integers are about 5% of the self-compile's allocations, and 8 bytes each, and the table would add over 1 MB to every process.
- **A higher `GOGC`.** The collector is 15 to 20% of the self-compile. It would trade memory for it.
- **Parsing shared files once across the stages.** It would speed only the building of the seed.
- **The text of a `Str` walk** still takes a slice at each character, as a slice is a new value of Go.

## One evaluator

The machine had two: Go functions made of the small forms, and a loop with its own stack for the rest (`eval.go`, `stack.go`), which said each form a second time. Now every form is a Go function (`machine/compile.go`) and a call is a Go call (`machine/run.go`). Nothing of the format or of what a program means changed.

Medians of five runs (`P11_BENCH=. go test -run 'Perf$' -v`, 4 cores with a load of 3 to 6, so about ±10%). `peak` is the most memory of the process.

| | time s, before → after | peak MB | |
| --- | --- | --- | --- |
| self-compile | 5.26 → 3.92 | 66 → 58 | |
| words | 1.00 → 0.77 | 39 → 40 | |
| json | 0.52 → 0.42 | 38 → 39 | |
| fib | 0.31 → 0.15 | 33 → 26 | calls |
| deep | 1.41 → 1.19 | **80 → 498** | recursion 200,000 deep |
| loop | 5.48 → 4.30 | 33 → 26 | tail loops |
| alloc | 0.95 → 0.74 | 33 → 26 | |
| maps | 1.04 → 0.72 | 33 → 26 | |
| bytes | 1.70 → 1.39 | 33 → 26 | |
| integers | 0.64 → 0.61 | 33 → 26 | |
| closures | 0.36 → 0.24 | 33 → 26 | |
| switch | 0.44 → 0.38 | 33 → 26 | |

**The costs, to be judged:**

- **A level of recursion takes about 3 times the memory** (Go's frames: 420 to 700 bytes a level, where an entry of the old stack and its frame were about 170). So the usual 1 GB now holds about 1.6 million calls of a simple recursion, where it held about 6 million. `-stack-mb` raises it.
- **Deep recursion has a higher peak**, as above. Go's stack is a power of two, is copied to grow, and counts towards when the heap is collected. A runaway recursion at the usual limit peaks at 1.68 GB of memory (1.53 GB before) and ends in the same 2 s.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The stack is counted, not measured: 256 bytes for a call, 128 for each level of forms that waits in it, 16 for a slot. | Go does not say how much stack is in use. The counts are near what Go takes (`TestStackCounted`). | Count less, for deeper recursion within the same limit. | `callBytes`, `levelBytes` in `run.go` |
| Go's maximum stack size is raised to 4 times the limit, for the whole process, and never lowered. | So that a count that is short of the truth cannot be a crash. | Leave it to the host. | `room` in `run.go` |
| A call in tail position returns a mark to the call that waits for it, which goes on in the same frame. | One way for every tail call, whatever is called. | A jump for a call of itself; no gain looked for. | `invoke` in `run.go` |
| The frames of a run are slices of chunks that are never copied. A frame is cleared when it is left. | No allocation for a call, and nothing kept alive. | A pool, as before. | `frame`, `drop` |

## After one evaluator

- **Arithmetic** (all five operations) is done in place on integers that fit, and a slot with a literal is read without a call; the same for a comparison of a slot with a literal. `mod` no longer allocates the quotient too. The tail-call mark is tested by its type. Arguments that have no frame yet are kept in a stack of the run's, not allocated. The tail loop benchmark went 4.26 → 3.45 s (−19%) and 24.2 → 20.5 million allocations, maps −12%, fib −15%, deep −15%; nothing got slower.
- **The collector is run at `GOGC=200`** by `p11` (not by the machine, which leaves it to its host), unless `GOGC` is set: a trade of memory for time, to be judged. Benchmarks under `go test`, 100 → 200 (400):

  | | time s | peak MB |
  | --- | --- | --- |
  | self-compile | 3.80 → 3.43 (2.99) | 60 → 80 (115) |
  | words | 0.73 → 0.59 (0.49) | 39 → 59 (78) |
  | json | 0.38 → 0.33 (0.31) | 39 → 55 (86) |
  | tail loop | 3.44 → 3.14 (2.80) | 26 → 33 (49) |
  | closures, switch | 0.29, 0.33 → 0.22, 0.22 | 26 → 33 (50) |

  Through `p11`: the word counter on 2 MB 2.49 → 2.07 s and 153 → 196 MB; its tests 0.21 → 0.14 s and 26 → 28 MB; `-fmt-check` of two files 0.26 → 0.22 s and 29 → 37 MB. To reverse: `gcPercent` in `cmd/p11/main.go`.

### Where it stands

Before this work → after it, medians of 7 runs under `go test` (so without `p11`'s `GOGC=200`). The load was uneven between the two (7 and 2), so read differences under 15% as noise.

| | time s | million allocations | peak MB |
| --- | --- | --- | --- |
| self-compile | 5.21 → 3.80 | 13.5 → 13.6 | 65 → 61 |
| words | 1.10 → 0.74 | 2.65 | 39 → 40 |
| json | 0.58 → 0.39 | 1.41 | 38 → 39 |
| fib | 0.29 → 0.15 | 0 | 30 → 26 |
| deep | 1.20 → 1.04 | 10.0 → 6.0 | 80 → 330 |
| loop | 5.96 → 3.49 | 24.2 → 20.5 | 30 → 26 |
| alloc | 1.06 → 0.71 | 4.56 | 30 → 26 |
| maps | 0.91 → 0.63 | 3.75 → 3.64 | 30 → 26 |
| bytes | 1.79 → 1.39 | 6.08 → 6.06 | 31 → 27 |
| integers | 0.67 → 0.49 | 9.0 → 7.5 | 31 → 26 |
| closures | 0.43 → 0.27 | 1.49 | 31 → 26 |
| switch | 0.45 → 0.27 | 1.48 | 32 → 26 |

Each form is now said once. `machine/` is not shorter for it, though: 2708 → 2768 lines without tests, as the shapes of calls and operands that earn their keep take the room. The spec and the format of programs are unchanged, so no program, seed or tool changed with it. This settles "Where to go next, Simplicity 1" above, and replaces "Own stack (step 4)".

A body too deeply nested for the count (about 8 million forms inside one another, at 1 GB) now ends with `host_limit` where the old loop ran it. The spec allows a resource limit, and nothing crashes.

Dropped, as under 5% or not worth their code:

| Tried | Measured |
| --- | --- |
| Blocks of 3 and 4 items as `*[3]Value` and `*[4]Value`, without a slice header | 8% fewer bytes in the self-compile, 19% in `alloc`, no change in time; a test of `fast` also failed with it, not looked into |
| Comparing integer keys of a map without going through `compare` | about 3%, within noise |
| Removing the shapes of calls with 1 to 3 arguments, for one general one | 6% to 20% slower (`loop`, `switch`, words, bytes), so they stay |

Not tried, and what might be left:

- **The collector** is still 15 to 25% of the self-compile, words and maps. Less allocation in the compiler itself, or `GOGC`, is what moves it.
- **Integers past 255** are allocated (Go holds 0 to 255 without). A table of boxed small integers would not help the loops here, whose numbers are large; another representation of values would double the memory of every block.
- **Calls** are a Go call of `invoke` and one of the body's function, with a few stores each. Much less would take generating code, not closures.
- **Small functions put in place** when a program is loaded would remove calls, and change what `At` reports.
- **More shapes** of forms with a slot as an operand: a few per cent each, and each is more code.

## A third performance pass

Asked for: a faster and if possible simpler machine, with the choices noted. Nothing of the spec, the format of programs, the compiler or the seed changed.

What was done, each measured by alternating runs:

- **A call that waits keeps less of Go's stack.** What ends a run is out of line, and `invoke` keeps only the run while a body runs: its definition and depth are read again from `running`, and extra arguments say which depth waits for them. Deep recursion peaks at about 300 MB where it did at 330.
- **Less is counted for a call** (192 bytes, and 96 a level, for 256 and 128), which is still near what Go takes. The usual 1 GB holds about 2.1 million calls of a simple recursion, for 1.6; a runaway one peaks at 1.8 GB, for 1.6.
- **A tail call whose frame is as long as the caller's uses it again** (a loop): tail loops 16%, words 8%.
- **`let head = field 0`, `let tail = field 1`** of one block are done at once: words 8%, switch 14%.
- **A call with too few arguments**, which is how a lambda is made, builds the function straight away, and in one allocation with one or two arguments: the new `partial` benchmark 24%, words 8%.
- **Integers from -256 to 4095 are boxed once**: tail loops 12%, closures 13%. It costs 96 KB and 0.2 ms at the start of a process. 16,384 gained no more, took 390 KB and 1 ms.
- **A tail call with four to eight arguments** holds them on Go's stack rather than in `args`: sorting 11%.
- **Bytes and integers are compared at once**, by `eq`, `lt` and the map: maps 7% to 20%.
- **`p11` is built with Go's profile-guided optimisation** (`fast/cmd/p11/default.pgo`, made by `P11_PGO=1 go test -trimpath -count=1 -run PGO`): closures 25%, switch and maps 12%, alloc 8%, bytes, json and words 5%; 190 KB of the binary. The profile holds function names, paths inside the module and the Go runtime, and counts.

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| The profile is a file in the repository, made by a test. | `go build` and `go run` take it without being told. A stale one only optimises less. | Make it at release; or none. | `pgo_test.go` |
| Benchmarks added: `sort`, `text` (`Str` work) and `partial` (function values made and dropped). | Nothing covered them. | | `l3/bench/`, `perf_test.go` |

Dropped:

| Tried | Measured |
| --- | --- |
| A condition that is an `if` (`and`, `or`) made a predicate of its parts | self-compile 3%, others nothing: within noise |
| A `switch` on item 0 of a slot reading it without a call | nothing, over five rounds |
| One shape for every tail call of up to eight arguments, without those of one to three | loops and switch 15% slower, so they stay |
| Putting small functions in place | not built. Calls of definitions of 8 forms or fewer with no call in them are 17% of the self-compile's calls and 37% of words', less those through function values (most of sort's and text's), so a few per cent at most, and `At` would change |

Before (f8b6339) → after, medians of five alternating rounds of three runs under `go test`, the new binary built with the profile (4 cores, load about 2):

| | time s | peak MB | |
| --- | --- | --- | --- |
| self-compile | 3.57 → 3.29 | 58 → 58 | −8% |
| words | 0.72 → 0.66 | 39 → 39 | −8% |
| json | 0.40 → 0.32 | 39 → 38 | −19% |
| fib | 0.15 → 0.09 | 28 → 26 | −38% |
| deep | 0.97 → 1.02 | 330 → 270 | +5% |
| loop | 3.39 → 2.41 | 28 → 27 | −29% |
| alloc | 0.72 → 0.60 | 28 → 27 | −17% |
| maps | 0.65 → 0.50 | 28 → 27 | −23% |
| bytes | 1.34 → 1.13 | 28 → 27 | −16% |
| integers | 0.50 → 0.39 | 28 → 27 | −22% |
| closures | 0.29 → 0.21 | 28 → 27 | −29% |
| switch | 0.34 → 0.31 | 28 → 27 | −10% |
| sort | 3.09 → 2.62 | 28 → 27 | −15% |
| text | 0.63 → 0.50 | 28 → 27 | −22% |
| partial | 0.43 → 0.34 | 28 → 27 | −21% |


The machine is not simpler for this: 200 lines more, most of them further shapes. The one-evaluator structure is as it was.

### What might be left

The machine has little more to give in its present shape: perhaps 10% on some programs, by more shapes of forms (each a few per cent and more code), and nothing large. What a run spends now is:

- **Calls of Go closures**, one for each form, with operands as two-word interface values. Much less would need machine code made at run time, which Go does not do without `unsafe`.
- **Allocating and collecting the program's own values**: 25 to 40% of the self-compile, words and maps. Only the program, or `GOGC`, moves it.

So for the self-compile the next gain is in the compiler, written in L3: it makes about 13 million blocks. Fewer of them (matched tuples and `Some` that are built to be taken apart, small functions put in place where the types are known, fewer lists rebuilt between passes) would do more than anything in `machine/`.

## A round on simplicity

Asked for: a simpler machine without giving the speed back, with the choices noted.

**The result is modest.** `machine/` without tests went from 2,969 to 2,740 lines (2,161 to 1,977 without comments and blank lines), and runs as fast as before. Most of the saving is not in the fast paths: nearly all of those are needed.

### What each special case is worth

How much slower (%) the machine as it was (e55c2bc) got with one taken out, everything else in place. All variants ran in turn in one process, without the profile. One variant on one small benchmark still varies by 10 to 17% with where its functions land in memory, so figures of that size say little; the control row is the same machine twice.

| Taken out | self | words | json | others of 10% or more | Now |
| --- | --- | --- | --- | --- | --- |
| (control) | 0 | -1 | -3 | integers +10 | |
| `make` of constants made once | 2 | 20 | 24 | switch +52, partial +48, sort +38 | kept |
| `eq` with `[]` | -3 | 17 | 24 | switch +45, sort +34, partial +24 | kept |
| tail call of a named function | 3 | 12 | 18 | loop +58, switch +29, bytes +28 | kept |
| arithmetic in place | 2 | 6 | 6 | fib +71, closures +47, loop +36 | kept |
| conditions that make no value | 1 | 6 | 8 | fib +35, loop +32 | kept |
| call of a named function | -5 | 10 | 6 | fib +29 | kept |
| its shapes for 1 and 2 arguments | -7 | 7 | -6 | fib +18 | kept |
| tail shapes for 1 to 3 arguments | -1 | 11 | 0 | loop +14 | kept |
| tail arguments on Go's stack (4 to 8) | -3 | 7 | -5 | text +19 | kept |
| unknown callee written straight into its frame | 2 | 1 | -6 | closures +15 | kept |
| `make` of two | -2 | 0 | -6 | closures +15 | kept |
| `let` of a head or tail | -8 | 3 | 4 | switch +20 | kept |
| `let` of head and tail at once | -1 | 5 | -1 | switch +15 | **removed** |
| switch table | -4 | -1 | -7 | switch +12 | kept: json 12% with the profile |
| field of a slot | -4 | 3 | 5 | switch +14 | kept |
| arithmetic, comparison of a slot and a constant | 3 | 7 | -1 | fib +21, switch +16 | kept |
| comparison with a constant | -3 | 8 | -3 | fib +21 | kept |
| slice to the end of bytes | -3 | 1 | -8 | none, but walking a `Str` is 35% slower | kept, and `walk.l3` measures it |
| integers boxed once | 1 | -1 | -1 | fib +34, closures +16 | kept |
| a loop's frame used again | 4 | 2 | -4 | loop +26, integers +21 | kept |
| a call with too few arguments | -7 | 4 | 1 | fib +15 (noise) | kept |
| keys of bytes or integers compared at once | -2 | 11 | -4 | maps +13 | kept |
| integers compared at once inside a walk of keys | -5 | 2 | -5 | fib +25 (noise) | **removed** |
| bytes compared at once by `eq` | -2 | 1 | -1 | switch +21 (noise) | **removed** |
| one allocation for a small block | 2 | 9 | -4 | none, but 15% more allocations in `alloc` | kept |
| one allocation for a function of 1 or 2 | 0 | 6 | -3 | noise | **removed** |
| integer fast paths inside `lt` and `eq` themselves | | | | unreachable but for the forms' own | **removed** |

**Small ones add up.** Twenty of those that each looked cheap, taken out together, cost 20 to 50% on most benchmarks (self 21%, words 13%, json 38%). So "under 5% alone" is not a reason to remove one here.

### What was changed

| Decision | Why | Other option | To change |
| --- | --- | --- | --- |
| A `call` has at least one argument; a program with none is refused. | A call of nothing did nothing but check for a function. The compiler never wrote one. | Allow it. | `shape` in `check.go`, `called` in `run.go`, SPEC 3, 4.1, 8.3 |
| A switch is written `09 n label… subject body… default`. | A reader knows how many forms follow after one step, so it needs a list of forms to read and nothing else: 60 lines less. | Labels between the bodies, as before. | `encode.go`, `decode.go`, SPEC 8; the seed must be written again with the new writer |
| `Run` takes `Limits{Late, Stack}`; the `StackLimit` global is gone. | No state shared by runs, and the tests of the limit run beside others. | The global. | `run.go`, `Compiled.Stack` |
| `-stack-mb` sets the stack of the program's runs, no longer that of the compiler's stages. | Follows from the above; they have the usual 1 GB. | Pass it to the compiler too. | `stageRun` in `compile.go` |
| The primitives are a table of arity and function, and one form applies any of them. | Each primitive is said once. | A switch, and a function for each arity. | `prim.go` |
| `add` to `mod` have one overflow check (`small`) and one path past it (`calculate`). | There were two of each. | | `int.go` |
| `compile.go` is split: forms, `call.go`, `operator.go`. | 783 lines in one file. | | |

The seed was written again by reading it with the old reader and writing it with the new one.

Before (e55c2bc) and after, both built with their own profile, medians of alternating rounds: every benchmark is within 6% either way or better (closures and integers about 13% faster), except `switch` at about +10%, which is the `let` of head and tail at once. The self-compile is +3%, words +1%, json +2%. Memory is as it was; `partial` makes 9% more allocations.

### Tried and dropped

**Operands instead of shapes.** Each part that a form uses was an `operand`: a slot, read in place, or a function. One inlined `get` then stood for all the shapes for slots, in calls, fields, `make`, `switch`, arithmetic and comparisons. It was clearly simpler, and 5 to 30% slower with the profile, with `deep` at 474 MB for 271: every form pays for the test, and its frame of Go grows. Constants as a third case of `get` do not fit Go's budget for putting a function in place (81 of 80), and generic functions over kinds of operands call through a table.

**Fewer forms or primitives.** All 12 forms and 16 primitives are reached by the compiler and the library. `if` is a `switch` on 0 and `lookup` serves only `map.get` and `map.has`, but both would cost more in the compiler or in allocations than they save.

### What is left

- **Simplicity:** the machine cannot be made much shorter as closures over interface values and keep its speed. About 200 lines of it are repetitions by shape (`call.go`, `comparison`); `go generate` would shorten the source, not what there is to understand.
- **Speed:** little. The earlier estimate stands: perhaps 10% on some programs by yet more shapes, and the next real gain for the self-compile is in the compiler, which makes 13 million blocks.
