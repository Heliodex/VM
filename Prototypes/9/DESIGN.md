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

`=`, map keys and the input check work on a `Str` as on any data. A string literal is a `Str`, and so are the messages of `/`, `%`, `head`, `tail` and the input check. The layout and tokenizer stages take the code points once and work on the list.

## No untyped values

The input check was shallow for maps and functions. Maps are now walked, with one primitive, `entries` (SPEC.md section 4), which gives the pairs as a list for the check that already walks lists. It costs an allocation of two cells a key; the alternative, reading the i-th entry and the size, needs two primitives. L2 had no name for it at first; it is now `mapEntries` (below). A function cannot be checked at all, so a program whose input type holds one is refused. That makes `lib/map`, `lib/filter` and `lib/fold` libraries only: `lib/higher_order.l2` holds their tests.

L2 had `untyped e`, of type `Dyn`, and `check e`, which tested a value against the type its later use required. They were removed: nothing used them, what `check` tested came from code far from it, and a library that exported a check left that type open, so the importer's check accepted anything. The input check remains.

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

### The second program

A JSON pretty-printer (`l2/programs/json/`, about 400 lines in five files with its tests) reads its input as a `Str`, calls `chars`, and works on the list. Every file passed its tests on the first run.

Measured with `p9 -stdin` on generated records (nested objects, escapes, some non-ASCII), on a 4-core Linux container; wall time and peak resident memory from `wait4`, three runs, which agreed within 3%:

| Input | Output | Time | Peak memory |
| --- | --- | --- | --- |
| 100 KB | 153 KB | 0.56 s | 28 MB |
| 1 MB | 1.5 MB | 4.9 s | 170 MB |
| 10 MB | 15 MB | 49 s | 1.6 GB |

Where 1 MB goes, running each part by itself inside one Go process: reading and making the `Str` 0.06 s; the input check 0.42 s (21 million steps); parsing 2.3 s; printing 2.2 s; turning the result into UTF-8 0.02 s. In all, 280 steps for each input byte. The evaluator is nearly all of the time, and the collector about 13% of it. Heap still live after a 10 MB run, with input, tree and output held: the input list 310 MB, the tree about 280 MB, the output list about 480 MB.

**Fixed:** `p9` checked a `Str` input twice, walking every character each time (about 20 steps each), though it had just made the `Str` from UTF-8. It now does not check it, and checks other inputs once. 1 MB went from 5.5 s to 4.9 s and 10 MB from 54 s to 49 s. A program run another way still has the check.

**`chars` up front** is comfortable: it is one call, and `str` is needed only where a string is kept and at the end. What is not comfortable is what follows. There are no character literals, so the code is full of 34 and 92. A string literal to match against is `(chars "null")`. String literals have no `\r`.

**Lists are the friction.** `head` and `tail` give a `Result`, so looking at a list is four to six lines, and every file begins with its own `peek`, `tl` and `rev`. They cannot be shared through a record, whose fields have one type each, and one file has one value. The `Ok`s are also made and thrown away at each character: constructors are more than half of the bytes allocated (not all of them these). Either list patterns in `match` or accessors with a default would remove both; this is a change to the language and is not made.

**Since made:** `match` takes `~` and `cons h t` (`l2/SPEC.md`). `head` and `tail` stay, and give a `Result`. The library's list functions now give plain values, so the private `rev` wrappers went, and the JSON program's helpers went but for `peek` and `tl` in the parser, which tests one character against several codes, so a sentinel is still shorter than a `match` at each place. On the same machine, `p9 -stdin` on generated records, old and new, three runs each, the outputs identical:

| Input | Before | After | Peak memory before | After |
| --- | --- | --- | --- | --- |
| 100 KB | 0.68 s | 0.43 s | 30 MB | 27 MB |
| 1 MB | 5.4 s | 3.4 s | 200 MB | 175 MB |
| 10 MB | 53 s | 33 s | 1.84 GB | 1.73 GB |

The program's run on 1 MB, inside one Go process, went from 275 million steps to 181 million, from 4.9 s to 3.1 s, and from 330 MB allocated to 181 MB: every look at a list had made an `Ok`. With only the helpers rewritten and the rest of the program as it was, it took 4.0 s.

The compiler's own list helpers and utility walkers use the patterns too, which removes the same `Ok`s from a build: compiling without a cache, `types.l2` went from 3.05 s to 2.1–2.3 s, `desugar.l2` from 2.07 s to 1.5 s and `parse.l2` from 1.50 s to 1.1 s. Many walkers in the compiler still test `(= (@ l) 1)` and use a helper with a default; they allocate nothing now, and were left.

**Since made:** patterns nest, and `⟨a b⟩` matches a pair (`l2/SPEC.md`). The desugarer, the checker's state and some of `lift`, the parser and the forth program use them where they took a value apart with `fst` and `snd`: in `desugar.l2`, 349 such uses became 64; in `types.l2`, 696 became 495. A pair that is only a value and a state was still read with `fst` and `snd`, since a `match` of one arm adds a line and a level of indentation. **Since made:** `let` takes a pattern, and the compiler and programs use it in about 270 places. On a 4-core Linux container, compile times without a cache and the 1 MB run above did not change beyond noise.

