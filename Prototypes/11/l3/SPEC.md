# L3 (draft 13)

Prototype 11 implements this (`../fast/`, with the compiler in `compiler/`), but for what section 10 says is only planned. The examples are not run as they stand here; `programs/` holds programs that are.

L3 keeps what L2 (Prototypes 9 and 10) is underneath: pure, strict, statically typed, laid out by indentation, on a small machine. It changes the surface. Each change answers something that was awkward in the JSON printer, the word counter or the compiler.

## 1. A file is a list of declarations

```
; A .l3 file. The order of declarations does not matter.
use list

pub(all) type Pair a = Pair a a

pub swap : Pair a -> Pair a
swap (Pair.Pair x y) = Pair.Pair y x

test swap (Pair.Pair 1 2) == Pair.Pair 2 1

pub swapAll : [Pair a] -> [Pair a]
swapAll pairs = list.map swap pairs
```

- A declaration is a `use`, a `type`, an `alias`, a `const`, a definition with its signature, or a `test`. It starts in the first column.
- `pub` makes a definition, constant, alias or type visible to files that use this one. Nothing else is.
- A type has three levels:

| Written | Other files can name the type | Other files can build, read and match it |
| --- | --- | --- |
| `type` | no | no |
| `pub type` | yes | no: only through the file's `pub` definitions |
| `pub(all) type` | yes | yes |

- A `pub` signature or `pub(all) type` may not mention a type that is not `pub`.
- Definitions may refer to each other in any order. There is no `let rec`, `letrec`, `mutual` or `fix`.
- A definition with no parameters is a value, computed when first used, once. It may not need itself: nothing that its body refers to, and nothing that those definitions refer to, and so on, may be the value. This is a compile error that names the chain, as `the value a needs itself: a -> f -> a`. A reference counts wherever it is written, also in a lambda or a branch that is never run, so `next = \n -> next (n - 1)` is refused: give it the parameter. Functions that call themselves or one another, with no value in the chain, are as they were.
- There are no sections and no `---`. A comment starts with `;`, goes to the end of its line, and has that line to itself: only indentation may be before it, inside brackets too. A `;` in a string or a character literal starts no comment.

**Why:** a file had one value, so the library was one file per function, and the compiler kept its own copies of helpers.

### Using a file

```
; list.reverse, list.sort
use list
; jp.value
use json/parse as jp
```

A name from another file is **always** written with its file's prefix, so where it comes from is visible where it is used. This goes for types and constructors too: `char.Kind`, `char.Kind.Letter`. The prefix is the last part of the path, or the name after `as`. It is then taken: no definition or local of the file may have the same name (section 3). Built-in names, such as `Some`, `Ok` and `Map`, have none.

Paths are from the root folder. Cycles between files are an error. Each name stays as generic as it was where it was defined.

### A program

A program is a file with a `pub main`. Its type is `Str -> io.Step`, of the file `io` of the library; a `pub main` of any other type is an error. Its argument is the text given on the command line, and the `Step` it gives says what it does:

```
use io

pub main : Str -> io.Step
main _ = io.filter (\text -> text)
```

```
pub(all) type Step =
	| Done
	| Fail Str
	| Write Str Step
	| Read (Option Str -> Step)
	| ReadAll (Str -> Step)
```

`p11 file.l3 argument` runs `main` on the argument and acts out its `Step`:

- **`Done`** ends the program, which succeeded.
- **`Fail text`** writes the text to the standard error and ends the program, which failed (exit status 1).
- **`Write text next`** writes exactly the text, with no newline added, to the standard output, and goes on with `next`.
- **`Read f`** reads a line of the standard input and goes on with `f (Some line)`, the line without its newline (a carriage return before it is part of the line, and a last line needs no newline). Where the input has ended it goes on with `f None`, as does every `Read` after that.
- **`ReadAll f`** goes on with `f` of all of the input that has not been read, as it is; `""` if none is left.

What has been written is out before more of the input is waited for, so a program can be used line by line. A `Step` holds only functions of what is not yet known, so a program may go on for any number of them, and holds no more for having done so than it keeps itself. L3 is strict: the `Write`s before the next `Read` are all made before the first of them is written, so a loop that never reads and never ends writes nothing.

The argument and the input must be UTF-8, or the program stops with a message; a line is checked when it is read, and what was written before it stays written. It stops too, with status 1, when the input cannot be read or the output cannot be written; a closed pipe ends it as it ends other commands. The stack limit (`-stack-mb`) is that of each function call the `Step`s lead to, and a program has no time limit.

A test cannot read or write, and acts out a program with `io.run` instead (section 9).

## 2. Every top-level definition has a type

- Every top-level definition, `pub` or not, function or value, **must** have a signature.
- A signature is written **directly above** its definition. Only comments may come between them. A signature without a definition, or apart from it, is an error.
- A signature's variables are fixed: the definition must work for every type.
- Local bindings and lambdas take no signature: their types are inferred. A local binding is not generic, so anything generic goes at the top level.
- There are three constraints, all built in:
  - `Ord a`: `<` and friends. `Int` and `Str`.
  - `Eq a`: `==` and `!=`. Any type with no function anywhere in it, `~` among them. Comparing functions is a compile error.
  - `Key a`: a map key. Any type with no function and no map in it. Every `Key` type is an `Eq` type.
- Constraints come before the type, separated by commas and ended by a dot: `Ord a, Ord b. a -> a -> b -> b -> Bool`.

```
pub max : Ord a. a -> a -> a
max a b = if a < b then b else a
```

**Why:** a type that came only from later use gave `check` its behaviour, makes `<` assume `Int`, and puts errors far from their cause. With every signature known, each body is checked on its own, in any order, with no need to find which definitions call each other.

### Type aliases

`alias Name a = …` names a type that already exists. It is only a shorthand: the two are the same type.

```
alias Error = (Int, Str)
alias Parsed a = Result (a, [Int]) Error

number : [Int] -> Parsed Int
```

An alias takes all its parameters wherever it is used, and may not refer to itself. `pub` exports it.

The parameters of a `type` or an `alias` have different names: `type T a a` and `alias A a a` are errors.

## 3. Definitions, functions and blocks

```
area : Shape -> Int
area match
	Shape.Circle r => 3 * r * r
	Shape.Rect w h => w * h

hypotSquared : Int -> Int -> Int
hypotSquared a b =
	let square = \x -> x * x
	square a + square b
```

- `name p1 p2 = body`. The body is on the same line, or a block below.
- A parameter is a name or a pattern that every value matches.
- A block is any number of lines, then one expression. A line is a `let`, a check (below), a call with a state mark (below) or an `if` without `else` (section 6).
- `let` takes a name, or any pattern that every value matches: `let (a, b) = halve xs`, `let Point { x } = p`, `let (q, r) = divide n ?`. A pattern that some value does not match is an error, and takes a `match`.
- `\x y -> e` is a lambda, a function without a name. Its body is on the same line, or a block below:

