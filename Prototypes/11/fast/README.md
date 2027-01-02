# Prototype 11: an L3-only machine and toolchain

An L3-only machine and toolchain, made from a copy of Prototype 10 in the steps of `../PLAN.md`. The machine is specified in `../SPEC.md`, and L3 in `../l3/SPEC.md`. How it is built and what it costs is in `../DESIGN.md`.

## Packages

| | |
| --- | --- |
| `machine/` | The machine of `../SPEC.md` and nothing else: values, forms and their checks, the evaluator, and the binary format of programs. It imports no other package of this module, and knows nothing of L3. |
| `.` (`fast`) | The L3 tooling on it: finding and compiling files, the linker, the cache, the tests and properties. |
| `cmd/p11` | The command. |

The machine exports the values and how to make and read blocks and lists; a `Program` of `Def`s, whose bodies are trees of `Node`s that only `SetBody` accepts, which checks them; `Run`, with its `Limits`; and `EncodeProgram` and `DecodeProgram`.

| File of `machine/` | |
| --- | --- |
| `value.go`, `int.go`, `map.go` | the values |
| `order.go` | keys, order and equality |
| `prim.go` | the primitives, a table of their arities and functions |
| `program.go`, `check.go` | definitions and forms, and what is checked and found out before a run |
| `compile.go`, `call.go`, `operator.go` | the Go function that each form is made into when a program is loaded: the forms, the calls, the primitives |
| `run.go` | a run: its frames, what a call does when it happens, and the count of the stack |
| `number.go`, `encode.go`, `decode.go` | the binary format |

## Running

    go run ./cmd/p11 ../l3/programs/words.l3                  # the tests of its files
    go run ./cmd/p11 ../l3/programs/json.l3 '' < in.json      # main, with the argument ""
    go run ./cmd/p11 ../l3/programs/game.l3 5                 # the game, on seed 5
    go run ./cmd/p11 ../l3/programs/interp.l3 prompt          # the interpreter's prompt

Beside `words` and `json`, `../l3/programs/` holds three larger trial programs, each a file and a folder of its name: `interp` (an interpreter, `interp/example.toy`), `game` (the argument is a seed; `game/win.txt` is a game won on seed 5, and `game/sample.txt` more commands for seed 3) and `markdown` (`markdown/sample.md`). What writing them showed is in `../l3/FRICTION.md`.

