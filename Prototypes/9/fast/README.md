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
- `match` also takes lists and pairs apart, and patterns nest.

      match l
          ~ -> 0
          cons ⟨k v⟩ rest -> (+ (* k v) (sum rest))

      pattern ::= _ | name | Int | Str | ~ | Name | Name part | cons part part | ⟨part part …⟩ | Name { fields } | ( pattern )
      part    ::= _ | name | Int | Str | ~ | Name | ⟨part part …⟩ | Name { fields } | ( pattern )

  `~` is the empty list, `cons h t` any other, and `⟨a b⟩` a pair; as in an expression, `⟨a b c⟩` is `⟨a ⟨b c⟩⟩`. A constructor with a payload, or `cons`, needs parentheses where it is a part: `Some (Ok v)`, `cons a (cons b _)`. A name binds what is there, once in a pattern. A record pattern's fields still take only a name or `_`; in an indented file it can only be a whole arm, or the last thing on its line. There is no `[a b c]`.

  An integer, negative too, or a string literal is a pattern wherever a part is one: `cons 110 rest`, `⟨"Int" _⟩`, `Some -1`. It matches a value that `=` would call equal. A match on `Int` or `Str` needs a catch-all, and the missing case is given as a literal no arm names (`match does not cover Some 1`); a repeated literal is an unreachable arm. There are no ranges, guards or or-patterns.

  The first arm that matches is taken. The checker refuses a match that misses a value, with an example of each (`match does not cover None, Some None`), and an arm that the arms above it leave nothing to match, a repeated one among them. No `Result` is involved, and matching allocates nothing. Arms are tried in turn: a test that two arms share is made twice.

- `let` also takes a pattern that every value matches: `let ⟨value state⟩ = e`, also in a `let` block and after `?` (`let ⟨a b⟩ = (f x)?`). It is a `match` of one arm, so its names are not generalized, and `_` may be bound this way. Any other pattern is refused with a value it does not cover. `letrec` and `mutual` bind names only.

- A map, of type `Map k v`: `mapEmpty`, `mapGet m key default` and `mapPut m key value`. A key is any data: integers, strings, pairs, constructors, but no function or map. A program's input check tests that a map is a map, not what is in it.
- An imported file's value may be anything, and the types it declares are visible to its importers.
- A top-level value is computed only when it is used.

## Tests

From this folder:

    go test ./...
    go test -run '^$' -bench Build .
    forkmat -all -w .

`seed_test.go` checks the fixed point, and `programs_test.go` runs the tests of the program files, and `import_test.go` tests imports. `table_test.go` tests the table, top-level values and the map. `p8_test.go` turns each of Prototype 8's cases into a table and requires the same result, message and step count. It is the only thing that imports Prototype 8, and it goes when Prototype 8's cases are no longer the reference.
