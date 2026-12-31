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