```
let describe = \x ->
	let doubled = x * 2
	str.show_int doubled
```

- `let` binds a value, which may be a lambda. It cannot take parameters, and it cannot use its own name. A function that calls itself is defined at the top level, and is passed what it needs.
- A lambda sees the names around it.
- A call in tail position uses no stack.

### A function that matches its last parameter

A function may write `match` in place of its last parameter and of `=`, with the arms below it:

```
map : (a -> b) -> [a] -> [b]
map f match
	[] => []
	x :: xs => f x :: map f xs
```

- `name p1 … pn match` takes one parameter more than it names. That last one has no name, and is what the arms match.
- The arms are those of a `match`, indented by one tab, with the same patterns, guards, coverage and state marks. What is said of the whole `match`, such as a missing case, is said at the word `match`.
- Only a top-level definition can be written so: not a lambda, a `let` or a test.
- **It is the only way to write such a function.** A definition whose whole body is a `match` on its last parameter, which no arm reads but one whose whole pattern is `_`, is an error that says to write it so. Such an arm binds the parameter's name in place of `_`, as `other => render other` (a group under `_` likewise). A `match` on anything else, on a parameter that is not the last, on a tuple of them, or after any other line of the block (a `let`, a check, a marked call or an `if` without `else`) is written as before, and so is one with an arm of another pattern that reads the parameter.

**Why:** functions that only take their last parameter apart are common, and named it just to match it.

### No shadowing

A name is not bound while it already means something. A local, whether a parameter, a lambda's parameter, a name in a `let` or an arm's pattern (after `as` and from a record's field too) or a test's variable, may not have the name of:

- a local in scope,
- a top-level definition of its file, wherever it is written,
- the prefix of a file that its file uses, or
- `not`.

No definition may be named `not` either, or have the name of a prefix. With `use str` nothing else in the file is called `str`, and with `use x/y as z` it is `z` that is taken, and not `y`.

Scopes beside one another, such as two arms or two lambdas, may use a name again. A `let`'s name is not yet in scope in its value. Fields and types are apart from values, so a local may have the name of a field or of a type's parameter. The one way to bind a name again is a state mark, below.

```
f : Int -> Int
; an error: n is already a local
f n =
	let n = n + 1
	n
```

**Why:** there was no way to write a function on one line. Two forms of function are enough: top-level definitions, which have names, signatures and recursion, and lambdas, for short local helpers.

### State marks

`@name` in a call's argument passes the local `name` there, and binds `name` again to the new value that the call gives back. This is the only shadowing there is, and it cannot be written out by hand.

```
; fresh : St -> (Int, St)
both : St -> (Int, Int, St)
both st =
	let a = fresh @st
	let b = fresh @st
	(a, b, st)
```

| Written | Means |
| --- | --- |
| `let t = state.fresh @st` | `let (t, st) = state.fresh st` |
| `let (t, params) = builtType ctx @st owner` | `let (t, params, st) = builtType ctx st owner` |
| `let v = x @a @b` | `let (v, a, b) = x a b` |
| `check @st x ?` | `let st = check st x ?` |
| `x @a @b` | `let (a, b) = x a b` |
| `let v = xs \|> f @st` | `let (v, st) = xs \|> f st` |
| `let v = f @st x ?` | `let (v, st) = f st x ?` |

1. A call gives back its values with the states **last**, in the order of the marks. A tuple written on the left takes the marked names after its own parts, and any other pattern is one value. A line with no `let` gives back the states only: one as it is, more as a tuple.
2. Only a local's name is marked: no top-level name, field, name of another file or bracketed expression.
3. A marked name is not another argument of the same call, marked or not, what a pipeline puts in included: `x @a @a`, `x @a a` and `x a @a` are errors. So is binding it on the left. `x @a (f a)` is allowed: `f a` sees the old `a`.
4. A mark is on the call's own argument, never inside brackets, a nested call or an operator. In a pipeline only the last step has marks, and what goes into it has none. The whole of the right side may be in brackets: `(xs |> f @st)?`.
5. The call is complete, and is the whole of a `let`'s value or of a line. A call that gives a function is refused. A `Result` or an `Option` needs `?`, since a state cannot be taken out of one.
6. The new value has the type of the old.
7. A line with no `let` is not the last of its block, and a marked call is not the last thing a function does: nothing would see the new value.
8. A mark is only in the function's own lines, or in the `if` branches and `match` arms that **end** the function, and in those inside them (and in an `if` without `else` in any of these: section 6). So it is not in a `let` value's block, a condition, a guard, a matched value or a branch followed by more code. In a lambda the same holds of the lambda's body, and only names that the lambda binds itself may be marked. A test's body is like a function's.

**A field of a local.** A mark may name a field, or a field of a field, of a local record, as `{ world with player.hp = x }` does:

```
let k = rng.below n @world.rng      ; let (k, r) = rng.below n world.rng
                                    ; let world = { world with rng = r }
```

- The call is given the field, and `world` is bound again to the record with what the call gives back there. Where this section says a marked name, the local is meant: it is what is shadowed.
- Paths of one local may be marked in one call if none is inside another: `x @w.a @w.b` is allowed, and `x @w @w.a` and `x @w.a @w.a.b` are errors.
- Another argument of the call may read the same local at a field that is not inside a marked one, nor holds one: `rng.below w.size @w.rng` is allowed, and `f w @w.rng` is an error.
- The local is not bound on the left.

`@` is written against its name, with space or an opening bracket before it.

`@` stops the **name** from giving the old value later. It changes no value: what was made from the old one keeps what it had, so a lambda or a partial call made before a mark still has the old value, also when it is used afterwards.

```
let next = \n -> st.next + n
let a = fresh @st
; next still counts from the old st
(next 0, st.next)
```

**Why:** a state passed by hand takes a new name at each step, `st2`, `st3`, and a wrong number is easy to write and hard to see.

### A check on its own line

A line of a block may be a `?` whose value is `~`, with no `let`. It is run for the error it may return:

```
env.unused ctx name pos ?
let t = resolve.resolve ctx syn ?
env.at ctx pos (bare t) ?
```

- The line ends with `?`, on a `Result ~ e` or an `Option ~`. A line with any other value is an error, so nothing that matters is dropped unsaid.
- It is not the last line of its block, which is the block's value.
- **It is the only way to write it:** `let _ = e ?` and `let ~ = e ?` where the value is `~` are errors that say to drop the `let`.
- A call with state marks is a line of its own kind (above), whatever it gives.
- **A check that runs only when a condition holds is an `if` without `else`** (section 6). A check line that is an `if` with one branch that gives nothing, `Ok ~` or `Some ~` (or an `if` that gives one of them either way), as `(if c then check x else Ok ~) ?`, is an error that says to write `if c then` with the check below it, and `if not (c) then` where it is the `then` branch that gives nothing. So is the line `if c then check x ? else ~`. An `if` whose two outer branches both do something, as an `else if` chain of checks that ends in `Ok ~`, is not one, and neither is an `if` that is a block's value.

**Why:** a check was written as a `let` that threw away nothing.

### Lines and brackets

Indentation is tabs, and no line starts with spaces. Inside `(…)`, `[…]` or `{…}`, line breaks and indentation mean nothing but for what is said below of the brackets themselves, so a long expression is wrapped in brackets. A line that starts with an operator continues the line above.

What follows is what the compiler takes. Of the ways it allows, the formatter writes one: see `FORMAT.md`.

### Brackets over several lines

A list, a tuple, and the braces of a record pattern's fields are written on one line, or broken with one item to a line. **A record with fields is always broken:** where it is built, `Point { … }`, where it is updated, `{ p with … }`, and where its type is declared, also when it is inside another record, which is then broken as anything is that holds it. A record with no fields, `R {}`, may be on one line. **A record pattern is written on one line.**

```
[1, 2, 3]

Vars {
	st,
	ids = id :: found.ids,
}

{ world with
	turn = turn,
}

Marker {
	ordered = False,
	body = Text {
		line = 1,
	},
}
```

- On one line there is no trailing `,`.
- Over several lines, nothing follows the opening bracket on its line, but for the `x with` of a record update, which is all on that line. Each item starts a line, indented one tab more than the line of the opening bracket, and ends with a `,`, which is on the line where the item ends. The closing bracket starts a line, indented like the line of the opening bracket, and more may follow it there. Lines of comments may stand between.
- Brackets with no items to separate, as `(…)` round a call, may have their first content on the opening line. If the content spans lines, the closing bracket starts a line in the same way. A `(…)` with one thing and a `,` after it is an error.
- A `[…]` or a `{…}` has items however few it holds, and so does the `[…]` of a type.
- **Closing brackets are written together.** Where two brackets open on one line and close on later lines, and nothing between their closing brackets takes a line, the outer one closes on the line of the inner one: `})`, and `) more)`.
- Within an item, or within brackets that have no items, line breaks and indentation mean nothing.
- Anything else is an error.
- A `,` ends a lambda's body that has its lines below, so any item may be such a lambda.

In the running text of this document, a record is written on one line for short, as `Point { x = 1, y = 2 }`; in a program it takes lines.

A record cannot be written where a line cannot be broken: in the braces of a backtick string, which is named with `let` before the string. What is updated is written on the line of the `{`, so it is a name or a short expression, not a record written out there.

**Why:** a broken list could be written many ways. Now adding an item touches one line, and every record reads the same way.

There is one exception to what line breaks mean inside brackets, for a lambda's body. **When a lambda's `->` is the last thing on its line, inside brackets**, layout counts again, for the body below:

```
list.map (\x ->
	match x
		0 => 1
		_ => x
) xs
```

- The body's lines are indented with more tabs than the line the `->` is on, however that line came to be there. Inside the body every layout rule holds as it does outside brackets: blocks, `let`, `match`, `if`, and lines that start with an operator.
- The body ends at a `,` between the items of the innermost bracket around the lambda, or at that bracket's closing bracket, which starts a line as above.
- Nothing else ends the body: a line indented no more than the `->` line is an error.
- Brackets inside the body switch layout off again, and a lambda inside them can switch it on again, in the same way.
- A lambda whose body starts on the line of its `->` follows the rule for brackets. So does the `->` of a type.

**Why:** in L2 a bracketed expression had to fit on one line.

### Unused things

What is written and not used is an error, with its line and column. These are unused:

- a `use` of a file of which nothing is named;
- a private definition, type or alias that nothing `pub` and no test leads to. A group that only refers to itself is unused. A `main` that is not `pub` is not the program's, so it is no exception;
- a local, a parameter, a lambda's parameter, a name that a pattern binds (after `as` and from a record's field too) or a test's variable, that is never read. Write `_`, or leave the field or the variable out. A name that starts with `_` is a name like any other;
- the new value that `@name` binds, if nothing reads it. Write the call without `@`, with `_` for that value;
- a constructor that is never built, or a record that is never built;
- a record field that is never read. A field is read by `record.field`, and by a record pattern that has anything but `_` for it, punned fields included. `==`, ordering, the keys of a map and `with`, which copies, do not read it;
- a parameter of a `type` or an `alias` of which no value holds one: it is in no constructor's values, field or aliased type, or is only passed on to a type that holds none of it, itself included. So `type T a = | Nil | More (T a)` is an error. `Map k v` is built in and unaffected.

