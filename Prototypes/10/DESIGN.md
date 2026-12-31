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
- The checker, the lowering and lift work on the whole program, so an edit to any file runs all three again (see Caching).

## Caching

### Where compile time went

One process, the seeds included, in ms. These are single runs, and vary by a third or more.

| Program | decode seeds | lex | parse | check | lower | lift | link |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `words.l3` | 20 | 60 | 27 | 60 | 7 | 12 | 0.2 |
| `json.l3` | 20 | 75 | 45 | 60 | 14 | 26 | 0.4 |

The library is about half of lexing and parsing `words.l3`, and a sixth of that for `json.l3`. Checking all of `words.l3` but its own two files took 27 ms of the 60.

### What is kept

Two things of compiling, in the folder L2's cache uses (test results are kept too: see Kept test results):

- The declarations of each file, under the compiler and the file's text. Lexing and parsing read nothing else, so this is sound as it stands, and it takes the library out of the two slowest stages.
- The lift stage's output for a program (with whether it has a main, and the types its properties make values of), under the compiler and, for every file in load order, its path, whether it is the library's, and its text. A run still reads every file and walks the `use`s, so there is no list of dependencies that could be out of date. On a hit no stage is decoded or run, and the result goes through the same `ModuleOf` and `Link` as a fresh one, with the same lines for reporting where a run stopped.

The compiler is named by the hash of the running binary, which holds the Go code, both seeds and the library: no version number has to be remembered for L3. On Linux it is read from `/proc/self/exe`, the file that is running even if it has been rebuilt since. Elsewhere it is read from the binary's path, and a rebuild during a run could then file the old compiler's work under the new one.