## Formatting

    go run ./cmd/p11 -fmt ../l3/programs/words.l3            # rewrites the files
    go run ./cmd/p11 -fmt-check ../l3/programs/*.l3          # names those it would change, and fails

Every file has one layout (`../l3/FORMAT.md`), and `go test` fails while a file of the compiler, the library or the programs is not written so. The formatter is `../l3/compiler/format.l3`, a sixth program in the seed; Where what it writes differs from what it was given, `format.go` parses both and refuses it unless it means the same and has the comments. After a change to it, rebuild the seed, and format its own sources with what that makes.

`main` gives an `io.Step` (`../l3/SPEC.md` section 1), and `host.go` acts it out: it applies the machine's program, and then the functions in the `Step`s, and does their reading and writing. The machine knows nothing of it.

## The L3 compiler

`../l3/compiler/` is written in L3, and is five programs, run one after another (and the formatter, above):

| File | From | To |
| --- | --- | --- |
| `lex.l3` | the source | tokens, with the layout as tokens |
| `parse.l3` | tokens | declarations |
| `check.l3` | the files of the program, each after those it uses | names resolved, types checked and then gone. It first leaves out the library's definitions that nothing reaches (`check/prune.l3`) |
| `lower.l3` | that | the desugarer's code |
| `lift.l3` | that | the module |

Those five files are at the top of the folder, with what passes between the stages (`token.l3`, `ast.l3`, `core.l3`, `code.l3`) and `marks.l3`, which the parser and the checker both ask. The rest of each stage is in a folder of its name:

| Folder | What is in it |
| --- | --- |
| `lex/` | classes of characters, the reader of one token, layout |
| `parse/` | expressions, the braces of records, patterns, types, and what they share (`stream.l3`) |
| `check/` | names and scope (`env.l3`, `constructors.l3`), declarations (`typedecls.l3`, `resolve.l3`, `definitions.l3`, `builtins.l3`), expressions (`infer.l3`, which the files of calls, operators, records, `let` and `match`, and marks are passed to), unification, patterns and their coverage, and the checks of the whole program (`cycles.l3`, `unused.l3` with `references.l3` and `phantoms.l3`, `properties.l3`) |
| `lower/` | what patterns compile to, the tree before de Bruijn indices, and the forms that read a `Str` (`utf.l3`) |

`files.go` finds the files a program uses, `compile.go` runs the stages from their seed, `testdata/l3seed.p11`, and `link.go` makes a program of what `lift` gives. `shape.go` reads the compiler's values, and refuses one of another shape.

- All the files of a program are compiled together into one module.
- Compiled files are cached in the user's cache folder, under `p11`, in a format of the tools' own (`valuefmt.go`): each file's declarations, each program's module, and what each file's tests gave (`../../10/DESIGN.md`, Caching). A run with nothing changed takes about 10 ms, and one after an edit 130 to 200 ms and the tests of the files that the edit reaches. `-nocache` turns it off. Nothing is ever removed from the folder; it is safe to delete.
- A `?` is compiled by writing the function it is in as continuations, only where there is one.
- A pattern compiles to a test that is true or false, so no arm's code is written twice. Arms are tried in order; a run of arms that start with constructors is a switch on the tag. The last arm is not tested.
- `map.get` and `map.has` are built in on the machine's `lookup`. Nothing else is lowered to it.
- A property (`test for`) is compiled as a function of its variables. The checker also gives the types of the variables and the definitions they reach, which are kept with the program's module; `property.go` reads them, and `generate.go`, `shrink.go` and `write.go` make up, shrink and write the values. There are 100 runs from a fixed seed. See `../l3/QUESTIONS.md` 24 to 32 for the choices and limits.
- A test whose value is that of comparisons gives, when one is False, its number and the values of its sides rather than `False` (`check/shown.l3`); the checker gives where each is and its type with the module, and `compared.go` writes the values.
- `std/` is the library. A program has only the definitions of it that it reaches, so the others cost it nothing; each file compiled by itself is checked whole (`prune_test.go`). The map's primitives and those on the bytes of a `Str` are built into the checker for the files that use them. A `Str` is bytes of UTF-8, which the library encodes and decodes.

## Building the L3 compiler

After a change to `../l3/compiler/` or to a file of `std/` that it uses, from this folder:

    P11_SEED_WRITE=1 go test -count=1 -run L3Seed

It compiles the new sources with the seed there is, then with what that made, until the seed compiles the sources to itself, and writes it. `go test` fails while the committed seed is not such a fixed point. So a change that the compiler's own sources are to use takes two steps: first teach it to the compiler and rebuild, then use it. So does a change to the layout of a type that the Go code reads (`ast.l3`'s declarations, `core.l3`'s checked program): make one generation of the seed with the Go code as it was, then change the Go code and rebuild to the fixed point.

A stage is not a program that L3's rules allow: its entry is a `pub` function of any type, not `main`. `boot.go` can name one, to build the compiler, and nothing else can: `p11` has no way to run a function other than `main`. It finds the name among the file's parsed definitions, and points the body of the lowered code at that definition, so neither compiler nor the language knows of it.

## Testing

Run from this folder:

| | |
| --- | --- |
| `go test ./...` | everything that is not asked for by name, on every processor |
| `go run ./cmd/p11 -timeout 30s file.l3` | the tests of a program, with 30 seconds each rather than 10 |
| `go run ./cmd/p11 -stack-mb 4096 file.l3 input` | a run whose stack may hold 4 GB, rather than 1 |
| `P11_SAME_FULL=1 go test -run SameAs` | the comparison with Prototype 10 on every recorded case and many more generated programs |
| `P11_STRPAT_FULL=1 go test -run StrPatternsRandom` | many more random matches on a `Str`, for some minutes |
| `P11_MEASURE=1 go test -count=1 -run Measure -v` | time and allocations on the self-compile, words and json |
| `P11_BENCH=. go test -count=1 -run 'Perf$' -v` | time, allocations and peak memory of each benchmark (`../l3/bench/`, the self-compile, words, json), each in its own process |
| `P11_PGO=1 go test -trimpath -count=1 -run PGO` | makes `cmd/p11/default.pgo`, the profile of the benchmarks that `go build` and `go run` optimise `p11` by; after a change to the machine. To measure with it, give `go test` `-pgo=$PWD/cmd/p11/default.pgo` |

Go keeps the results and runs a package again only when what it read has changed. `go.mod` is one folder up, so that `../l3/` is in the module and a change to a file there, or a file added or removed, counts. So may a change to any other file beside them, such as a document.

## Not done

- **Known limitation:** comparing deeply nested literals, such as `[[…1…]] == [[…1…]]`, compiles in time quadratic in their depth: about 1 s at 1,000 deep (`../REVIEW.md`, Compiling deeply nested source).
- The limit of 1 GB (`-stack-mb`) is on the run's stack only: values are not counted towards it.

## What the L3 compiler is tested against

There was a second L3 compiler, written in L2 (up to commit 264f3f2, in what was then `../l3/compiler/`), and the tests compared the two on every input. In its place:

- **Recorded outcomes** (`testdata/l3expect/`, `expect_test.go`): each source with the refusal and its position, or, when accepted, the result of each test, what `main` writes given the input, and the values of a generated function `obs`. All but `behaviour.jsonl` were recorded from the compiler in L2, so they keep what it said (794 sources, 120 accepted). `behaviour.jsonl` runs the programs of `../l3/programs/behaviour/`, which go through the language's constructs and the library; its outcomes were written by hand from the specification, not recorded, and recording again must not be how one of them comes to change. They say nothing of bytes, so a change to how code is made leaves them alone. A change that means to alter them: `P11_L3EXPECT_WRITE=1 go test -count=1 -run L3Expected`, and read the difference. To add a case, add a line with a `src` and no `out`, and run the same.
- **What must hold of any input** (`crash_test.go`): texts, tokens and changed declarations made at random never stop a stage; a message's line is in the source; and an accepted generated program's tests never stop with an error. `P11_L3CRASH_FULL=1` takes many more, for some minutes, and `-fuzz FuzzL3Compile` more still.
- **The fixed point** (`TestL3Seed`): the seed compiles the compiler to itself.

**Prototype 10** (`same_test.go`) is the second implementation: the same example programs, recorded sources and generated ones are compiled and run on both, and their refusals, test results, output and error messages compared. Where the two are meant to differ, the test names the case and leaves it out. Prototype 10 is given a definition that ends in `match` written out with a parameter, a chain of comparisons as two joined by `and`, a check on its own line as a `let _`, and each constructor without its type's name. Alternatives that differ in one part, which only Prototype 11 refuses, leave a program out. Patterns on a `Str` are only in Prototype 11 (`strpat_test.go`). The functions of `str` and `list` that Prototype 10 lacks, or has otherwise, it is given as L3 in a file of the test's (`standIn`), so programs that use them are compared too. The library's `io.l3` is given to it too, and a program with a `main` of `io.Step` as a file used by one that acts out the `Step` (`shim` in `same_test.go`), which is a second account of what `host.go` does. Brackets over several lines are written as Prototype 11 has them in what both are given, and Prototype 10, which refuses a `,` after the last item, has it taken away; what only Prototype 11 refuses in how brackets are written leaves a program out. A program that marks a field or has an `if` without `else` is left out, as is one with conditions under one pattern; an example program that uses any of these is given to Prototype 10 as it was before (`testdata/before`), so a change to what it does is to be made there too.

What was lost with the compiler in L2:

- **A second opinion on new inputs.** Of a source that is not recorded, the tests say only that the compiler does not crash, not that its answer is right.
- **The stages one by one.** Tokens, syntax trees, checked programs and lowered code are no longer compared, only the messages and behaviour they lead to.
- **The mistakes only changed tokens and declarations reach,** whose messages were compared and are not recorded.
- **Recorded behaviour is thinner than recorded refusals:** most cases are refusals, and long and deep programs are only recorded up to 1,000 parts.
- **A way back.** If the committed seed cannot run (a change to the machine's program format) or compiles the compiler wrongly, only an earlier commit's seed, or changing things in two steps, gets a working one again.

See `../l3/FRICTION.md`, and `../../10/DESIGN.md` for what it costs.
