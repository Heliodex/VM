# Prototype 9: the function table

Status: agreed. Being built in the order below.

## Why

In Prototype 8 a compiled program cannot refer to a function. It can only contain it or be handed it. So:

- top-level helpers are passed around as arguments, and functions that use them capture them;
- making them constants instead stores a full copy at every use (tried: the compiled checker grew nearly 7 times, for 2% fewer steps);
- an imported file is compiled and checked again by every file that imports it;
- the compiler targets an old machine, and `convert.go` translates its output.

The aim is simplicity and caching. Do not expect faster code from the table itself.

## The program

A program is a table of definitions and the number of the one to run.

    program = table entry
    def     = arity body

A definition with arity 1 or more is a function. One with arity 0 is a top-level value: it is computed the first time it is used, and kept.

One new form, `global n`, gives definition `n`. A function calls itself or any other the same way, so mutual recursion needs no special support, and frame slot 0 (the law itself) goes: arguments start at slot 0.

The forms are `lit`, `arg`, `global`, `call`, `con`, `if`, `let` and `prim`.

### Function values

A function value is a definition number and the arguments it has so far. A local `fn` that captures variables is lifted to its own definition, with the captures as its first arguments:

    let add = fn x (+ x n)        def 7 (arity 2): prim add (arg 1) (arg 0)
                                  at the use: call (global 7) (arg n)

A function value only means something next to its table, so it cannot be saved as data on its own.

## Files

Each source file compiles once, to a module:

    module    = imports defs export interface
    imports   = the paths it imports
    defs      = its own definitions
    export    = the number of the definition that is its value
    interface = the export's type, and the types the file sees: its own and its imports'

Inside a module, `global n` is one of its own definitions and `import k` is the export of its k-th import. **Linking** joins the modules into one table and rewrites both to `global`. The machine never sees `import`.

The input check that wraps a program today is added only to the entry, at link time, not to a module that is imported.

### One value per file

A file has one value, its last expression. The value can be anything: a function, a number, or a record holding several functions. The rule that a program must be a function of its input applies only to the program that is run, not to a file that is imported.

### Shared types

Types are not returned. Every `type` a file declares is visible to the files that import it, along with its constructors.

- Two imports that declare the same type name or constructor name are an error.
- A file reached by two routes declares one type, not two.
- The types a file sees include those of its imports' imports, since a value it imports may have one. So they can clash too.

## Caching

A compiled module is stored under a key made from:

- the file's bytes;
- the compiler's own hash;
- the **interfaces** of its imports (not their code).

So changing a function's body recompiles one file. Changing its type also recompiles the files that import it.

This reaches "rebuild in under 1 s" only while files stay small. Building takes about 1 to 2 s per 1,000 lines today, so a file needs to be under about 500 lines. Caching single functions would remove that limit and is much more work. Not proposed.

## No jets: a map instead

A jet found by content hash is fragile here, because a definition's numbers change when a program is linked. A jet found by name is worse: edit the function and the jet silently gives the old answer.

Instead there are **no jets**, and one new value kind, an immutable map from integers to values, with `empty`, `get` and `put` primitives. The four jets today are the checker's integer trie (`findB`, `setB`), a loop over it (`prune`) and a one-line match (`stP`). The map replaces the first two, and the others are cheap enough to interpret, though that needs measuring.

This removes the jet table, the content hash, and the memo that uses it. The price is another value kind, which needs a binary form, equality and a type in L2.

## Fuel

As in Prototype 8 (SPEC.md decision 19): a safety limit, not part of the answer. A call costs one step, and a loop cannot go round without calling.

## The compiler

The desugarer emits modules directly, including the lifting that `convert.go` does now. `convert.go` and its fixtures go.

Bootstrapping is once: Prototype 8 runs the new compiler to produce modules, and a small temporary reader loads them into Prototype 9. From then on Prototype 9 compiles itself, to a fixed point, as Prototype 8 does.

## Str

A string is a type of its own in the checker, `Str`, and at run time an ordinary con (SPEC.md section 1): no new value kind and no new primitive. So a program can print text as text and lists of integers as numbers, without guessing. L2 sees inside only through `chars : Str -> [Int]` and `str : [Int] -> Str`, which leaves the representation free to change.

`=`, map keys and `check` work on a `Str` as on any data. A string literal is a `Str`, and so are the messages of `/`, `%`, `head`, `tail`, `check` and the input check. The layout and tokenizer stages take the code points once and work on the list.

## Order of work

1. The machine: table, `global`, the map, and the binary format. Tests from Prototype 8's cases. **Done** (`SPEC.md`, `fast/`).
2. The desugarer's new output and the linker. Exit: all program tests pass, and the compiler is its own fixed point. **Done**, with shared types and values that are not functions. The desugarer is unchanged (it leaves imports free when given no code for them), and a new stage, `lift`, turns its output into a module.
3. The module cache. Exit: rebuild times measured after a body edit and after a type edit. **Done** (`fast/cache.go`). A generated program of 1,036 lines in five files, with `p9` on the development laptop: 0.54 s with an empty cache, 0.02 s with no change, 0.13 s after a body edit in one import, 0.24 s after a type edit there (it and its importer compile again). Denser code is slower, and one large file is compiled as a whole: `desugar.l2` (1,068 lines) takes 3.0 s with an empty cache and `types.l2` (1,641 lines) 2.1 s, both including their tests.

## What a real program showed

The first program written to be used, a stack language interpreter (`l2/programs/forth/`, about 400 lines in four files), showed these, in the order they cost time:

1. A program that loops cannot be stopped or located. `p9` ran a test that expects a value without fuel. **Fixed**: every test runs with its fuel. A run that stops, out of fuel or in error, now lists the functions it was in, by the line each is written on.
2. Strings print as lists of numbers, and constructors as `K0(...)`, so output and errors from a run were unreadable. **Fixed**: results are printed by the program's type (`fast/typed_value.go`).
3. Layout errors are hard to act on. Indentation stops counting inside parentheses, and a `type` after a `let` is reported at a later line with a message about `let` and `if`. Neither is explained. **Fixed**: the misplaced `type` has its own message, and an error on a program with an unclosed bracket says which line opens it.
4. Line numbers in errors count from the start of the program section, not of the file. **Fixed**, and they were worse than that: positions were those of the text the layout stage writes. It now marks each piece with the line and column it came from.
5. Maps take only integer keys, so the interpreter numbers word names itself and searches a list to do it. **Fixed**: a key is any data, and the type is `Map k v`.

Speed: a loop of six stack operations takes about 30 µs per iteration (a million iterations in 30 s).

**Faster since**, to 13 s, by two changes. A frame is sized for the `let`s in its body, so a `let` no longer copies it. A mutual group is compiled to one definition for each member, which call each other directly; before, it was one function that chose a member by a tag, at about 8 times the cost of a plain call and 32 allocations. The second also took a build of the compiler and libraries from about 10 s to 3.8 s. Without a cache, `types.l2` now takes 1.268s and `desugar.l2` 0.821s, with their tests.
