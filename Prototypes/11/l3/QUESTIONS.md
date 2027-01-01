# Questions about SPEC.md, from implementing it

Where the specification is silent, unclear or contradicts itself, the compiler takes the more restrictive choice. Each entry is the choice and the other options.

## Contradictions

1. **`option.or` was named after an operator.** *Resolved:* it is `option.or_else`, and no definition may be named `or`.
2. **`|>` was loosest, so it took in comparisons.** *Resolved:* `|>` binds tighter than the comparisons, and looser than `::`, `++`, `..` and arithmetic (SPEC.md section 4).

## Missing

3. **Which characters a name has.** *Chosen:* ASCII letters, digits and `_`, not starting with a digit; a type or constructor starts with `A`–`Z`. No `'`, `-` or `?`, and no non-ASCII letters.
4. **`-` before a digit.** *Resolved:* a binary operator has space on both sides, and a `-` with space or an opening bracket before it and none after it negates a number, a name or a bracketed expression (SPEC.md section 4). *Chosen* where that leaves room: negation takes the operand right after it with its `.field`s, so `-p.x` negates the field; `-f x` and `-x?` are errors that ask for brackets; a `,` or `=` is not space, so `=-1` is an error (and `[1,-2]` already for its `,`, question 33).
5. **How tightly `?` binds.** *Resolved:* it applies to the whole call before it, as in L2 (SPEC.md section 6).
6. **What `?` needs to know.** *Chosen:* it must be known there whether the value is a `Result` or an `Option`, from the value or else from what the enclosing function returns. A `?` is not allowed in a guard. It may be anywhere else, including an argument, a branch, or the right side of `and`.
7. **Whether `let` takes a pattern.** *Resolved:* it takes any pattern that every value matches, and a refutable one is an error (SPEC.md section 3).
8. **Constructors as functions.** *Chosen:* a constructor is a function of its values, curried, and can be passed and partly applied (`list.map Circle xs`).
9. **Field punning in an expression.** *Resolved:* building a record takes a field's name alone for `name = name`, mixed freely with `name = value`, and so does `with`, which reads its fields by the same rule (SPEC.md section 5).
10. **A record type and a constructor with one name.** *Chosen:* an error.
11. **A local or a top-level name that is also a file's prefix.** *Resolved:* the user decided that it is an error where the name is bound or defined, as part of there being no shadowing (SPEC.md section 3): with `use x/y as z` it is `z` that is taken. Fields and types' parameters are apart from values, and may have the name.
12. **Shadowing.** *Resolved:* the user decided that there is none (SPEC.md section 3): a local may not have the name of a local in scope, of a top-level definition of its file or of `not`, and no definition may be named `not`. The built-in types and `True`, `False`, `Some`, `None`, `Ok`, `Err` cannot be declared again. Nor may either have the name of a file's prefix (question 11). *Chosen* where that leaves room: a `let`'s name may be used by a lambda inside its own value, where it does not yet mean anything.
13. **What `main` may be.** *Resolved:* `Str -> io.Step`, the argument of the command to what the program does; other types are refused (SPEC.md section 1). It was `Str -> Str` or `Str -> Result Str Str` of the input until the user decided on `io.Step`.
14. **A file of the program with a library file's name.** *Chosen:* an error. *Or:* the program's file wins.
15. **`fuel`.** It is not a keyword. *Resolved:* the user decided on `test fuel n: …` (SPEC.md section 7), in place of `fuel n` at the end. A test with no limit gets 10,000,000 steps. *Replaced* in Prototype 11: there is no fuel, and a test is bounded by time (SPEC.md section 7).
16. **Which tests run.** *Resolved:* the user decided that those of every file of the program run, but the standard library's, and that their results are kept (SPEC.md section 7).
17. **The library's edges.** *Chosen:* `nth` counts from 0; `take` and `drop` of 0 or less take and drop nothing; `sort_by`'s function is a strict "goes before".
18. **`pub alias` and private types.** Section 1 names `pub` signatures and `pub(all)` types. *Chosen:* a `pub alias` may not mention a private type either. A private alias of public types may be used in a `pub` signature. The fields of a `pub` (not `pub(all)`) type may be private.
19. **Unreachable alternatives.** *Resolved:* the user decided that an alternative of an or-pattern that is never reached is an error, like an arm, wherever the or-pattern is (SPEC.md section 6). *Chosen:* it is reported where the alternative's pattern is (for `h :: t`, at the `::`); arms with a guard take nothing away; the alternatives around a nested one are narrowed to the one that holds it, so the second `1` in `Some 1 | Some (1 | 2)` is reported.
20. **`Eq` and `Key` through a type that refers to itself.** *Chosen:* at the inner reference, the type's arguments must have the class too, even one that no constructor holds.

