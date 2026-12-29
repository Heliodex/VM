# Questions about SPEC.md, from implementing it

Where the specification is silent, unclear or contradicts itself, the compiler takes the more restrictive choice. Each entry is the choice and the other options.

## Contradictions

1. **`option.or` is named after an operator.** Section 9 lists `or : a -> Option a -> a`, and section 4 makes `or` an operator.
   *Chosen:* a definition named `or` is allowed only in the library's `option`, and `option.or` can be written. *Or:* rename it (`option.with_default`, `option.value_or`), which removes the special case.
2. **`|>` is loosest, so it takes in comparisons.** `xs |> list.sum == 3` is `xs |> (list.sum == 3)`, a type error. In a test, brackets are needed.
   *Chosen:* as the table says. *Or:* put `|>` above the comparisons.

## Missing

3. **Which characters a name has.** *Chosen:* ASCII letters, digits and `_`, not starting with a digit; a type or constructor starts with `A`–`Z`. No `'`, `-` or `?`, and no non-ASCII letters.
4. **`-` before a digit.** *Chosen:* `-5` is a number when a space precedes it or nothing that ends an operand does. So `a-5` and `a - 5` subtract, and `a -5` applies `a` to -5. There is no negation of a name: write `0 - n`.
5. **How tightly `?` binds.** *Chosen:* it applies to the whole application before it, as in L2: `list.sum xs?` is `(list.sum xs)?`. *Or:* bind it to the last atom.
6. **What `?` needs to know.** *Chosen:* it must be known there whether the value is a `Result` or an `Option`, from the value or else from what the enclosing function returns. A `?` is not allowed in a guard. It may be anywhere else, including an argument, a branch, or the right side of `and`.
7. **Whether `let` takes a pattern.** Section 3 says `let` binds a value. *Chosen:* a name or `_` only, so a tuple is taken apart with `match` or a parameter. This was the biggest nuisance in porting the JSON printer, and allowing patterns that always match, as L2 and L3's parameters do, seems right.
8. **Constructors as functions.** *Chosen:* a constructor is a function of its values, curried, and can be passed and partly applied (`list.map Circle xs`).
9. **Field punning in an expression.** `Point { x }` appears in section 5 as a form. *Chosen:* it is a pattern only; building a record takes `x = x`.
10. **A record type and a constructor with one name.** *Chosen:* an error.
11. **A local or a top-level name that is also a file's prefix.** *Chosen:* an error where `name.x` is written, since it could mean either.
12. **Shadowing.** *Chosen:* allowed for locals, over locals and top-level names. A file's own definition may hide `not`. The built-in types and `True`, `False`, `Some`, `None`, `Ok`, `Err` cannot be declared again.
13. **What `main` may be.** Section 1 says a function of its input. *Chosen:* `p10` runs `Str -> Str` and `Str -> Result Str Str` (the `Err` is written to the standard error), and refuses other types. *Or:* check a structured input as L2 does, which needs a syntax for inputs.
14. **A file of the program with a library file's name.** *Chosen:* an error. *Or:* the program's file wins.
15. **`fuel`.** It is not a keyword. *Chosen:* `fuel n` is the last two words of a test. A test with none gets 10,000,000 steps.
16. **Which tests run.** *Chosen:* those of the file given. Tests of the files it uses are checked but not run.
17. **The library's edges.** *Chosen:* `nth` counts from 0; `take` and `drop` of 0 or less take and drop nothing; `sort_by`'s function is a strict "goes before".
18. **`pub alias` and private types.** Section 1 names `pub` signatures and `pub(all)` types. *Chosen:* a `pub alias` may not mention a private type either. A private alias of public types may be used in a `pub` signature. The fields of a `pub` (not `pub(all)`) type may be private.
19. **Unreachable alternatives.** An arm that is never reached is an error. *Chosen:* one alternative of an or-pattern that is never reached is not. *Or:* report it too.
20. **`Eq` and `Key` through a type that refers to itself.** *Chosen:* at the inner reference, the type's arguments must have the class too, even one that no constructor holds.

## Consequences of the layout rules worth a second look

21. **No block inside brackets.** Since layout is not read there, a `match` cannot be an argument or a lambda's body inside `(…)`. `list.map (\x -> match …) xs` has to become a top-level function or a `let` of a lambda with a block.
22. **Or-patterns stay on one line.** `|` is not an operator, so a line cannot start with it, except in a `type` declaration. The word counter's table of punctuation is one long line.
23. **No `else if` guard chains in `match` without `_`.** A chain of range tests is `_ if … =>` arms, which reads less well than L2's `cond`; `if … else if` serves outside a `match`.
