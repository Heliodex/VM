# What writing the compiler in L3 showed

The first stage, the tokenizer and layout, is written in L3 (`compiler3/`). This lists what was awkward, the worst first. Nothing here changed the language.

1. **A stage cannot be run.** A program's only entry is a `pub main : Str -> Str` (or `Result Str Str`), and a stage gives a list of tokens. The test finds `lex` in the linked module by the line of its signature, since the module keeps no names (`../fast/l3lex_test.go`). Replacing the L2 compiler needs a way to name an entry of any type, or all the stages in one L3 program whose `main` gives text or bytes.
2. **Sharing values with L2 rests on an unwritten fact.** An L3 constructor, tuple, `Str`, list, `Bool` and `Result` are laid out as L2's are, so the L2 parser reads the L3 tokens with no adapter. Nothing in either specification says so, and only the differential test would notice a change.
3. **No test of a value against a pattern.** A set of strings or characters takes a `match` with a `True` arm and a `False` arm (`isKeyword`, `isBinary`, `isGap`, `opens`, `closes`, `isBlock`, `isNested`: seven in about 300 lines). A form like `x is "(" | "["` would replace each with a line.
4. **No `as` pattern.** A rule that looks two characters ahead and then keeps the second has to build it again (`negation`: `_ :: c :: more => number (c :: more) …`).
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