## Consequences of the layout rules worth a second look

21. **No block inside brackets.** *Resolved:* a lambda's `->` at the end of a line inside brackets turns layout on for its body, up to the closing bracket (SPEC.md section 3). A `match` or `let` that is not a lambda's body still cannot be written inside brackets.
22. **Or-patterns stay on one line.** *Resolved:* a line starting with `|`, indented as a match arm's first line is, continues the arm's pattern (SPEC.md section 6).
23. **No `else if` guard chains in `match` without `_`.** A chain of range tests is `_ if … =>` arms, which reads less well than L2's `cond`; `if … else if` serves outside a `match`.

## Properties (`test for`)

24. **Where a property's body starts.** `test for n : Int n > 0` could read `Int n` as a type applied to `n`. *Resolved:* the body is on the line or lines below the variables, never on their line (SPEC.md section 7).
25. **A test that starts with `for`** is always a property, even if a definition is called `for`.
26. **`fuel`.** *Resolved:* the user decided that the limit goes before the test (15). It bounds the body in each of the 100 runs, and in each run made while shrinking; finding the test is not counted. Shrinking stops after 2,000 runs or 20 times the fuel in all. *Chosen:* `test`, `fuel`, the number and `:` must follow each other with no line break between; a negative number is not a limit. *Replaced* in Prototype 11 by the time limit (15).
27. **Another file's `pub` type.** *Resolved:* the user confirmed the error. *Chosen:* a property cannot have one that is not `pub(all)`, at any depth: it is a compile error. Make up what its `pub` functions take, and build the value in the body. *Or:* make values up field by field, which ignores the type's rules; or find `pub` functions that return it and call them, which needs the runner to choose among them. A file's own types are made up field by field, as the specification says.
28. **A type with no value** (`type T = A T`). *Chosen:* an error before any test runs. `[T]` has the value `[]`, and `Option T` has `None`, so those are allowed. So is refused a type whose simplest value is more than 64 constructors deep. Only the tests that run are looked at (those of the file given).
29. **"A type here may not hold a function or a type variable."** *Chosen:* none may be written anywhere in the type, even as an argument no constructor holds. A map key inside it must be `Key`.
30. **What counts as failing.** `False`, a run-time error, a timeout, or `host_limit`. Shrinking keeps only values that fail in the same way, so a `False` is not traded for an error.
31. **How values are written.** As L3 would, except that a map, which has no literal, is `{key: value}`, and another file's constructor or record is written without the file's prefix.
32. **The values.** *Resolved:* the user decided that a `Str` holds only Unicode code points: `str.of` returns `Option Str`, `None` for a list with a negative number, one above 0x10FFFF or a surrogate (SPEC.md section 5). *Chosen:* noncharacters such as 0xFFFF are code points and are kept; `str.split` with a separator that is no code point splits nowhere. Every property starts from the same seed, so one does not change with the others around it.

## Commas