The stricter check found one arm in the checker that nothing could reach. There were no literal patterns: about 180 lines of the compiler and programs tested a name against a literal with `if`. **Since made:** integers and strings are patterns, and the longer of those chains are `match`es. A string pattern costs what the `=` it replaces did.

**The library** (at the time) had `show_int`, `join` and `reverse`, and lacks: a `reverse` that gives the list, not a `Result`; the head with a default and the tail of a list; appending lists (`concat` is for two `Str`s, taken as a pair); the length of a list without a `Result`; whether a list starts with another.

**Nesting.** A call that is not a tail call nests the run, and a run that nests past its limit ends with `host_limit`. So a long array must be walked in tail calls and reversed, and the parser refuses input nested more than 5,000 deep. `p9` prints `host_limit` to the standard output with no explanation.

**Also:** a file whose value is a record cannot have tests, since tests apply the value to an input.

**Packed strings** would not by themselves lower the peak here. `chars` would have to make the whole list again, and the program keeps it to find the line and column of an error. The output is built as a list before `str` sees it. The gain would need a way to walk a `Str` without `chars`, and to build one without a list. Short strings in the tree would shrink.

**Profiled again**, with Go's CPU and allocation profiles, on generated records (100 KB, 1 MB, 10 MB; 4-core Linux container, Go 1.28rc1). A 1 MB run is 154 million steps, about 16 ns each. Nearly all the time is the evaluator. Allocation is `cons` (63% of the bytes), constructors (16%), the input `Str` (15%) and the output text (4%); a cell is 32 bytes. The collector runs beside the program and `gctrace` puts it at 3 to 4% of the CPU time available; `GOGC=200` did not change the time. Live heap reached 930 MB during a 10 MB run.

**Fixed**, two things that stood out. `=` on two integers, which is what a character against a literal is, went through the deep comparison, which asked each value its kind twice. A primitive put its operands on the operand stack, with a write barrier for each, though it has at most three and keeps none. On 1 MB inside one Go process (medians of 6 runs, interleaved): 2.87 s, then 2.63 s with the first, then 2.47 s with both. With `p9 -stdin` (5 runs each, outputs identical, steps unchanged):

| Input | Before | After | Peak memory before | After |
| --- | --- | --- | --- | --- |
| 100 KB | 0.33 s | 0.28 s | 27 MB | 27 MB |
| 1 MB | 2.90 s | 2.45 s | 156 MB | 157 MB |
| 10 MB | 28.2 s | 25.1 s | 1.42 GB | 1.40 GB |

Compiling without a cache is faster too: `BenchmarkBuild` 7.1 s to 6.1 s, `types.l2` 2.5 s to 2.2 s, `desugar.l2` 1.45 s to 1.26 s.

**Tried and left out:** a path for `+`, `-` and `<` on two small integers (no change), and one for `if` on a small integer (1 to 3%, within the spread).