A use by a test counts. So does a property making up values: it builds every constructor of the types its variables are made of.

Constructors and fields are looked at for private and `pub` types, whose values and fields only their own file can see. Those of `pub(all)` types and of the standard library are not reported.

These are reported after every other mistake in the program, the first of the first file that has one. In a file, unused constructors and fields come after the rest.

**Why:** what is not used is often a mistake, and always something to read for nothing.

## 4. Operators

From tightest to loosest:

| Operators | Meaning | Groups |
| --- | --- | --- |
| `-x` | negation, of an `Int` | prefix |
| `f x` | application | left |
| `* / %` | | left |
| `+ -` | | left |
| `::` `++` `..` | cons, join lists, join strings | right |
| `:.` | in a pattern only: the front of a `Str` (section 6) | right |
| `\|>` | `x \|> f` is `f x` | left |
| `== != < <= > >=` `is` | give `Bool`; `is` takes a pattern on its right | only `<` and `<=` chain (below) |
| `and` | stops early | right |
| `or` | stops early | right |

`|>` is between the joins and the comparisons, so `xs |> list.sum == 3` compares the sum, and `x :: rest |> list.reverse` reverses the whole list.

`::` is `a -> [a] -> [a]`: it is for lists, and nothing of it is for a `Str`. `++` is `[a] -> [a] -> [a]`, and `..` is `Str -> Str -> Str`. `:.` is no operator of expressions, only of patterns, where it groups as `::` does.

`not` is a function. There are no user-defined operators.

### Chained comparisons

`a < b <= c` asks whether `b` is in a range:

```
isDigit : Int -> Bool
isDigit c = '0' <= c <= '9'
```

- A chain is two comparisons, each `<` or `<=`, mixed freely, so it always reads from low to high. A chain with `>`, `>=`, `==` or `!=`, or with a third comparison, is an error.
- `a < b <= c` means `a < b and b <= c`, but `b` is computed once. `c` is computed only if `a < b` holds.
- The rules for two comparisons hold for each of the two, among them that a comparison whose answer a sign type settles is an error.
- **It is the only way to write a range.** Two comparisons that are operands of one chain of `and`s, beside one another or not and in brackets or not, that bound one name from below and from above, as `c >= 'A' and c != 'I' and c <= 'Z'`, are an error that says to write `'A' <= c <= 'Z'`, with the bounds in full. Where an `is` between them binds a name that a bound uses, it says to write the chain after that `is`. They may be `<`, `<=`, `>` or `>=`, with the name on either side. Where what is compared twice is not a name, or the two bounds are on the same side, `and` is as before.

