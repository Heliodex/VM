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

After a change to `../l3/compiler/`, `P10_SEED_WRITE=1 go test -run L3Seed` rebuilds `testdata/l3seed.p10`. 

## Testing

Run from this folder:

| | |
| --- | --- |
| `go test ./...` | everything that is not asked for by name, on every processor |
| `go test -short ./...` | the same without the comparisons of the two L3 compilers and without either compiler compiling itself |

`-short` still checks that `testdata/l3seed.p10` is what its sources compile to, but not that `testdata/seed.p10` is: after a change under `../l2/`, run without it.

Go keeps the results and runs a package again only when what it read has changed. `go.mod` is one folder up, so that `../l3/` and `../l2/` are in the module and a change to a file there, or a file added or removed, counts. So may a change to any other file beside them, such as a document.

## Not done

- A plain test that fails is reported by its line, without the two values.
- A value that needs itself is reported by the machine by its number, not its name.

## The compiler written in L3

`../l3/compiler3/` is the same four stages written in L3. They give the same values as those in L2, and compile themselves to the same bytes. **`p10` does not use them**: it compiles with the stages in L2, and only the tests build the others.

- `l3lex_test.go`, `l3parse_test.go`, `l3check_test.go`, `l3checkgen_test.go` and `l3lower_test.go` hold each stage against the one in L2 (`P10_L3LEX_FULL=1`, `P10_L3PARSE_FULL=1`, `P10_L3CHECK_FULL=1` and `P10_L3LOWER_FULL=1` for the whole sweeps, some of tens of minutes, with `-timeout 120m`; `-fuzz FuzzL3Lex` or `FuzzL3Parse` for more).
- `TestL3SelfCompile` (`l3self_test.go`) compiles the compiler in L3 with the one in L2, then with itself, and again: the three seeds are the same bytes.
- `P10_L3SELF=1 go test -run L3InL3 -timeout 60m` compares the module, or the message, that each compiler makes of every L3 file, every string of the tests and some thousands of generated programs. It takes about 7 minutes.
- `P10_L3_IN_L3=1` makes every test that compiles L3 use the compiler written in L3.

What it still takes from L2:

- **Lift**, the last step to a module, is L2's (`../l2/programs/boot/lift.l2`, from `testdata/seed.p10`).
- **The first build** is by the compiler in L2. There is no committed seed of the one in L3.
- **The way in.** A program's only entry is its `main`, so the tests find each stage's function in its module by the line of its signature (`l3Function`). Building a seed outside the tests needs that, or a proper way to name an entry.

See `../l3/FRICTION.md`, and `../DESIGN.md` for what it costs.

## The two ports, against L2

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Their run time is about L2's, and their steps fewer (`../DESIGN.md`). Both keep what they compile.
