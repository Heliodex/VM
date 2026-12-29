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
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order, and tests are not shared between them. The last arm is not tested.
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

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Their run time is about L2's, and their steps fewer (`../DESIGN.md`). L2 keeps its compiled files, and L3 does not yet, so each run of an `.l3` file also compiles it, which takes 150 to 300 ms.