An entry starts with a hash of its key and bytes (this now holds for L2's entries too), so a damaged one is compiled again. It is written to a temporary file and renamed. Errors are not kept.

### Not per module

Checking, lowering and lifting each file apart would need the checker to give and take interfaces, the lowering and lift to number definitions across modules, and keys made from the interfaces. An edit would then save at most the library's share of those three stages, about 40 ms of 80 for `words.l3`. That is a large change to the compiler for that gain, so it is not done.

### Before and after

Median of 7 whole processes, in ms. An edit appends a comment to the program's own file.

| | `words.l3` before | after | `json.l3` before | after |
| --- | --- | --- | --- | --- |
| tests, nothing changed | 204 | 11 | 334 | 13 |
| `main` on a short text, nothing changed | 206 | 8 | 325 | 12 |
| tests after an edit | 226 | 130 | 335 | 195 |
| tests with `-nocache` | 183 | 209 | 331 | 308 |

The `-nocache` rows differ by noise and by when the collector runs: over 30 runs each it was 189 and 203 ms for `words.l3`, 327 and 321 for `json.l3`. Decoding L2's seed only when lift needed it made compiling 15% slower, as less was live while the front end allocated and the collector ran 8 times instead of 5, so it was decoded with L3's. Lift is in L3 now, and compiling L3 decodes no L2 stage.

## The stages in L3, against L2

The comparisons in this part and the next four were measured while there was an L3 compiler written in L2 too (up to commit 264f3f2, then in `l3/compiler/`, with the compiler in L3 in `l3/compiler3/`), and their benchmarks went with it. Paths below to the `.l2` files of the compiler are as of that commit; `l3/compiler/` is now the compiler in L3. `go test -run '^$' -bench L3Compile` now times the compiler on the word counter and on itself.

## The first stage in L3

The tokenizer and layout written in L3 (`../l3/compiler/`) against the one written in L2 (`lex.l2`, since removed), which give the same values. `go test -run '^$' -bench L3Lex -benchmem`, on 93 KB of L3 source, on a 4-core machine:

| | in L2 | in L3 |
| --- | ---: | ---: |
| steps (millions) | 31.2 | 23.6 |
| ms to run | 520–650 | 560–615 |
| allocations (millions) | 1.23 | 2.14 |
| ms to compile, from source, no cache | 405–450 | 335–390 |

L3 takes a quarter fewer steps and about the same time: the runs overlap. It allocates more, much of it because the L3 version keeps where it is in records, and `with` makes a whole new record at every character. The L2 version passes eight arguments instead. The two compile times are of different compilers, and L3's includes the library it uses.

## The parser in L3

`compiler/parse.l3` and the files it uses against `parse.l2`, on the tokens of the same 93 KB (`-bench L3Parse`):

| | in L2 | in L3 |
| --- | ---: | ---: |
| steps (millions) | 13.5 | 8.3 |
| ms to run | 265–277 | 169–182 |
| allocations (millions) | 0.75 | 0.48 |
| ms to compile, from source, no cache | 955–1020 | 695–765 |

L3 takes 38% fewer steps and about a third less time and memory. The L2 version builds a tuple for what it gives back and reads each token through functions that match it again (`kindOf`, `posOf`, `isSym`); the L3 version matches the token once. The compile times are of different compilers.

Both limit how deeply their source may nest in the same way (the machine's limit on nested evaluations), at about the same depth: about 12,000 brackets, or 8,000 to 10,000 nested applications.


## The checker in L3

`compiler/check.l3` and the files it uses against `check.l2`, on the largest program there is, the L3 checker itself with the library it uses (`-bench L3Check`, three runs):

| | in L2 | in L3 |
| --- | ---: | ---: |
| steps (millions) | 16.6 | 15.6 |
| ms to run | 357–376 | 334–359 |
| allocations (millions) | 1.19 | 0.84 |
| MB allocated | 49 | 27 |
| ms to compile, from source, no cache | 2100–2400 | 1420–1660 |

L3 takes 6% fewer steps, about 7% less time, 30% fewer allocations and 44% less memory. The two compile times are of different compilers.

The L3 checker is 2115 lines in 18 files against 1876 in one, and about 30% more characters: signatures, comments and the prefixes of other files' names.

It gives the same bytes as `check.l2`, numbers of locals included: unknowns and locals share one counter, so both allocate in the same order. Where `check.l2` keeps a list of the names seen, the L3 version keeps a map, which gives the same result.

`l3check_test.go` and `l3checkgen_test.go` hold the two together: every L3 file as a program, every string of the Go tests that looks like a source, a source for each of the checker's messages, declarations changed after parsing (so that nearly every change reaches the checker), programs written at random to the types of their parts, and deep and long programs.

## The lowering in L3, and the whole compiler

`compiler/lower.l3` and the files it uses against `lower.l2`, on the checked program of the L3 checker (`-bench 'L3Lower$'`, three runs, a 4-core machine):

| | in L2 | in L3 |
| --- | ---: | ---: |
| steps (millions) | 4.55 | 4.28 |
| ms to run | 88–91 | 84–89 |
| allocations (thousands) | 232 | 161 |
| MB allocated | 7.6 | 5.1 |
| ms to compile, from source, no cache | 465–515 | 370–390 |

With it all four stages are in L3, and the compiler in L3 compiles itself: the seed it makes of itself is the one the compiler in L2 makes of it, byte for byte, and so is the next (97,831 bytes).

"In L3" below is the compiler after it has compiled itself, and "in L2" is the compiler written in L2. The front end is lex, parse, check and lower on the four programs that are the compiler in L3 (`-bench L3Whole`); the other rows are whole compiles with lift and link, which the two share, and no cache (`-bench L3Program`).

| | in L2 | in L3 |
| --- | ---: | ---: |
| front end, steps (millions) | 122.9 | 94.9 |
| front end, s to run | 2.26–2.28 | 1.84–2.06 |
| front end, allocations (millions) | 6.53 | 6.78 |
| front end, MB allocated | 222 | 206 |
| `words.l3`, ms to compile | 184–189 | 148–160 |
| the compiler in L3, s to compile | 2.6–3.0 | 2.4–2.6 |
| the compiler in L3, MB allocated | 247 | 231 |
| the compiler in L3, peak MB of the process | 51–52 | 48 |

The L3 compiler takes 23% fewer steps. The time it saves is less than that and, on the largest compile, close to how much the runs vary. It makes slightly more allocations, from the lexer's records, and smaller ones.

The two nest their evaluations differently, so the largest program each can take differs where the machine's limit is what stops it: on seven shapes of long and deep program the one in L3 takes as large a one as the one in L2, or larger (`?` after `?`: 7,400 lines against 6,400).

## `p10` with the compiler in L3

Whole `p10` processes with `-nocache`, running the file's tests (the compiler's files have none), before and after `p10` went from the compiler written in L2 to the one in L3. Medians of 9 runs on a 4-core machine; the ranges of the two overlap for all but the largest.

| | ms before | ms after | peak MB before | peak MB after |
| --- | ---: | ---: | ---: | ---: |
| `words.l3` | 232 | 213 | 23 | 23 |
| `json.l3` | 369 | 300 | 25 | 24 |
| `compiler/lex.l3` | 411 | 314 | 28 | 27 |
| `compiler/check.l3` | 1496 | 1239 | 37 | 34 |

A run that reads its module from the cache decodes no stage, so the change does not reach it.

## Lift in L3

Whole `p10` processes with `-nocache`, medians of 9 runs, before and after lift went from L2 to L3.

| | ms before | ms after | peak MB before | peak MB after |
| --- | ---: | ---: | ---: | ---: |
| `words.l3` | 231 | 234 | 23 | 16 |
| `json.l3` | 318 | 332 | 24 | 16 |
| `compiler/check.l3` | 1447 | 1407 | 34 | 24 |

The times are within how much the runs vary. The memory was mostly L2's stages, all six of which were decoded for its lift.

## Kept test results

`p10` runs the tests of every file of an L3 program, but the standard library's (`fast/l3tests.go`). A file's results are kept under the compiler, its path and text, and in the same way the files it uses, so a change to an importer or an unrelated file does not run them again. The program is compiled whole, or read from the cache, first. Results with a run that ended `host_limit` are not kept.

Whole `p10` processes running the tests, medians of 9 runs on a 4-core machine, with `-nocache` and with everything kept:

| ms | `words.l3` | `json.l3` | `props.l3` | `core.l3` |
|---|---|---|---|---|
| `-nocache` | 247 | 349 | 223 | 617 |
| nothing changed | 12 | 16 | 13 | 13 |

