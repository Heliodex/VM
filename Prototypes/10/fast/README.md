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

- All the files of a program are compiled together into one module.
- Compiled files are cached in the user's cache folder, under `p10`: each file's declarations, and each program's module (`../DESIGN.md`, Caching). A run with nothing changed takes about 10 ms, and one after an edit 130 to 200 ms. `-nocache` turns it off. Nothing is ever removed from the folder; it is safe to delete.
- A `?` is compiled by writing the function it is in as continuations, only where there is one.
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order, and tests are not shared between them. The last arm is not tested.
- A map holds each value inside a `Some`, so `map.get` is one primitive.
- A property (`test for`) is compiled as a function of its variables. The checker also gives the types of the variables and the definitions they reach, which are kept with the program's module, and `property.go` makes up, shrinks and writes the values. There are 100 runs from a fixed seed. See `../l3/QUESTIONS.md` 24 to 32 for the choices and limits.
- `std/` is the library. `chars`, `of` and the map's primitives are built into the checker for those files.

After a change to `../l3/compiler/`, `P10_SEED_WRITE=1 go test -run L3Seed` rebuilds `testdata/l3seed.p10`. The tests read `../l3/` and `../l2/`, which Go's test cache does not see: use `go test -count=1 ./...`.

## Not done

- The compiler is not yet written in L3: only its first three stages are (the tokenizer, the parser and the checker), in `../l3/compiler3/`, and `p10` does not use them. `l3lex_test.go`, `l3parse_test.go`, `l3check_test.go` and `l3checkgen_test.go` hold them against `lex.l2`, `parse.l2` and `check.l2` (`P10_L3LEX_FULL=1`, `P10_L3PARSE_FULL=1` and `P10_L3CHECK_FULL=1` for the whole sweeps, the last tens of minutes, with `-timeout 120m`; `-fuzz FuzzL3Lex` or `FuzzL3Parse` for more). See `../l3/FRICTION.md`.
- A plain test that fails is reported by its line, without the two values.
- A value that needs itself is reported by the machine by its number, not its name.

## The two ports, against L2

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Their run time is about L2's, and their steps fewer (`../DESIGN.md`). Both keep what they compile.
