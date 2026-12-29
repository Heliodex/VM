# Prototype 10: what L3 costs to run

L3 runs on the machine of Prototype 9, as L2 does, so a difference between them is a difference in the code their compilers make.

## How it was measured

The word counter on a 418 KB text and the JSON printer on a 148 KB file, both of random data, run inside one Go process from an input already built, so that compiling, reading and writing are not counted. Steps are the machine's own count. Times are the best of 9 runs, in three rounds that alternated the old compiler and the new, on a 4-core machine. They move by about 10% from round to round; the step counts do not move.

Steps were also added up by the function running, with temporary instrumentation in the evaluator. That, and reading the code made for one small function, is what found the causes.

## What was wrong

The first guess, that `match` arms test the same value again, was a small part of it.

1. **Every parameter was copied.** A parameter had its own slot, and the body began with a `let` that copied it into the slot of the name: two steps for each parameter of each call. `let x = e` did the same. A plain name now receives the value itself. This was found from `within lo hi c`, called 546,574 times by both versions, at 13.4 steps a call in L3 and 7.4 in L2.
2. **The last arm of a `match` was tested**, though the arms cover every value and it has no guard.
3. **A test was tested.** A cons pattern, `<=`, `>=` and `!=` each gave 0 or 1 through an `if`, which another `if` then read. Where the value is only a condition, the branches now change places.
4. **A `match` of a variable copied it** into a temporary first.
5. **An or-pattern ran its tests again** to say which alternative had matched, even to bind a name that every alternative finds in the same place.

## Before and after

| | L2 | L3 before | L3 after |
| --- | ---: | ---: | ---: |
| word counter, steps (millions) | 53.4 | 67.9 | 47.0 |
| word counter, ms | 975–1115 | 1191–1239 | 931–954 |
| JSON printer, steps (millions) | 21.9 | 26.9 | 19.7 |
| JSON printer, ms | 341–390 | 414–457 | 341–376 |

L3 now takes fewer steps than L2 on both, and about the same time or less. The times are close enough to L2's that only the step counts should be read as a lead.

The earlier figures (15% and 35% slower) came from whole processes, taking one run's time for compiling from another's. Measured inside one process, the old gap changed a great deal from run to run: from nothing to 27% on the word counter, and from 6 to 26% on the JSON printer.

## Not done

- Arms are still tried in order, each testing from the start. A decision tree would share the tests. It was not the main cost in these programs.
- A function called by name is not put in place where it is called: `peek`, `isDigit` and `within` are calls, as they are in L2.
- Compiling is not cached: each run of `p10` on an `.l3` file spends 150 to 300 ms on it.
