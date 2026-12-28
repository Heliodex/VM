# Prototype 9: the machine (Go)

The machine of `../SPEC.md`. The compiler (`../l2/programs/boot/`) runs on it and compiles itself: steps 1 and 2 of `../DESIGN.md`.

- `value.go`, `int.go`: the values and the integer operations.
- `map.go`: the map, an AVL tree.
- `node.go`: forms.
- `eval.go`: the evaluator, Prototype 8's without the jets and the memo.
- `prim.go`, `equal.go`: the primitives and deep equality.
- `format.go`: the writer and the reader of section 6.

The compiler:

- `pipeline.go`: runs the six stages (layout, tokenizer, parser, checker, desugarer, lift) on the machine. A file is compiled once in a build.
- `cache.go`: the module cache. A file is stored under a hash of the compiler, its text and its imports' interfaces. `p9` keeps it in the user's cache folder. It is never pruned.
- `link.go`: reads a module (lift's output) and joins modules into one table. The input check is added here, to the program that is run only.
- `programfile.go`, `text.go`: the program file's sections, and text as `Str` values.
- `testdata/seed.p9`: the six stages, each a program, each preceded by its length. After a change to the compiler's sources, `P9_SEED_WRITE=1 go test -run Seed` rebuilds it.

## Running a program

    go run ./cmd/p9 file.l2            # runs its tests
    go run ./cmd/p9 file.l2 '[1 2 3]'  # runs it on an input

Imports are read under the file's folder, or under `-root`. An imported file's value may be anything, and it needs no tests; the `type`s it declares are visible to its importers.

A test runs with the fuel it states, and one that is still running when that is spent is reported. A run on an input has no limit.

Results are printed by the program's type, so constructors have their names. A `Str` is printed in quotes, and a list of integers always as numbers.

Errors give the line and column in the file. The layout stage marks its output with them (the code 1, a line and a column), and the tokenizer reads the marks.

A run that stops early lists the functions it was in, innermost first, by the line each is written on. A function left by a tail call is not listed.

## Reading a file

    go run ./cmd/p9 -stdin file.l2 < data.txt

The program's input is the whole standard input as a `Str`, and it must be valid UTF-8. A result that is a `Str`, or `Ok` of one, is written as it is; `Err` of a `Str` goes to the standard error, with exit status 1; anything else is printed as usual. A character takes about 32 bytes of memory in the input (40 above U+00FF), and a run needs several times that. A program that takes a `Str` is run without the input check, which would walk all of it.

## L2 in this prototype

The language is Prototype 8's (`../../8/l2/SPEC.md`), with these differences:

- Text is a type of its own, `Str`, not `[Int]`. A string literal is a `Str`. `chars` gives its code points and `str` makes one of a list of integers; both are values, and a binding may shadow them. `=` and map keys work on it, the error of `/`, `%`, `head`, `tail` and `check` is a `Str`, and a type declaration cannot take the name.
- `match` also takes a list apart, with two patterns. `~` matches the empty list, and `cons h t` any other, binding its head and tail; either name may be `_`. The arms must cover both, or have a catch-all, and no `Result` is involved. The patterns do not nest, and there are no others for a list.

      match l
          ~ -> 0
          cons h t -> (+ h (sum t))

- A map, of type `Map k v`: `mapEmpty`, `mapGet m key default` and `mapPut m key value`. A key is any data: integers, strings, pairs, constructors, but no function or map. A program's input check tests that a map is a map, not what is in it.
- An imported file's value may be anything, and the types it declares are visible to its importers.
- A top-level value is computed only when it is used.

## Tests

From this folder:

    go test ./...
    go test -run '^$' -bench Build .
    forkmat -all -w .

`seed_test.go` checks the fixed point, and `programs_test.go` runs the tests of the program files, and `import_test.go` tests imports. `table_test.go` tests the table, top-level values and the map. `p8_test.go` turns each of Prototype 8's cases into a table and requires the same result, message and step count. It is the only thing that imports Prototype 8, and it goes when Prototype 8's cases are no longer the reference.
