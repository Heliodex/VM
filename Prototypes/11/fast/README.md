# Prototype 11: an L3-only machine and toolchain

A copy of Prototype 10, changed in the steps of `../PLAN.md`. The machine to be built is specified in `../SPEC.md`; until step 15 brings the two together, what the machine does now is what `../../10/SPEC.md` says, but where a step has changed it. L3 is specified in `../l3/SPEC.md`. What compiling and running cost in Prototype 10 is in `../../10/DESIGN.md`.

## Running

    go run ./cmd/p11 ../l3/programs/words.l3                  # the tests of its files
    go run ./cmd/p11 -stdin ../l3/programs/json.l3 < in.json  # main, on the standard input
    go run ./cmd/p11 ../l3/programs/words.l3 'a b a'          # main, on a text

A `.l2` file runs as with `p9`.

## The L3 compiler

`../l3/compiler/` is written in L3, and is five programs, run one after another:

| File | From | To |
| --- | --- | --- |
| `lex.l3` | the source | tokens, with the layout as tokens |
| `parse.l3` | tokens | declarations |
| `check.l3` | the files of the program, each after those it uses | names resolved, types checked and then gone |
| `lower.l3` | that | the desugarer's code |
| `lift.l3` | that | the module |

`l3.go` finds the files a program uses, and runs the stages from their seed, `testdata/l3seed.p11`.

Compiling L3 runs no L2. `lift.l3` gives the same bytes as L2's lift, which still compiles L2; `l3lift_test.go` holds the two together (`P11_L3LIFT_FULL=1` for the whole sweep). On very long matches, L2's reaches the machine's limit on nesting first.

- All the files of a program are compiled together into one module.
- Compiled files are cached in the user's cache folder, under `p11`: each file's declarations, each program's module, and what each file's tests gave (`../DESIGN.md`, Caching). A run with nothing changed takes about 10 ms, and one after an edit 130 to 200 ms and the tests of the files that the edit reaches. `-nocache` turns it off. Nothing is ever removed from the folder; it is safe to delete.
- A `?` is compiled by writing the function it is in as continuations, only where there is one.
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order, and tests are not shared between them. The last arm is not tested.
- A map holds each value inside a `Some`, so `map.get` is one primitive.
- A property (`test for`) is compiled as a function of its variables. The checker also gives the types of the variables and the definitions they reach, which are kept with the program's module, and `property.go` makes up, shrinks and writes the values. There are 100 runs from a fixed seed. See `../l3/QUESTIONS.md` 24 to 32 for the choices and limits.
- `std/` is the library. `chars`, `of` and the map's primitives are built into the checker for those files.

## Building the L3 compiler

After a change to `../l3/compiler/` or to a file of `std/` that it uses, from this folder:

    P11_SEED_WRITE=1 go test -count=1 -run L3Seed

It compiles the new sources with the seed there is, then with what that made, until the seed compiles the sources to itself, and writes it. `go test` fails while the committed seed is not such a fixed point. The compiler written in L2 is not used. So a change that the compiler's own sources are to use takes two steps: first teach it to the compiler and rebuild, then use it. So does a change to the layout of a type that the Go code reads (`ast.l3`'s declarations, `core.l3`'s checked program): make one generation of the seed with the Go code as it was, then change the Go code and rebuild to the fixed point.

A stage is not a program that L3's rules allow: its entry is a `pub` function of any type, not `main`. `l3boot.go` can name one, to build the compiler, and nothing else can: `p11` has no way to run a function other than `main`. It finds the name among the file's parsed definitions, and points the body of the lowered code at that definition, so neither compiler nor the language knows of it.

## Testing

Run from this folder:

| | |
| --- | --- |
| `go test ./...` | everything that is not asked for by name, on every processor |
| `go test -short ./...` | the same without the comparison of the two lifts, and without L2 compiling itself |
| `P11_SAME_FULL=1 go test -run SameAs` | the comparison with Prototype 10 on every recorded case and many more generated programs |
| `P11_MEASURE=1 go test -count=1 -run Measure -v` | time and allocations on the self-compile, words and json; with `-tags p11count`, steps too |

`-short` still checks that `testdata/l3seed.p11` compiles its sources to itself, but not that `testdata/seed.p11` is what its sources compile to: after a change under `../l2/`, run without it.

Go keeps the results and runs a package again only when what it read has changed. `go.mod` is one folder up, so that `../l3/` and `../l2/` are in the module and a change to a file there, or a file added or removed, counts. So may a change to any other file beside them, such as a document.

## Not done

- A plain test that fails is reported by its line, without the two values.
- In L2, a value that needs itself is reported by the machine by its number, not its name. L3 refuses one when it compiles.

## What the L3 compiler is tested against

There was a second L3 compiler, written in L2 (up to commit 264f3f2, in what was then `../l3/compiler/`), and the tests compared the two on every input. In its place:

- **Recorded outcomes** (`testdata/l3expect/`, `l3expect_test.go`): each source with the refusal and its position, or, when accepted, the result of each test, what `main` gives, and the values of a generated function `obs`. All but `behaviour.jsonl` were recorded from the compiler in L2, so they keep what it said (794 sources, 120 accepted). `behaviour.jsonl` runs the programs of `../l3/programs/behaviour/`, which go through the language's constructs and the library; its outcomes were written by hand from the specification, not recorded, and recording again must not be how one of them comes to change. They say nothing of bytes, so a change to how code is made leaves them alone. A change that means to alter them: `P11_L3EXPECT_WRITE=1 go test -count=1 -run L3Expected`, and read the difference. To add a case, add a line with a `src` and no `out`, and run the same.
- **What must hold of any input** (`l3crash_test.go`): texts, tokens and changed declarations made at random never stop a stage; a message's line is in the source; and an accepted generated program's tests never stop with an error. `P11_L3CRASH_FULL=1` takes many more, for some minutes, and `-fuzz FuzzL3Compile` more still.
- **The fixed point** (`TestL3Seed`): the seed compiles the compiler to itself.
- **Lift** (`l3lift_test.go`) against L2's, which remains.

**Prototype 10** (`same_test.go`) is the second implementation: the same example programs, recorded sources and generated ones are compiled and run on both, and their refusals, test results, output and error messages compared. Where the two are meant to differ, the test names the case and leaves it out.

What was lost with the compiler in L2:

- **A second opinion on new inputs.** Of a source that is not recorded, the tests say only that the compiler does not crash, not that its answer is right.
- **The stages one by one.** Tokens, syntax trees, checked programs and lowered code are no longer compared, only the messages and behaviour they lead to.
- **The mistakes only changed tokens and declarations reach,** whose messages were compared and are not recorded.
- **Recorded behaviour is thinner than recorded refusals:** most cases are refusals, and long and deep programs are only recorded up to 1,000 parts.
- **A way back.** If the committed seed cannot run (a change to the machine's program format) or compiles the compiler wrongly, only an earlier commit's seed, or changing things in two steps, gets a working one again.

See `../l3/FRICTION.md`, and `../DESIGN.md` for what it costs.

## The two ports, against L2

`words.l3` and `json.l3` give the same bytes as the L2 programs, on a 418 KB text and a 148 KB JSON file of random data. Their run time is about L2's, and their steps fewer (`../DESIGN.md`). Both keep what they compile.