**Why:** a range test named its value twice, and its ends could be read in any order.

### Testing a pattern

`value is pattern` is `True` when the value matches the pattern, and else `False`.

```
if token is Token.Name _ | Token.Number _ then ... else ...
```

- It is one of the comparisons: looser than `|>` and the arithmetic, tighter than `and` and `or`, and it does not chain with another comparison or another `is`.
- The pattern is a whole pattern, alternatives and all: `x is 1 | 2 and y` is `(x is 1 | 2) and y`. A constructor's values go with it, so `x is Some _` needs no brackets.
- `value is not pattern` is `not (value is pattern)`. The whole pattern is negated, alternatives and all: `x is not "(" | "["` is `True` when `x` is neither. It binds nothing either, is the same comparison in precedence and in not chaining, and has space on both sides. `not` is no keyword: after `is` it can be nothing else, since no pattern is a name there.
- The pattern **binds no names**, except in a condition (below): it may have only `_`, `~`, numbers, `_ + 1`, strings, constructors, lists, tuples, records with such parts, `"--" .. _`, and alternatives of these. A name, or `as`, is an error. To compare with a value, use `==`.
- A pattern that **every value matches** is an error after `is` and `is not`, in a condition, a guard or anywhere else, as it tests nothing: `x is _`, `x is (_, _)`, `x is y`, `x is Point { x = _ }`, `x is True | False`. A test is left out, a value or its parts are named with `let`, and values are compared with `==`.
- As with any comparison, application binds tighter, so `not x is None` would be `(not x) is None`, which is rarely meant. It is an **error**, and so is `not x is not None`: write `x is not None` (or `not (x is None)`) to negate the test, or `(not x) is None` to test what `not` gives.
- `is` is a keyword, so nothing can be named `is`.

**`is` binds names in a condition.** In a condition under a pattern (section 6), a guard, or the condition of an `if`, the pattern after `is` may bind names:

- The `is` is the whole condition, or an operand of `and`. Under `or` or `not`, and in `is not`, its pattern binds no names, as everywhere else.
- The names are seen by the operands of `and` after it, and by what the condition guards: the arm's body or the `then` branch.
- The rules for names hold: none may be shadowed, and each must be used.

### Spaces

The **binary operators** are `*` `/` `%` `+` `-` `::` `:.` `++` `..` `|>` `==` `!=` `<` `<=` `>` `>=` `and` `or` `is`. Each must have space on both sides. A line break counts, so a line may start `+ x`. `(a)+(b)`, `a-b`, `1..2` and `s..t` are errors. The `/` in the path of a `use` is not an operator. Nothing here applies to `.`, `?`, `,`, `->`, `=>`, `=`, `:`, `|` or `\`.

A `,` must have no space before it, and a space or a line break after it, wherever it is written: in a list, a tuple, a record, the constraints of a signature, the variables of a property. A `,` in a string, a character literal or a comment is not a `,` of the language.

A `-` with space, an opening bracket or the start of the file before it, and no space after it, is **negation**. So `a - b` subtracts, `a -b` applies `a` to the negation of `b`, and `a-b` and `a- b` are errors. A line that starts `-x` is a new expression, not a continuation.

Negation takes the operand right after it with its `.field`s, and binds before application and `?`:

- `-5` is a number, also in a pattern. `-x` and `-(a + b)` are only expressions.
- `-p.x` negates the field.
- `f -x` applies `f` to `-x`.
- `-f x` and `-x?` are errors: write `-(f x)` or `-(x?)`.

Negating anything but an `Int` is a type error.

A **character literal** such as `'a'` is an `Int`, its code point: `'a' == 97`. It takes the escapes of a string, and `\'`. It may be used as a pattern.

`Bool` is a type, `True` or `False`. A condition must be a `Bool`.

`/` rounds down, towards negative infinity, and `%` has the sign of the divisor: `-7 / 2` is `-4` and `-7 % 2` is `1`, `7 / -2` is `-4` and `7 % -2` is `-1`. The divisor of either is a `NonZero` or a `Positive` (section 5, Sign types), so there is no division by zero when run, and they give a plain value. An `Int` divisor is an error: make it a sign type first. A number written as the divisor is one if it is not `0`; `0` and `-0` are compile errors.

```
average : [Int] -> Option Int
average xs =
	let count = int.positive (list.length xs) ?
	Some (list.sum xs / count)
```

**Why:** `(+ h (sum t))` is hard to read at any length, and truth was 0 and 1.

### Backtick strings

```
`{name} has no field {field}`
```

A string between backticks holds expressions in braces. It is the text with each `{…}` replaced by what its expression gives.

- Each `{expr}` is a `Str`. Nothing is converted: write `{str.show_int n}`.
- It has at least one `{…}`. Without one it is an error: write `"…"`. An ordinary string is as before, and braces in it are only braces.
- It is on one line, and so are its braces.
- The escapes are those of a string, and `` \` ``, `\{` and `\}`. A `}` in the text is written `\}`; alone it is an error.
- `{}` is an error.
- Braces may hold any expression that fits on one line, with record patterns and ordinary strings, but no record with fields (which takes lines: name it with `let` before the string), no backtick string and no comment. `?` returns from the function around the string. An `@` there is inside another expression, so it is refused (section 3).
- A backtick string is not a pattern.

**Why:** messages made with `str.join "" [..]` hide their words among brackets and commas.

## 5. Data

```
; a tuple: (Int, Str)
(1, "a")
; a list: [Int]
[1, 2, 3]
; the empty list
[]
0 :: rest

type Shape =
	| Circle Int
	| Rect Int Int

type Point = {
	x : Int,
	y : Int,
}

