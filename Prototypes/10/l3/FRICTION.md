# What writing the compiler in L3 showed

The first two stages, the tokenizer with layout and the parser, are written in L3 (`compiler3/`). This lists what was awkward, the worst first. Nothing here changed the language.

1. **A stage cannot be run.** A program's only entry is a `pub main : Str -> Str` (or `Result Str Str`), and a stage gives a list of tokens. The test finds `lex` in the linked module by the line of its signature, since the module keeps no names (`../fast/l3lex_test.go`). Replacing the L2 compiler needs a way to name an entry of any type, or all the stages in one L3 program whose `main` gives text or bytes.
2. **Sharing values with L2 rests on an unwritten fact.** An L3 constructor, tuple, `Str`, list, `Bool` and `Result` are laid out as L2's are, so the L2 parser reads the L3 tokens with no adapter. Nothing in either specification says so, and only the differential test would notice a change.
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
4. **Every token pattern carries the constructor's prefix and its two other values:** `tok.Tok (…) _ _` about 200 times. A record with a field left out would read better, but L3 records are not laid out as L2's (`../SPEC.md`), so shared types must be constructors.
5. **The same for the syntax tree:** `ast.Def` has seven values by position.

## From using `is` and `as`

1. **Flat arms cost more than a nested `match`.** `pieces` was the sixth place for `as`, to flatten its `match t`. Written flat it took 13% more steps over the whole parser, since each arm is tested from the start and nothing shares the test of the list, so it was left nested (`../DESIGN.md`, Not done: a decision tree).
2. **A long list of alternatives after `is` needs brackets to go over lines** (`isBinary`, `isKeyword`, `oneCharacter`): a line starting with `|` continues a match arm's pattern, not an expression's.
