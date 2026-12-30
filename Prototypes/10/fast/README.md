# Prototype 10: L3 on the machine of Prototype 9

The machine (`../SPEC.md`, this folder) and the L2 compiler (`../l2/`) are copies of Prototype 9's, unchanged apart from names. L3 (`../l3/SPEC.md`) is new: its compiler is written in L3.

## Running

    go run ./cmd/p10 ../l3/programs/words.l3                  # the file's tests
    go run ./cmd/p10 -stdin ../l3/programs/json.l3 < in.json  # main, on the standard input
    go run ./cmd/p10 ../l3/programs/words.l3 'a b a'          # main, on a text

A `.l2` file runs as with `p9`.

## The L3 compiler

`../l3/compiler3/` is written in L3, and is five programs, run one after another:

| File | From | To |
| --- | --- | --- |
| `lex.l3` | the source | tokens, with the layout as tokens |
| `parse.l3` | tokens | declarations |
| `check.l3` | the files of the program, each after those it uses | names resolved, types checked and then gone |
| `lower.l3` | that | the desugarer's code |
| `lift.l3` | that | the module |

`l3.go` finds the files a program uses, and runs the stages from their seed, `testdata/l3seed.p10`.

Compiling L3 runs no L2. `lift.l3` gives the same bytes as L2's lift, which still compiles L2; `l3lift_test.go` holds the two together (`P10_L3LIFT_FULL=1` for the whole sweep). On very long matches, L2's reaches the machine's limit on nesting first.

- All the files of a program are compiled together into one module.
- Compiled files are cached in the user's cache folder, under `p10`: each file's declarations, and each program's module (`../DESIGN.md`, Caching). A run with nothing changed takes about 10 ms, and one after an edit 130 to 200 ms. `-nocache` turns it off. Nothing is ever removed from the folder; it is safe to delete.
- A `?` is compiled by writing the function it is in as continuations, only where there is one.
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order, and tests are not shared between them. The last arm is not tested.
- A map holds each value inside a `Some`, so `map.get` is one primitive.
- A property (`test for`) is compiled as a function of its variables. The checker also gives the types of the variables and the definitions they reach, which are kept with the program's module, and `property.go` makes up, shrinks and writes the values. There are 100 runs from a fixed seed. See `../l3/QUESTIONS.md` 24 to 32 for the choices and limits.
- `std/` is the library. `chars`, `of` and the map's primitives are built into the checker for those files.

## Building the L3 compiler

After a change to `../l3/compiler3/` or to a file of `std/` that it uses, from this folder:

    P10_SEED_WRITE=1 go test -count=1 -run L3Seed

It compiles the new sources with the seed there is, then with what that made, until the seed compiles the sources to itself, and writes it. `go test` fails while the committed seed is not such a fixed point. The compiler written in L2 is not used. So a change that the compiler's own sources are to use takes two steps: first teach it to the compiler and rebuild, then use it.

A stage is not a program that L3's rules allow: its entry is a `pub` function of any type, not `main`. `l3boot.go` can name one, to build the compiler, and nothing else can: `p10` has no way to run a function other than `main`. It finds the name among the file's parsed definitions, and points the body of the lowered code at that definition, so neither compiler nor the language knows of it.

## Testing

Run from this folder:

| | |
| --- | --- |
| `go test ./...` | everything that is not asked for by name, on every processor |
| `go test -short ./...` | the same without the comparisons of the two L3 compilers, and without the L2 one building the L3 one |

`-short` still checks that `testdata/l3seed.p10` compiles its sources to itself, but not that `testdata/seed.p10` is what its sources compile to: after a change under `../l2/`, run without it.

Go keeps the results and runs a package again only when what it read has changed. `go.mod` is one folder up, so that `../l3/` and `../l2/` are in the module and a change to a file there, or a file added or removed, counts. So may a change to any other file beside them, such as a document.

## Not done

- A plain test that fails is reported by its line, without the two values.
- A value that needs itself is reported by the machine by its number, not its name.

## The L3 compiler written in L2

`../l3/compiler/` is the same four stages written in L2, which compiled L3 before. `p10` does not use it and has no seed of it: the tests build it from its sources, and hold the compiler in L3 against it. The two give the same values, and make the same seed of the compiler in L3. A change to what L3 means is made in both.

- `l3lex_test.go`, `l3parse_test.go`, `l3check_test.go`, `l3checkgen_test.go`, `l3arms_test.go` and `l3lower_test.go` hold each stage against the one in L2 (`P10_L3LEX_FULL=1`, `P10_L3PARSE_FULL=1`, `P10_L3CHECK_FULL=1` and `P10_L3LOWER_FULL=1` for the whole sweeps, some of tens of minutes, with `-timeout 120m`; `-fuzz FuzzL3Lex` or `FuzzL3Parse` for more).
- `TestL3SelfCompile` (`l3self_test.go`): the compiler in L2 makes the committed seed, byte for byte.
- `P10_L3SELF=1 go test -run L3InL3 -timeout 60m` compares the module, or the message, that each compiler makes of every L3 file, every string of the tests and some thousands of generated programs. It takes about 7 minutes.
- `P10_L3_IN_L2=1` makes every test that compiles L3 use the compiler written in L2.

Removing it would lose:

- **The second opinion.** All the comparisons above check the compiler against another one written apart from it, on generated and mutated programs. What is left says only what the tests write down: programs' results, and the messages of the error cases. A compiler that compiles itself to the same bytes can still be wrong in the same way each time.
- **A way back.** If the committed seed cannot run (a change to the machine's program format or to lift) or compiles the compiler wrongly, only an earlier commit's seed, or changing things in two steps, gets a working one again. With the compiler in L2, `compileL3Stages` and `l3SelfSeed` make one from the sources (in a test; there is no command for it).

See `../l3/FRICTION.md`, and `../DESIGN.md` for what it costs.

## The two ports, against L2

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Their run time is about L2's, and their steps fewer (`../DESIGN.md`). Both keep what they compile.