let p = Point {
	x = 1,
	y = 2,
}
```

- A constructor takes any number of values.
- A `type` is either a **choice of constructors**, whose values have no names, or a **record**, `{ name : Type, … }`, which has named fields and no constructor in its declaration. A constructor cannot have named fields: give it a record, `| Node Branch`.
- A record is built and matched with its type's name: `Point { x = 1, y = 2 }`, `Point { x }`. From another file that is `tree.Point { … }`.
- In building a record, a field's name alone stands for `name = name`, where the name is a local or a value of this file: `Point { x, y = 0 }`, and from another file `tree.Point { x }`. It is the same after `with`: `{ p with x }` is `{ p with x = x }`.
- `p.x` reads a field, and `{ p with x = 3 }` copies with a change.
- After `with`, and only there, a **path** changes a field of a record inside the record: `{ ctx with env.types = t }` is `{ ctx with env = { ctx.env with types = t } }`, to any depth.
  - Paths under one field are one change of it: `{ ctx with env.a = 1, env.b = 2 }`.
  - Paths that overlap are an error: `env = x` with `env.a = 1`, or one path twice.
  - A path of two or more fields needs `= value`.
  - Each field but the last is a record whose fields can be seen here, as for a `with` written out.
  - The record being copied is evaluated once. Reading a field of it on the way does not count as reading the field (section 3).
- Different records may share field names. A `.` or `with` needs the record's type to be known at that point, or it is an error.
- `~` is the type with one value, which is also written `~`. It stands for "nothing to give", as in `Result ~ Str`, `Ok ~` or the set `Map Str ~`. As a pattern it matches every value of its type, so `let ~ = u x` is a `let` (but a `?` whose value is `~` takes no `let`: section 3). It can be compared with `==` and `!=` and be a map key; it cannot be ordered. It is not the empty list, which is `[]`.
- `Str` is text: a sequence of Unicode code points, which are 0 to 0x10FFFF but for the surrogates, 0xD800 to 0xDFFF. When run it is the bytes of its UTF-8, which the library encodes and decodes; a program sees only code points. `str.chars` gives the list of them, `str.of` makes a `Str` of a list, or `None` if it holds any other number, and `str.length` counts them. There is no other way to a `Str` with one: a source file, and the argument and input of a program, must be UTF-8, or they are refused, and no escape writes a code point by its number. A `Str` is walked without making the list by the patterns of section 6.
- `Map k v` is used through `map.empty`, `map.get m k`, which gives `Option v`, `map.has m k`, `map.put m k v`, `map.remove m k` and `map.entries`.
- `Option a` (`Some a`, `None`) and `Result a e` (`Ok a`, `Err e`) are built in.

`head`, `tail`, `fst`, `snd` and L2's `@` are gone: use `match` or a pattern. (`@` is now the state mark of section 3.)

**Why:** one value per constructor meant trees built from nested pairs, read with chains of `fst` and `snd`. `⟨ ⟩` is hard to type. `head` and `tail` duplicated `match`.

### Constructors are named with their type

A constructor is written after the name of the type that declares it, and a `.`, wherever it is built or matched:

```
type Expr = | Int Int | Name Str

show : Expr -> Str
show match
	Expr.Int n => str.show_int n
	Expr.Name x => x
```

- This holds also in the file that declares the type. From another file the file's prefix comes first: `ast.Expr.Int`.
- **It is the only way to write one.** A constructor's name alone is an error that says what to write.
- The built-in constructors `Some`, `None`, `Ok`, `Err`, `True` and `False` are written alone, and only so.
- The name is the declaring type's, not an alias's.
- Two types of one file may have constructors of the same name, and a constructor may have the name of a type. One type's constructors have different names.
- Records are as they were: they are written with their type's name already.

**Why:** a file's constructors needed different names, so types were told apart by letters put in front, as `XName` and `PName`.

### Sign types

Three built-in types of integers: `NonZero` (not 0), `Natural` (0 or more) and `Positive` (more than 0). They are not subtypes of `Int` or of each other: nothing changes type by itself. When run they are `Int`s, so arithmetic on them costs what it does on `Int`s.

**A number written out** has whatever type is expected, if its value allows: with `size : Positive`, `size = 5` is one, and `0` there is an error. Where nothing calls for a sign type it is an `Int`. Brackets do not matter. A character literal, `'a'`, is always an `Int`.

**Operators.** This is the whole table. Where there is no rule, it is an error: make one side into what has a rule, or both into `Int`s. Each rule is true of every value.

| Operator | Sides | Gives |
| --- | --- | --- |
| `+` | `Int`, `Int` | `Int` |
| | `NonZero`, `NonZero` | `Int` |
| | `Natural`, `Natural` | `Natural` |
| | `Positive`, `Positive`; `Positive`, `Natural`; `Natural`, `Positive` | `Positive` |
| `-` | `Int`, `Int`; `NonZero`, `NonZero`; `Natural`, `Natural`; `Positive`, `Positive` | `Int` |
| `*` | `Int`, `Int` | `Int` |
| | `Positive`, `Positive` | `Positive` |
| | `Natural`, `Natural`; `Natural`, `Positive`; `Positive`, `Natural` | `Natural` |
| | `NonZero`, `NonZero`; `NonZero`, `Positive`; `Positive`, `NonZero` | `NonZero` |
| `/` | `Natural` or `Positive`, then `Positive` | `Natural` |
| | any other, then `Positive`; any, then `NonZero` | `Int` |
| `%` | any, then `Positive` | `Natural` |
| | any, then `NonZero` | `Int` |
| `-x` | `Int`, `Natural` | `Int` |
| | `NonZero`, `Positive` | `NonZero` |

A number written beside an operator may be taken as any type that its value allows. The one is chosen that gives what is expected; if nothing is, the most telling: with `n : Natural`, `n + 1` is a `Positive`, or a `Natural` where one is wanted, and `n - 1` is an `Int`. A number takes a sign type only if one is expected, or the other side has one (for `/` and `%`, the left side): `i % 10` of an `Int` `i` is an `Int`, and a `Natural` where that is wanted.

**A call of calls is typed as one call.** `(f a) x`, which `x |> f a` is, has the types that `f a x` has: what is wanted of the whole is known before `a` is read, so `int.natural n |> option.or_else 0` is a `Natural` where `option.or_else 0 (int.natural n)` is one. A constructor is the same: `x |> Pair 0` is typed as `Pair 0 x`. It changes only the types: the code still runs as written, `f a` before `x`.

**What the checker knows.** It reads an expression left to right, and a type it has not found yet it takes to be `Int`, or `NonZero` for a divisor. The one exception is a lambda that is an argument, in brackets or not: it is checked after the other arguments of its call, so in `list.map (\x -> x * 2) sizes` with `sizes : [Positive]`, `x` is a `Positive`. This takes in the whole of a call that is made of calls, as `sizes |> list.map (\x -> x * 2)` and `(list.map (\x -> x * 2)) sizes` are; a constructor's values too; and among several lambdas they keep their order. It changes only what is checked first, not what is run first. So a mistake in another argument is reported before one in a lambda, and a number written as an argument no longer learns its type from a lambda: in `list.fold (\n x -> int.as_natural x + n) 0 xs` the `0` is an `Int` unless the whole call is expected to be a `Natural`. A lambda that is only part of an argument, as in `[\x -> x]` or a record's field, and one that is itself the function, as in `p |> (\x -> x)`, is checked where it stands. A number on the left of a comparison is read after the right side. Elsewhere it is not: `[p, 0]` is a `[Positive]`, but `[0, p]` is an error.

**One less.** `name + 1` and `_ + 1` are patterns that match a `Natural` above 0, and bind what is one less, a `Natural`. So two arms cover every `Natural`:

```
match n
	0 => acc
	before + 1 => count before (acc + 1)