33. **Space around a comma.** *Resolved:* the user decided that every `,` has space or a line break after it, everywhere outside strings, character literals and comments (SPEC.md section 4). *Chosen* where that leaves room: a comment (which can no longer follow on the line, question 34) or the end of the file right after the `,` does not count; a tab and a carriage return do. The tokenizer finds it, so it is reported before any mistake of the parser, at the `,`. Later the user decided that a `,` also has no space before it, unless it starts its line, where what is before it is indentation. *Chosen:* a tab and a carriage return are space here too, and the error is at the `,`.

## Comments

34. **Where a comment goes.** *Resolved:* the user decided that a `;` comment has a line of its own, inside brackets too: only indentation may be before it (SPEC.md section 1). *Chosen* where that leaves room: any blank space counts as indentation before a comment, spaces too, as before; a line of code is still indented with tabs. The error is at the `;`, unless the tokenizer finds another mistake before it on the line.

## as

35. **What `as` names.** *Resolved:* the user decided to add `pattern as name`. *Chosen:* it follows only a pattern that needs no brackets as a constructor's value, and no `::` or `|` follows the name, so that no reader has to know how tightly `as` binds. *Or:* make it the loosest pattern operator, as in ML, where `h :: t as xs` names the list. A name after `as` may not be `_`. `as` was already a keyword, for `use`.

## is

36. **`is`.** *Resolved:* the user decided to add `value is pattern`, whose pattern binds nothing. *Chosen:* it is a comparison, so it does not chain with `==`, `<` or `is`; its pattern takes `|` alternatives without brackets; `not x is P` is an error that asks for brackets (the user decided this later, over reading it as `(not x) is P`, which `not x == y` still is); it has space on both sides like `and`; and `is` is a keyword, so it can no longer name a value or a field. A pattern that every value matches, `x is _`, is not reported; an alternative that is never reached is (question 19). *Resolved* later: the user decided to add `value is not pattern`, meaning `not (value is pattern)`. *Chosen:* it is made in the parser from `is` and a choice of `False` or `True`, so messages about it are those of `is`; `is not(x)` with no space is an error.


## Nothing

37. **`~`.** *Resolved:* the user decided to add a type with one value, both written `~`. It is usable as a pattern, has `==` and is a map key but has no order, and property tests make it up and write it as `~`. `main` is as before. *Chosen* where that leaves room: at run time it is the block of no items, the product of no values (`../SPEC.md` section 1); `~` is a symbol, so it is no name and takes no prefix; `~` in place of a list, or a list in place of `~`, adds that the empty list is `[]` to the message; `-~` is a type error, like negating anything but an `Int`. No library signature changed: none gave a value that only stood for nothing.

## Building the compiler

38. **A stage's entry.** *Resolved:* the user decided that the stages stay separate programs, and that the tool may name any `pub` function as an entry, for building the compiler only: the language and `main` are unchanged, and `p11` gives users no way to run another function. *Chosen:* the function must be written with one parameter.
39. **Cycles between files.** *Resolved:* the user decided that they stay an error. The one place this has been awkward is the checker: `infer` and each of `matching`, `operators` and `records` need each other, so `infer` passes itself to them (`compiler/inferred.l3`). The three never need each other, so one argument of one type covers it. *Or:* allow cycles, which needs files that need each other to be compiled and cached together.

## State marks

40. **Passing a state on.** *Resolved:* the user decided to add `@name`, which passes a local and binds it again to what the call gives back, the only shadowing there is (SPEC.md section 3). *Chosen* where the rules leave room:
    - A call whose type is a function is refused, even where the state is itself a function: the types alone do not say how many arguments a call was meant to have.
    - A `Result` or `Option` without `?` is refused, even where the state is itself one.
    - What a pipeline puts into its last step counts as an argument of the call (`a |> f @a` is an error) and cannot be marked (`@a |> f`). Brackets round a step, or a `?` on it inside the pipeline, are refused.
    - At most one `?`: `(f @st ?)?` is an error.
    - A marked call that is a function's last expression is refused like the last line of a block, also on the line of its `=`, `=>`, `then` or `->`, and in a test.
    - The pattern on the left may not bind a marked name. `(a, b)` in more brackets is still a tuple; `(a, b) as p` is one value.
    - `@` needs space or an opening bracket before it: `x@a` is an error, so it is not read as an `as` pattern.
    - A constructor is a call: `Some @x` is checked like any other, and fails on the types.
    - Where marks may be depends only on the syntax, so the parser reports it, before any mistake of types.

