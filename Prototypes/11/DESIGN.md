# Prototype 11: what was built, and what it costs

The machine of [`SPEC.md`](SPEC.md) and the L3 toolchain on it, in `fast/` and `l3/`. It began as a copy of Prototype 10 and was changed in the steps of [`PLAN.md`](PLAN.md); [`REVIEW.md`](REVIEW.md) records the choices made on the way. What is as in Prototype 10, such as caching and the stages of the compiler, is in [`../10/DESIGN.md`](../10/DESIGN.md).

## The machine

| | |
| --- | --- |
| Package | `fast/machine`, which is the specification and nothing else; the L3 tooling is `fast`, on top of it (`fast/README.md`). |
| Values | Go's `Small` and `*big.Int`, `Bytes` (a `string`, so a slice shares it), `*Fn` and `*Map`. A block of none is `NilT`, of two a `*Pair` (a `[2]Value`), of any other size a `*Block` (`machine/value.go`). |
| Forms | A tree of `Node`s (`machine/program.go`). A `make` of constants is made once when the program is loaded. |
| Evaluator | Each form is made, when the program is loaded, into a Go function over its parts' (`machine/compile.go`, `call.go`, `operator.go`). A call is a Go call, and the frames are slices of a stack of the run's own; a call in tail position returns to the one that waits, which goes on in the same frame (`machine/run.go`). The stack is counted from what each body may take, and capped at 1 GB (`-stack-mb`), below what Go's stack is let grow to. `p11` is built with Go's profile-guided optimisation, from a profile of the benchmarks (`cmd/p11/default.pgo`). |
| `switch`, `fall` | Where a `fall` leads and the slots there are found when a program is loaded (`machine/check.go`). Labels below 1,024, and below 8 for each case, are looked up in a table. |
| Refused when loaded | All of `SPEC.md` 8.3, a slot that does not exist included. |
| Time | A test or a property has 10 seconds (`-timeout`), looked at when a function or a top-level value is entered. |

## The compiler

Five stages written in L3, run from a seed (`fast/testdata/l3seed.p11`) that compiles its own sources to itself.

- A tuple or record is the block of its fields, and a constructor the block of its tag and then its values.
- A run of `match` arms that start with constructors, of two tags or more, is a `switch` on item 0, with what follows the run as its default.
- A `Str` is bytes of UTF-8. The library decodes and encodes it (`fast/std/str.l3`), and string literals are constants. `length`, `find`, `split`, `lines` and `parse_int` walk the bytes. A mark of more than one byte is searched for by two-way matching, which is linear however it repeats. `chars` builds the list.
- The patterns `c :. rest` and `"--" .. rest` on a `Str` are compiled to reads of bytes, with a slice only for a `rest` that is used.
- The lexer walks the list of `str.chars` of the source. Walking the `Str` by patterns was tried and was slower: each step allocates a slice.
- `map.get` and `map.has` are built in on `lookup` (`l3/compiler/check/builtins.l3`). Nothing else is lowered to it.

## Changing the seed

A change that the seed there is cannot take in one go is made in generations: `P11_SEED_WRITE=1 P11_SEED_ONCE=1 go test -count=1 -run L3Seed` writes one, the Go code or the library is then changed, and a run without `P11_SEED_ONCE` goes on to the fixed point. A change of the program format or of primitive numbers needs, for that one rebuild, a reader of the old as well as the new (`REVIEW.md`, step 14).

## Measures

Step 1, which is Prototype 10's code, against the end. Medians of 7 alternating runs on 4 cores with a load of about 5 to 6 from other work; times that differ by less than about 5% are noise. The self-compile is of each version's own sources, so its two sides also differ in what is compiled. Words and json are the same programs. `P11_MEASURE=1 go test -run Measure -v` gives times and allocations; the steps were counted by a build that has since been removed.

| | time, s | steps, millions | allocations, millions | MB allocated |
| --- | --- | --- | --- | --- |
| self-compile | 4.88 → 3.18 (−35%) | 196 → 172 (−12%) | 13.53 → 6.93 (−49%) | 428 → 270 (−37%) |
| words | 1.38 → 1.08 (−22%) | 62.3 → 65.2 (+5%) | 2.81 → 3.00 (+7%) | 106 → 95 (−10%) |
| json | 0.55 → 0.73 (**+33%**) | 33.6 → 54.6 (**+63%**) | 0.89 → 1.81 (**+103%**) | 29 → 51 (**+76%**) |

The compiler's seed went from 162 KB to 111 KB.

**json is the cost of bytes.** It makes its input a list with `str.chars`, and its output, which is not all ASCII, with `str.of`: both decode or encode in L3, where Go did it before. On its own (step 8 against step 11), `str.chars` and `str.of` of 390,000 characters of 1 to 4 bytes went from 153 to 661 ms.

Since the table, `str.chars` and `str.of` were made cheaper (`REVIEW.md`): json takes about 10% less time than just before that, and 42 MB, not 51.

## Where the time could still go

See the list at the end of `REVIEW.md`.