```

- The value matched must be known to be a `Natural`: on an `Int`, a `Positive`, a `NonZero` or a type not yet found it is an error.
- Only a name or `_`, and only the number `1`. As the `+` is an operator it has a space on each side.
- It goes where other patterns go: in tuples, lists and constructors, among alternatives, and `_ + 1` after `is` (in a condition, `name + 1` too). Like a constructor with values it takes brackets before `as` (`(m + 1) as n`) and as a constructor's value (`Some (m + 1)`).
- Coverage counts it as every number above 0, so after `0` and `_ + 1` nothing is left, and a `1` after `_ + 1` is never reached.

**Comparisons, patterns and keys.** `==`, `<` and the like take two of one type, never an `Int` and a sign type. A comparison with a number, written on either side or as a `const`, is an error where the sign type of the other side settles its answer: `x > 0`, `x >= 1` and `x > -5` are always `True` for a `Positive` `x`, `n < 0` always `False` for a `Natural`, and `z != 0` always `True` for a `NonZero`. Any other is allowed, also with a number that is no value of the type, as `z > 0` is. Only the type is looked at, not what is known of the value. A number in a pattern, also after `is`, must be a value of the type, since else it never matches. All three can be ordered and be map keys.

**Conversions** are written out (`int`):

```
non_zero    : Int -> Option NonZero
natural     : Int -> Option Natural
positive    : Int -> Option Positive
value       : NonZero, Natural or Positive -> Int
as_natural  : Positive -> Natural
as_non_zero : Positive -> NonZero
```

`list.length` and `str.length` are still `Int`s.

**Why:** dividing gave a `Result` that nearly every use had to take apart, even where the divisor could not be zero. The type of the divisor now says so, once.

### Constants

```
const size = 100
pub const lowest = -5
```

`const name = number` names a number. **Each use is as if the number were written there**: it has whatever type is expected there if its value allows, so one constant may be a `Positive` in one place and an `Int` in another, and `a / size` needs no conversion. `a / nothing`, where `const nothing = 0`, is an error like `a / 0`.

- It is a declaration, with no signature. There are no local constants.
- What follows `=` is one integer literal, negative or not: no other kind of literal, no brackets, no name and no calculation.
- The rules of a definition apply: no shadowing, an unused one is an error, `pub` makes it usable from other files, as `file.name`.
- A name in a pattern always binds, so a constant cannot be matched by its name.
- `const` is a keyword.

## 6. Control

```
if x < 0 then "negative" else "positive"

if x < 0 then
	"negative"
else if x == 0 then
	"zero"
else
	"positive"

match (word, rest)
	([], _) => done
	(_, c :: more) if is_letter c => keep c more
	(_, _) => done
```

- `match` patterns: `_`, `~`, a name, a number, a string, a tuple, a list `[]`, `[a, b]` or `h :: t`, a constructor, a record `Point { x, y = 0 }` (fields may be left out), `name + 1` or `_ + 1` on a `Natural` (Sign types), and `p | q | …`, which matches if any alternative does. Every name bound by one alternative must be bound by all of them, with the same type: `Shape.Square s | Shape.Circle s` is allowed, `Shape.Rect w h | Shape.Circle w` is not, since `h` is missing from the second.
- The alternatives of an arm's pattern may be split over lines, each new line starting with `|`:

```
match c
	894 | 903
	| 1548 | 1563
	| 2404 if strict => Kind.Separator
	_ => Kind.Letter
```

  Such a line is indented exactly as the arm's first line is, and follows it with only blank lines and comments between. The guard and the `=>` come after the last alternative, on its line, and the body follows the `=>` as in any arm. A `|` that ends a line does not continue it, and a line starting with `|` anywhere else is an error (except in a `type` declaration). Inside brackets, such as `Some (1 | 2)`, line breaks already mean nothing.
- Three patterns match on the front of a `Str`, beside the whole string `"ab"`:

```
match s
	"" => done
	"--" .. comment => skip comment
	'(' :. rest => open rest
	c :. rest if is_letter c => name c rest
	_ :. rest => other rest
```

  - `c :. rest` matches a `Str` that is not `""`: `c` is its first code point, an `Int`, and `rest` the `Str` after it. The head may be any pattern of an `Int`, such as `'(' | '['`, and after `:.` comes any `Str` pattern, so `'a' :. 'b' :. rest` and `c :. ""` work. A head that asks for a number that is no code point, such as `-1`, is an error.
  - `:.` is a `Str`'s and `::` a list's, and so are `[]` and `[a, b]`. Either of the two on the other is an error that names the right one. `:.` also says that what it matches is a `Str` where nothing else does yet.
  - `"ab" .. rest` matches a `Str` that begins so, and `rest` is what follows. Only a name or `_` may follow `..`, and only a string that is not `""` may come before it: a name before the string, and matching an end, are not patterns. Like `:.`, it needs brackets as a constructor's value and before `as`.
  - For covering and reachability a `Str` is the list of its code points, and `"ab"` is `'a' :. 'b' :. ""`. So `""` and `c :. rest` cover every `Str`, and `"->" .. _` after `"-" .. _` is never reached.
- `pattern as name` binds what the pattern matched, whole, as well as what the pattern binds. It goes wherever a pattern does: in arms, `let`s, parameters and the parts of another pattern. To keep it plain what the name is for, `as` may only follow a pattern that needs no brackets as a constructor's value (a name, `_`, `~`, a number, a string, a constructor without values, a record, a list in `[…]`, or anything in brackets), and no `::`, `:.` or `|` may follow its name:

```
match xs
	(x :: _) as whole => ...
	(Some y) as found => ...
	(1 | 2) as small => ...
```

  `x :: rest as y`, `Some y as z`, `1 | 2 as n` and `a as b as c` are errors, which say what to write, as `(x :: rest) as y`. A parameter takes brackets round the whole: `f ((a, b) as pair) = …`. A name after `as` covers what its pattern covers.
- An arm is `pattern => body`, the body on the same line or a block below. `->` is only for function types and lambdas.
- An arm may have a guard, `if condition`. A guarded arm does not count towards covering.
- A `?` is not allowed in a guard, nor in a condition under a pattern (below). The condition of an `if` may have one.
- Arms must cover every value, and each must be reachable. So must every alternative of an or-pattern, wherever the or-pattern is: in an arm, nested in another pattern, in a `let`, a parameter or after `is`. An alternative is reachable when some value that no arm above (without a guard) and no earlier alternative matches gets to it, so in `_ | 1` the `1` is an error.
- `cond` is gone: it is `else if`.
- `e?` gives the value of `Ok`, or returns the `Err` from the enclosing definition. It also works on `Option`. Inside a lambda it leaves the **lambda**, not the definition around it.
- `?` applies to the whole call before it: `parse text ?` and `parse text?` are both `(parse text)?`, and `list.sum xs?` is `(list.sum xs)?`. To apply it to an argument, put the `?` inside brackets with what it applies to: `add (parse a ?) 1`. `add (parse a)? 1` applies `?` to `add (parse a)`. An operator ends the call, so `a + f b?` is `a + (f b)?`, and in `x |> f?` it applies to `f` alone: write `(x |> f)?`.

**Why:** the word counter nested three `match`es for what is one guard, and the compiler had about 180 comparisons that literal patterns only partly replaced.

### Conditions under one pattern

Arms of a `match` that share a pattern write it once, with their conditions below it:

```
match lines
	[] => list.reverse done
	line :: rest
		if blank line => blocks rest done
		if fence line is Some lang => fenced lang rest done
		if heading line is Some (n, title) => blocks rest (Block.Heading n title :: done)
		else => paragraph line rest done
