# Prototype 10: L3 on the machine of Prototype 9

The machine (`../SPEC.md`, this folder) and the L2 compiler (`../l2/`) are copies of Prototype 9's, unchanged apart from names. L3 (`../l3/SPEC.md`) is new: its compiler is written in L2.

## Running

    go run ./cmd/p10 ../l3/programs/words.l3                  # the file's tests
    go run ./cmd/p10 -stdin ../l3/programs/json.l3 < in.json  # main, on the standard input
    go run ./cmd/p10 ../l3/programs/words.l3 'a b a'          # main, on a text

A `.l2` file runs as with `p9`.

## The L3 compiler

`../l3/compiler/` has four programs, run one after another:

| File | From | To |
| --- | --- | --- |
| `lex.l2` | the source | tokens, with the layout as tokens |
| `parse.l2` | tokens | declarations |
| `check.l2` | the files of the program, each after those it uses | names resolved, types checked and then gone |
| `lower.l2` | that | the desugarer's code |

L2's `lift` stage then makes the module. `l3.go` finds the files a program uses, and runs the stages.

- All the files of a program are compiled together into one module. Nothing is cached, so every run compiles.
- A `?` is compiled by writing the function it is in as continuations, only where there is one.
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order, and tests are not shared between them.
- A map holds each value inside a `Some`, so `map.get` is one primitive.
- `std/` is the library. `chars`, `of` and the map's primitives are built into the checker for those files.

After a change to `../l3/compiler/`, `P10_SEED_WRITE=1 go test -run L3Seed` rebuilds `testdata/l3seed.p10`. The tests read `../l3/` and `../l2/`, which Go's test cache does not see: use `go test -count=1 ./...`.

## Not done

- `test for` (properties) is refused.
- The compiler is not yet written in L3.
- There is no cache of compiled files.
- A test that fails is reported by its line, without the two values.
- A value that needs itself is reported by the machine by its number, not its name.

## The two ports, against L2

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Milliseconds, the best of 7 runs of the whole process on a 4-core machine:

| | L2 | L3 |
| --- | ---: | ---: |
| word counter, compile (empty input) | 156, or 22 cached | 168 |
| word counter, the 418 KB text | 1074 (cached) | 1374 |
| JSON printer, compile (tiny input) | 302, or 22 cached | 262 |
| JSON printer, the 148 KB file | 369 (cached) | 731 |

Taking away each one's compile time, L3 runs the word counter about 15% slower than L2 (about 1.21 s against 1.05 s) and the JSON printer about 35% slower (0.47 s against 0.35 s). The likely cause, not measured, is that each arm of a `match` tests the value again from the start, where the port matches lists against many first characters; compiling a `match` to a decision tree would test it once.