41. **A value made before a mark.** *Resolved:* the user decided to accept it as built. A lambda or a partial call made before a mark keeps the old value, and may be used after: `@` stops the name from giving the old value later, and changes no value (SPEC.md section 3).

## Type parameters

42. **A parameter written twice.** *Resolved:* the user decided that `type T a a` and `alias A a a` are errors (SPEC.md section 2). They are reported at the second.

## Unused things

43. **Unused things.** *Resolved:* the user decided that unused `use`s, private definitions, types and aliases, locals and bound names are errors, and, for private types, constructors never built and record fields never read (SPEC.md section 3). *Chosen* where that leaves room:
    - `main` is a root only when it is `pub`, which is what makes it the program's.
    - The new value of an `@` mark that nothing reads is unused.
    - A `pub` type that is not `pub(all)` keeps its constructors and fields to its file, so it is clear that nothing else can build or read them: they are reported as a private type's are. Those of `pub(all)` types and of the standard library are not.
    - A record that is never built is reported like a constructor. `with` does not build one: it needs one to copy.
    - A property builds every constructor of the types it makes values of, being a test.
    - A field is read by `.field` and by a record pattern with anything but `_` for it. Not by `==`, ordering, map keys or `with`.
    - They are reported after every other mistake of the program.
44. **A type parameter that no value holds.** *Resolved:* the user decided that it is an error, for `type` and `alias` of every visibility. *Chosen:* a parameter only passed back to the same type, or round a cycle of types, holds nothing, so it is one too. A function's argument type counts as holding, as its result does. It is reported at the `type` or `alias`.

## Kept test results

45. **What a file's results are kept under.** *Chosen:* the compiler (the hash of the `p11` binary, which holds the seed and the standard library), the file's path and text, and in the same way the files it uses. A file's results are kept or not as a whole: one run that ends `host_limit` keeps none of them. (Prototype 11 has no fuel: a timeout keeps none of them either.) The program is still compiled whole, or read from the cache, before any result is used.

## Backtick strings

