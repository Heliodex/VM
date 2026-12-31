# Choices to review

What was decided without asking while doing steps 1 to 4 of `PLAN.md`, and what did not go as expected.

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
| A slot that does not exist is still an error of the run, not refused when loading as `SPEC.md` 3.1 says. | Not part of this step. | Check it in `resolve`. | Step 14 or 15 |

The sources of the step 6 comparisons also differ a little; on the same sources the dropped matched-tuple change saves 1.9% of the self-compile's allocations (11.84 → 11.62 M) and 1.6% of memory, so it stays dropped.