```

- A pattern with no `=>` is followed by lines indented by one more tab: `if condition => body` lines, then at most one `else => body`. A body is on the same line, or a block below.
- The conditions are tried from the top. With `else`, the group takes every value its pattern matches.
- Without `else`, a value that meets no condition goes on to the arms that follow, as after a guard. Such a group counts for nothing in the coverage of the `match`, and needs at least two conditions: one alone is a guard, `pattern if condition => body`.
- The names the pattern binds are seen by every line of the group.
- **It is the only way to write it:** two neighbouring arms with the same pattern, the first with a guard, are an error that says to group them, and so is an arm with the pattern of a group without `else` straight above it: it belongs in that group, as `else` or as more `if` lines. A single guard is written as before, `x :: rest if x > 0 => body`.
- Patterns are the same when they have the same **shape**, whatever they call things: a name is like `_`, and `p as name` like `p`. So `x :: rest if x > 0` above `_ :: rest` is to be one group, `x :: rest`, whose lines all use those names, and `n if n > 0 => 1` above `_ => 0` is `n` with `if n > 0 => 1` and `else => 0`.

**Why:** trying one thing after another nested a `match` for each, and arms that shared a pattern repeated it.

### Alternatives that differ in one part

Two alternatives of an or-pattern that are beside one another and differ in only one part are written as one pattern, with the alternatives in that part:

```
' ' :: rest | '\t' :: rest         ; error: write (' ' | '\t') :: rest
Some 1 | Some 2                   ; error: write Some (1 | 2)
(True, x) | (False, x)            ; error: write (True | False, x)
```

- It applies to neighbours only, so that writing what the error says tries the alternatives in the same order. `(1, 2) | (3, 4) | (1, 5)` stays as it is.
- It applies to every kind of pattern that has parts. Alternatives in brackets among others count as of the one or-pattern.
- The error says what to write, which is the simplest pattern: where one side of the differing part is `_`, or a field left out, and neither side binds a name, that part is `_`, and a field of a record that is `_` is left out. So `R { x = 1, y = 2 } | R { x = 1 }` is to be written `R { x = 1 }`, and `(1, 0) | (_, 0)` as `(_, 0)`.
- Alternatives that differ in two or more parts, as `(1, 2) | (3, 4)`, stay as they are: merged, they would match more.

**Why:** there were two ways to write the same pattern, and the longer one repeated all but one part.

### An `if` without `else`

A line of a block may be an `if` with no `else`, to update state or to leave early only when something holds:

```
if world.player.hunger > 12 then
	creatures.hurt 1 @world
	w.say "You are starving." @world
if map.has found.names name then
	env.errAt ctx pos (name .. " is declared twice") ?
```

The first means

```
let world =
	if world.player.hunger > 12 then
		let world = creatures.hurt 1 world
		let world = w.say "You are starving." world
		world
	else
		world
```

which could not be written by hand, as it binds a name again.

- The names bound again after the `if` are those that its body marks and that were bound before it. With several, all are.
- The body is on the lines below `then`, indented by one tab. Its lines are `let`s, marked calls, checks and further `if`s without `else`. It has no value, so it does not end in one, and at least one line has a mark or a check.
- A `?` in it returns from the function, as anywhere else.
- It is not the last line of its block, which is the block's value.
- A mark is allowed in it where the `if`'s own line could have one. A body with only checks may stand wherever a check may.
- An `if` with an `else` is as before, and has a value. So an `else if` chain still ends in an `else`.

**Why:** a step taken only sometimes needed its own function, or the rest of the body indented under an `else`.

## 7. Tests

```
test reverse [1, 2, 3] == [3, 2, 1]
test io.run ["a b a"] (main "") == ["2\ta\n1\tb\n"]
test sort_by (\a b -> a < b) [2, 1] == [1, 2]
```

A test is any expression of type `Bool`, type checked, in the scope of its file, private names included.

A test may take 10 seconds, and `p11 -timeout` changes that. One that runs out of time fails with a message that says so. The number of steps is not limited. So whether a test passes can depend on the machine it runs on and on what else that machine is doing.

**A comparison that is False is told with its two sides.** Where a test's value is that of a comparison (`==`, `!=`, `<`, `<=`, `>`, `>=` or a chain), or of comparisons joined by `and`, after any `let`s and in the branches of `if` and `match`, the failure gives what each side of the failed one was, written as source writes values, but on one line, records too, a property's too. Of a chain it is the two sides of the comparison of it that failed. A value of another file is written whether or not that file lets others build it, a map as `{key: value}`, which source cannot write, and a long value is cut, with where the two first differ. Each side is still computed once, in the order it is otherwise. Nothing more is told of `or`, `not`, `is` or a function's result.

`p11 file.l3` runs the tests of every file of the program, the given one and those it uses however indirectly, but not the standard library's. A failure says which file it is in. The files used come first.

**Results are kept.** A test is pure, and a property's values come from a fixed seed, so what a file's tests give depends only on the compiler and on the text of the file and of those it uses. `p11` keeps it under those: a change to any of them runs the file's tests again, and a change to a file that only uses it, or to one it has nothing to do with, does not. What the clock or the host's own limit stopped (a timeout, `host_limit`) depends on the machine, and is not kept; nor is a property's failure whose shrinking the clock ended. `-nocache` keeps and reads nothing.

**Why:** tests could only call the file's value on an input, so `map` and `filter` could not be tested where they were.

### Properties

A test may declare variables with their types. The runner makes up their values:

```
test for xs : [Int]
	list.reverse (list.reverse xs) == xs

test for xs : [Int], n : Int
	list.take n xs ++ list.drop n xs == xs
```

- The body is a block on the lines below the variables, never on their line. It is a `Bool` that must be `True` for every choice of values.
- It is run 100 times. Values favour the awkward ones: `0`, `-1`, `[]`, `""` and repeats.
- The random seed is fixed, so a run gives the same result every time.
- A failure is **shrunk**, and the simplest failing values found are reported: `failed for xs = [0], n = -1`.
- The time limit is the whole property's: its runs and the shrinking of a failure share it. Shrinking takes at most 2,000 runs, and stops when the time is over, so a simpler failure may be left unfound. A run that the clock stops is not shrunk.
- To skip values a property is not about, write `if n < 0 then True else …`.
- A type here may not hold a function or a type variable.
- A value of a sign type, here or inside another, is always one of the type, also as it is shrunk: the simplest are `1` for `NonZero` and `Positive` and `0` for `Natural`. When run it is the same as an `Int`.
- A record or constructor is made up field by field, which can produce values that the file's own functions never would. Where a type has rules, make its values through those functions: `for xs : [Int]`, then fold `counter.add` over them.

This is built after the core language: only the test runner is affected.

## 8. An example

The word counter's counting, without its table of characters:

```
use char
use list
use map
use option
use str