**Not tried, but measured:** building `p9` with a CPU profile of this run (Go's `-pgo`) takes 1 MB from 2.45 s to 2.20 s. It needs a `default.pgo` file kept up to date in `cmd/p9`, and the profile here is of one program only.

**Left:** peak memory is the three lists (input, tree, output) at 32 bytes a cell, which needs another representation. Time is the cost of walking forms, which needs a different evaluator (compiling a body to something flatter), not a small change.

### The third program

A word-frequency count (`l2/programs/words/`, four files) reads its input as a `Str` and writes a line for each different word, its count, a tab and the word, the most frequent first and words of one count in code point order. It passed its tests but for two layout or type mistakes and one wrong expectation.

**What a word is.** L2 has no Unicode tables, so a code point is part of a word unless `words/char.l2` lists it as punctuation, space, symbol or emoji. An apostrophe (`'` or `’`, written `'`) is kept between two letters; joiners and variation selectors are kept inside a word. Only ASCII, Latin-1, basic Greek and basic Cyrillic letters are lowered: `Ł` and `ł` stay two words, and final sigma is not treated. There is no normalization, so composed and decomposed spellings differ, and text written without spaces (Chinese, Japanese) gives whole runs as words.

**No way to list a map.** The counter keeps, beside the map, a list of the words in the order first met, and reads each count again at the end. Here that is a few lines, a cell for each different word, and a second lookup. It works only because one piece of code does all the insertion: a map got from elsewhere, or two maps to be merged, could not be walked. Counting is also a `mapGet` and then a `mapPut`. `entries` stays internal.

**Friction.** `<` is for integers, so ordering two words is a recursive function over their code points, though the map already orders its keys. There are no character literals or range patterns: the classifier is a `match` of numbers with a chain of `if`s under it. `letrec f = fn …` followed by more bindings must be rewritten as a `letrec` block, and the error for getting this wrong ("a line is followed by more lines") does not say so.

**The library** lacks: a merge sort, or any sort that takes its order (`lib/sort` is an insertion sort of integers, so `words/sort.l2` was written); comparing two `Str`s; whether a number is in a range; lower case and character classes; getting a map value and whether it was there.

**Measured** with `p9 -stdin` on a 4-core Linux container; wall time and peak resident memory from `wait4`, three runs (two for the last), which agreed within 2% in time. The output was compared with a Python counter written from the rules above, and was the same for every input. *Prose* draws from 20,000 words by Zipf's law, *unique* has mostly different words, *noise* is random characters.

| Input | Different words | Time | Peak memory |
| --- | --- | --- | --- |
| prose 100 KB | 3,574 | 0.43 s | 26 MB |
| prose 1 MB | 13,736 | 2.9 s | 80–105 MB |
| prose 10 MB | 25,125 | 23 s | 590 MB |
| unique 100 KB | 10,436 | 0.92 s | 29 MB |
| unique 1 MB | 97,015 | 9.0 s | 147 MB |
| unique 10 MB | 894,863 | 102 s | 1.3 GB |
| noise 100 KB | 4,379 | 0.50 s | 26 MB |
| noise 1 MB | 42,362 | 5.0 s | 135 MB |
| noise 10 MB | 405,960 | 56 s | 1.25 GB |

**Profiled** on the 1 MB inputs, inside one Go process. Counting takes about 2.4 s (120 million steps, about 120 a byte) whatever the words are. Sorting takes 0.25 s for prose and 5 s for unique (300 million steps), and writing 0.4 to 1.1 s. The CPU profile is the evaluator, with the collector beside it; no primitive stands out, and map operations are under 10%. So the cost of many different words is the comparisons of the sort, in L2 code. **Not changed:** comparing two words with nested `match`es instead of `match ⟨a b⟩`, which builds a pair at each letter, took the unique run from 8.6 s to 8.1 s, 6%, and did nothing clear for prose.

No bug in the language was found.

### `<` on Str, and `mapEntries`

**`<` takes `Int`s or `Str`s** (`l2/SPEC.md` section 7). The checker has no type classes, so this is one built-in restriction: a variable that `<` is used on is ordered, and stays so through generalization and interfaces (a scheme writes it as a negative number). The machine chooses the comparison from the values, so nothing is compiled differently by type and nothing depends on code far from it. Tag 5 does the two-`Str` comparison with the order the map already uses for keys, so the two agree. The one place where an ordered variable must be settled is the input of the program that is run, which has to be checked: it becomes `Int`, which is what `<` meant before. The other rules considered were to refuse such a program, which would have broken `lib/max`, `min`, `insert` and `sort` as programs, and an "Int or Str" input check, which would let a pair of one of each through to `<`.

**`mapEntries`** is `entries` with a name. The word counter lost its list of words first met, and now returns the words in code point order.

**Measured** as above (`p9 -stdin`, 4-core Linux container, Go 1.27.5), the same inputs, medians of 5 runs (3 at 10 MB), the variants interleaved; every output was the same as the Python counter's. Each column adds to the one before. *Before* is the previous commit. The old programs on the new `p9` were 0 to 2% faster than on the old one, so `Int` `<` is no slower; the gains below are from the programs.

| Input | Before | Old programs, new `p9` | `<` on `Str` | and `mapEntries` | (`mapEntries` alone) | Peak memory, before and after |
| --- | --- | --- | --- | --- | --- | --- |
| prose 100 KB | 0.39 s | 0.38 s | 0.34 s | 0.31 s | 0.35 s | 25, 24 MB |
| prose 1 MB | 2.86 s | 2.85 s | 2.63 s | 2.50 s | 2.63 s | 98, 78 MB |
| prose 10 MB | 23.3 s | 22.5 s | 22.2 s | 21.6 s | 21.6 s | 592, 585 MB |
| unique 100 KB | 0.87 s | 0.88 s | 0.64 s | 0.52 s | 0.69 s | 29, 29 MB |
| unique 1 MB | 8.95 s | 8.84 s | 6.57 s | 5.05 s | 6.39 s | 153, 146 MB |
| unique 10 MB | 103 s | 101 s | 72.8 s | 54.6 s | 70.7 s | 1.32, 1.63 GB |
| noise 100 KB | 0.48 s | 0.46 s | 0.40 s | 0.36 s | 0.42 s | 25, 24 MB |
| noise 1 MB | 5.00 s | 4.88 s | 4.02 s | 3.42 s | 3.88 s | 135, 131 MB |
| noise 10 MB | 56.2 s | 54.8 s | 43.6 s | 36.1 s | 42.3 s | 1.23, 1.27 GB |

`<` alone is worth little on prose (1 to 8%), where there are few different words to sort, and 13 to 28% where there are many. `mapEntries` saves the second lookup, and also hands the sort its words already in order, which is probably most of its gain on many different words (not measured apart). The two gains overlap, so they do not add. Peak memory for unique 10 MB rose by 0.3 GB with `mapEntries`: the pairs, their reversal and the turned pairs are more cells for each word than the old list was.

`words/sort.l2` is now stable, so the words, which arrive in order, are sorted by count alone. Against the sort before it, on mostly unique words: 1 MB 5.09 to 4.79 s, 10 MB 54.9 to 50.9 s; noise at 10 MB 35.7 to 34.2 s; prose and inputs of 100 KB did not change measurably.