46. **String interpolation.** *Resolved:* the user decided on backtick strings, each `{expr}` a `Str`, with `"…"` unchanged and a backtick string with nothing in braces an error (SPEC.md section 4). *Chosen* where that leaves room: one line; the escapes of a string and `` \` ``, `\{`, `\}`; no backtick string or comment inside braces; not a pattern; a lone `}` and `{}` are errors; `\{` or `\}` in an ordinary string is still an unknown escape. The pieces are joined by one function of the prelude.

## Range patterns

47. **Integer range patterns.** *Open:* planned, but the user has not decided (SPEC.md section 10). Proposed: `a ..= b` includes `b`, `a ..< b` does not, and `..` alone is never a range. To settle: overlap and unreachability checking; empty ranges being errors; `_` still being needed.

## Nested record update

48. **Changing a field of a field.** *Resolved:* the user decided on `{ ctx with env.types = t }`, only after `with`, to any depth; paths under one field merged; overlapping paths an error; a path needing `= value`; the base evaluated once (SPEC.md section 5). *Chosen:* the values are evaluated in the order the record declares its fields, at each depth, as `with` already does, and not in the order written; the fields read on the way do not count as reads for the unused-field rule.

## Division

49. **`/` and `%` by a number.** *Replaced* by 51: the divisor is a sign type, and there is no `Result`.

50. **A type of non-zero integers.** *Resolved:* the user decided on the built-in sign types (51).

## Sign types

51. **The types.** *Resolved:* the user decided on built-in `NonZero`, `Natural` and `Positive`, with no subtyping; `/` and `%` requiring a `NonZero` or `Positive` divisor and giving a plain value; numbers fitting the expected type; `list.length` and `str.length` staying `Int` (to be looked at again); a fixed, sound table; conversions written out; and the same representation as `Int` (SPEC.md section 5).

52. **The table.** *Chosen:* as in SPEC.md, the rules listed and no others. In particular `Int` mixes with a sign type only as what is divided, and `Natural - Positive`, `Natural * NonZero` and `NonZero + Positive` are errors rather than `Int`.

53. **Numbers.** *Chosen:* a character literal is an `Int` and never of a sign type. A number beside an operator takes a sign type only where one is expected or the other operand has one, and for `/` and `%` only the left operand counts, so that `i % 10` and `100 / p` stay usable as `Int`s. See 61 for comparisons.

54. **What is not known yet.** *Chosen:* an operand whose type is not found when it is reached is an `Int`, or a `NonZero` if it is a divisor. See 60 for lambda arguments.

55. **Names.** *Chosen:* `int.non_zero`, `int.natural`, `int.positive`, `int.value`, `int.as_natural`, `int.as_non_zero`. `int.value` takes any sign type by a class of the checker's own, which no signature can name; it does not take an `Int`.

56. **Properties.** *Chosen:* the values of a sign type are those of `Int` with what is not of the type taken out: negatives are turned round and `0` becomes `1`.

59. **One less.** *Resolved:* the user decided on the pattern `name + 1` or `_ + 1`, which matches a `Natural` above 0 and binds what is one less as a `Natural`, only with the number `1` and with spaces as for an operator (SPEC.md section 5). *Chosen:* only where the value is known to be a `Natural`, not a `Positive`, a `NonZero`, an `Int` or a type not yet found; it takes brackets where a constructor with values does, before `as` and as a constructor's value; `h + 1 :: t` is `(h + 1) :: t`; after `is` only `_ + 1`, as `is` binds nothing.

60. **Lambdas last.** *Resolved:* the user decided that a call's lambda arguments are checked after its others, with the order of evaluation and the code made unchanged (SPEC.md section 5). *Chosen:* a call includes what a pipeline or brackets apply further to it; a constructor's values count; only an argument that is a lambda, brackets or not, is moved, not one holding a lambda, a record's field, or a lambda that is the function itself (`p |> (\\x -> x)`).

61. **Settled comparisons.** *Resolved:* the user decided that comparing a sign type with a number is an error, saying why, where the answer is always the same, and allowed where it can differ; literal comparisons only (SPEC.md section 5). *Chosen:* so `z > 0` and `z >= 0` are allowed on a `NonZero`; a `const` counts as its number; numbers inside tuples or lists that are compared keep the rule of values (`(p, 1) == (0, 1)` is `0 is not a Positive`); a pattern with a number outside the type is refused as before, with the new wording.

62. **Values that need themselves.** *Resolved:* the user decided that a value that needs itself is a compile error, a value being a definition with no parameters, by the restrictive rule: it may not be referred to by anything it refers to, through any definitions, lambdas included (SPEC.md section 1). *Chosen:* the error is at the signature of the first such value written in the file, and names a shortest chain; it is reported after type errors and before unused things. Files cannot use one another in a circle, so a chain stays in one file. A `const` is a written number and cannot be in one. The machine keeps its check when run, which L3 no longer reaches, since L2 shares it.

## Constants

57. **`const`.** *Resolved:* the user decided on `const name = number` and `pub const`, at the top level only, the right side one integer literal, negative or not; each use typed on its own, as if the number were written there; `const` a keyword; no shadowing, unused is an error, and `pub` and file prefixes as for definitions (SPEC.md section 5).

58. **What is left open.** *Chosen:* no brackets or `- 1` with a space, no character literal or other kind; no signature; no local `const`; no `pub(all)`; a constant is not a pattern, as a name there binds; a test's limit stays a written number; a `pub const main` is refused like any other `main` that is not a function; `const` is now a word no value, parameter or field may be called.