add : [Int] -> Map Str Int -> Map Str Int
add word counts =
	match word
		[] => counts
		_ =>
			let w = word |> list.reverse |> str.of |> option.or_else ""
			map.put counts w (1 + option.or_else 0 (map.get counts w))

scan : [Int] -> [Int] -> Map Str Int -> Map Str Int
scan text word counts =
	match (word, text)
		(_, []) => add word counts
		(_, c :: rest) if char.kind c == char.Kind.Letter => scan rest (char.lower c :: word) counts
		(_ :: _, c :: rest) if char.kind c == char.Kind.Joiner => scan rest (c :: word) counts
		(_ :: _, '\'' :: next :: rest) if char.kind next == char.Kind.Letter =>
			scan (next :: rest) ('\'' :: word) counts
		(_, _ :: rest) => scan rest [] (add word counts)

pub count : Str -> [(Str, Int)]
count text = map.entries (scan (str.chars text) [] map.empty)
```

## 9. The standard library

A first list. These files are used like any other (`use list`).

```
; list
length   : [a] -> Int
reverse  : [a] -> [a]
map      : (a -> b) -> [a] -> [b]
filter   : (a -> Bool) -> [a] -> [a]
; what the function gives Some of
filter_map : (a -> Option b) -> [a] -> [b]
; all that the function gives, or its first Err, where it stops
try_map  : (a -> Result b e) -> [a] -> Result [b] e
; from the first up to the second, which is left out; [] if it is not above the first
range    : Int -> Int -> [Int]
fold     : (b -> a -> b) -> b -> [a] -> b
; as fold, until the first Err
try_fold : (b -> a -> Result b e) -> b -> [a] -> Result b e
sum      : [Int] -> Int
contains : Eq a. a -> [a] -> Bool
; whether the function is True of any; stops at the first
any      : (a -> Bool) -> [a] -> Bool
; the first the function is True of
find     : (a -> Bool) -> [a] -> Option a
take     : Int -> [a] -> [a]
drop     : Int -> [a] -> [a]
nth      : Int -> [a] -> Option a
sort     : Ord a. [a] -> [a]
; stable; "goes before"
sort_by  : (a -> a -> Bool) -> [a] -> [a]

; str
chars     : Str -> [Int]
of        : [Int] -> Option Str
length    : Str -> Int
join      : Str -> [Str] -> Str
; the text before and after the first match of the first argument
find      : Str -> Str -> Option (Str, Str)
; the text between the matches of the first argument, from the first on; "" splits nowhere
split     : Str -> Str -> [Str]
; what follows the first argument, when the second starts with it
strip_prefix : Str -> Str -> Option Str
; the longest start whose code points the function is True of, and the rest
span      : (Int -> Bool) -> Str -> (Str, Str)
; what comes before the longest such end, and that end
span_end  : (Int -> Bool) -> Str -> (Str, Str)
lines     : Str -> [Str]
show_int  : Int -> Str
; Err "not a number"
parse_int : Str -> Result Int Str

; io (section 1)
; Step: Done | Fail Str | Write Str Step | Read (Option Str -> Step) | ReadAll (Str -> Step)
; reads all of the input and writes what the function makes of it
filter     : (Str -> Str) -> Step
; the same; an Err is written to the standard error, and the program fails
try_filter : (Str -> Result Str Str) -> Step
; acts out a Step on these lines of input, and gives what it writes
run        : [Str] -> Step -> [Str]

; map
empty   : Map k v
get     : Key k. Map k v -> k -> Option v
put     : Key k. Map k v -> k -> v -> Map k v
; the map without the key; the same map if it has no value for it
remove  : Key k. Map k v -> k -> Map k v
; whether there is a value for the key
has     : Key k. Map k v -> k -> Bool
; in key order (below)
entries : Map k v -> [(k, v)]

; option
; the value, or the first argument
or_else : a -> Option a -> a
map   : (a -> b) -> Option a -> Option b
ok_or : e -> Option a -> Result a e

; result
map     : (a -> b) -> Result a e -> Result b e
map_err : (e -> f) -> Result a e -> Result a f

; int
min : Int -> Int -> Int
max : Int -> Int -> Int
abs : Int -> Int
; sign types (section 5)
non_zero    : Int -> Option NonZero
natural     : Int -> Option Natural
positive    : Int -> Option Positive
value       : NonZero, Natural or Positive -> Int
as_natural  : Positive -> Natural
as_non_zero : Positive -> NonZero
```

`io.run lines step` is for tests. Its result has one item for each `Write`, in order. `Read` takes the next of the lines, and gives `None` when none is left. `ReadAll` gives the lines that are left, each with a newline after it, and leaves none. `Done` ends the run. `Fail text` ends it too, and adds a last item, `"fail: "` and the text; a `Write` of such a text looks the same.

Each of `find`, `split`, `strip_prefix`, `span` and `span_end` takes time in proportion to the length of what it is given. `find ""` finds `""` at the start. To trim the end of a line:

```
let (body, _) = str.span_end (\c -> c == ' ') line
```

**Key order.** `map.entries` gives a map's entries in increasing order of the keys, whatever order they were put in:

- `Int`s by value.
- `Str`s and lists item by item, a shorter one before a longer one that starts with it.
- Tuples item by item, and records field by field, in the order the type declares the fields.
- Values of a choice of constructors by the order the constructors are declared in, then value by value. So `False` comes before `True`, `Some` before `None`, and `Ok` before `Err`.

This orders keys only: `<` and `sort` still take only `Int`s and `Str`s.

## 10. Left out on purpose

Type classes beyond `Ord`, `Eq` and `Key`, user-defined operators, mutation, effects, exceptions, macros, and a separate character type.

### Planned, not decided: integer range patterns

Patterns for a range of integers are planned. Nothing is decided, and none is implemented. The proposed syntax is `a ..= b`, which includes `b`, and `a ..< b`, which does not; `..` alone is never a range.

```
match n
	0 ..< 10 => "digit"
	10 ..= 99 => "two digits"
	_ => "other"
```

Open: how overlapping and unreachable ranges are checked, as arms and or-patterns are now. An empty range would be an error, and since `Int` has no bounds `_` would still be needed.

## 11. Getting there

How L3 was first built, in Prototype 10.

1. Agree this document.
2. Write the parser and checker for L3 in L2, next to the L2 compiler, sharing its desugarer's output and lift.
3. Port the library, the JSON printer and the word counter, and compare run time.
4. Rewrite the compiler in L3, and remove L2.

Of step 4, the compiler is written in L3, lift included, and the one written in L2 is removed. L2 itself, its compiler and its lift remain.
