# What writing the compiler in L3 showed

The stages, the tokenizer with layout, the parser, the checker, the lowering and lift, are written in L3 (`compiler/`), and compile themselves. This lists what was awkward, the worst first. Nothing here changed the language.

1. **A stage cannot be run.** A program's only entry is a `pub main : Str -> Str` (or `Result Str Str`), and a stage gives a list of tokens. Only the code that builds the compiler can name another entry (`../fast/l3boot.go`); a program that wants to hand a value of any type to another run still cannot.
2. ~~Sharing values with L2 rested on an unwritten fact.~~ Written down (`../SPEC.md` section 7), and no stage written in L2 is left to share with.
3. ~~No test of a value against a pattern.~~ Added: `value is pattern`.
4. ~~No `as` pattern.~~ Added: `pattern as name`.
5. **Another file's constructors are always qualified.** `tok.KdSym`, `tok.Tok` and `tok.Place` are on most lines of a stage, so the types that a compiler passes about are its noisiest names.
6. **No ranges in patterns.** Classes of characters are comparisons in a function, then guards.
7. **No way to build a `Str` from parts.** An error message is `str.join "" ["line ", str.show_int line, …]`, or a chain of `..`.
8. **Updating a field of a field** takes a `let` for the inner record first (`forward`, `nextLine`), or a `with` inside a `with`.
9. **State in a record costs allocations.** Records are the natural way to carry where the reading is, but each `with` makes a new one, at every character (`../DESIGN.md`, The first stage in L3).

## What went well

- Matching on the characters ahead (`'-' :: next :: _ if …`, `':' :: ':' :: rest`) replaces the lengths and indexes of the L2 version.
- The signatures and the coverage check found every mistake before the first run: the stage's only error on first compiling was one wrong signature.
- `?` removed the `Ok`/`Err` plumbing, and calls after a `?` are still tail calls.
- Tests beside private functions are a quick check while writing.

## From the parser

Matching on the tokens themselves (`tok.Tok (tok.KdSym "->") at _ :: more`) replaces most of the L2 parser's helpers that ask what the next token is and then take it, and `?` and the generic `commas` carried over directly. What was awkward:

1. ~~No `as` pattern: 6 sites.~~ Added, and used at 5: the three operator arms, `closers`, and `conditional`.
2. ~~No test of a value against a pattern: 15 sites.~~ Added, and used in about 20 places. Several functions are now one line, and `isBlock` and `isCloser` are gone.
3. **A long pattern is written again wherever it is needed.** `prefix.Name` with nothing between is `tok.Tok (tok.KdName p) at _ :: tok.Tok (tok.KdSym ".") _ False :: tok.Tok (tok.KdUpper n) _ False :: more`, in the types, the patterns and the expressions. There is no way to name a pattern.
4. ~~Every token pattern carries the constructor's two other values:~~ `tok.Tok (…) _ _` about 200 times. Now a record, `tok.Tok { kind = … }`, which leaves them out. The prefix remains.
5. ~~The same for the syntax tree:~~ `ast.Def` had seven values by position. It is a record, as are the other types that had only one constructor, and what a declaration's constructor holds.

## From using `is` and `as`

1. **Flat arms cost more than a nested `match`.** `pieces` was the sixth place for `as`, to flatten its `match t`. Written flat it took 13% more steps over the whole parser, since each arm is tested from the start and nothing shares the test of the list, so it was left nested (`../DESIGN.md`, Not done: a decision tree).
2. **A long list of alternatives after `is` needs brackets to go over lines** (`isBinary`, `isKeyword`, `oneCharacter`): a line starting with `|` continues a match arm's pattern, not an expression's.

## From the checker

The signatures, `?`, `is`, `as` and the coverage check carried over well: every file compiled on its first try, and the differential tests found no difference from `check.l2`. What was awkward, the worst first:

1. **No cycles between files.** Checking an expression is one recursive function, and records, operators, `match` and `let` all call back into it. To put them in files of their own, each takes the checker of expressions as a parameter (`inferred.Infer`).
2. **State is threaded by hand.** Almost every step is `let (c, st3) = infer ctx st2 e t ?`, and a wrong number would only show in the numbers of locals, or a message.
3. ~~No unit.~~ Added: `~`, so a check that gives nothing gives `Result ~ Str`. It is still called as `let _ = … ?`, or `let ~ = … ?`.
4. **Updating a field of a field** (lex, 8) again: `let environment = ctx.env`, then `{ ctx with env = { environment with … } }`.
5. **No local recursion.** The L2 version's inner `letrec`s are top-level functions that are passed what they used to see, up to eight parameters.
6. **Few list functions.** `any` and `find` were each written out, several times; `list.any` and `list.find` have since been added. A map over two lists still is. `map` has no `member`: `not (map.get m k is None)`.
7. **Keywords as field names.** A field or function for a type, `try` or `not` is `type_`, `try_`, `not_`.
8. **Other files' constructors are qualified** (lex, 5): `core.` and `ast.` are on most lines of `infer.l3`.

## From the lowering

It is mostly functions over trees and continuations, which L3 does well: lambdas that take several values, and layout inside brackets, were enough for the continuation-passing part, and every file but for a name gave the same bytes on its first run.

1. **`test` is a keyword,** and is what the L2 version calls a pattern's test: the functions are `matches`, and a local is `zero`. The message, "expected a name, but found test", points at the place.
2. **No local recursion** again (checker, 5): `fields`, `any` and `choose`, inner `letrec`s in L2, are top-level functions that are passed what they used to see.
3. **The names of a file cannot be used short** (lex, 5): `tree.` is on most lines of `lower.l3`.

## From adding `~`

No new syntax node, core form or lowering was needed: the parser gives `~` as a type, constructor or pattern of that name, the checker gives it `KNil` or the pattern that matches anything, and the rest follows. Nothing was awkward.

## Left from matching the L2 compiler

The stages were first held to the bytes of the ones in L2, which shaped the code. None of this has been changed yet.

1. ~~Constructors where records belong.~~ The tokens, declarations, arms, units and checked program are records (the parser, 4 and 5). Expressions, patterns and core forms stay constructors with values by position: they are choices, and a constructor has no named fields. The Go code still reads some records by the places of their fields.
2. **One counter for two things.** The checker numbers locals and unknowns from one counter, as `check.l2` did, and passes it through almost every step (the checker, 2).
3. **Fixed temporaries.** The lowering holds a matched value in variable 999999, and starts its temporaries at 1000000.
4. **A constructor nothing makes.** `lift.Form` has `FImport`, so that the others keep the places the machine reads them by. This one stays while the module format does.
