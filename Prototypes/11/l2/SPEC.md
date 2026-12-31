# L2

The language of Prototype 9, as its compiler (`programs/boot/`) implements it. The machine it compiles to is `../SPEC.md`; `p9`, which runs it, is `../fast/README.md`.

L2 is pure, strict and statically typed, with inferred types. A program is a file whose value is a function of its input.

## 1. A program file

A `.l2` file is UTF-8, in four sections separated by three lines holding only `---`:

```
A description, which is not read.
---
show = lib/show_int.l2
---
fn n
	(show (+ n 1))
---
1 => "2" fuel 1000
```

1. A header of free text.
2. Imports, one `name = path` to a line (section 10).
3. The program: type declarations, then one expression, the file's value.
4. Tests (section 11).

## 2. Tokens

- **Integers**: digits, with an immediately preceding `-` for a negative one. `- 5` is the name `-` applied to 5. A literal is between -(2^53 - 1) and 2^53 - 1; computed integers have no limit. A token that starts like a number must be one (`1-2` is an error).
- **Strings**: `"…"`, on one line, with the escapes `\"`, `\\`, `\n`, `\t`, `\r` and `\0`. There are no character literals. A printed `Str` escapes exactly these, and writes every other character as it is, so it reads back.
- **Names**: a run of characters other than whitespace and `( ) [ ] { } ⟨ ⟩ " ; : , ? .`, not including `->`. A `let`, a block binding, a parameter and a record field take the same names (`a-b` is one).
- **Comments**: `;` to the end of the line.
- A `.` stands only between spaces, and is an error wherever an expression or a type is read.

A name that starts with `A` to `Z` is a type or a constructor; it cannot be bound.

Keywords, which cannot be bound: `fn let letrec if match cond with type`. `_` and `~` cannot be bound either. In the layout, a line starting with `else` or `elseif` belongs to an `if`.

The primitives `+ - * / % < = @ head tail fst snd fix` cannot be bound. The other built-in names, `cons chars str mapEmpty mapGet mapPut mapEntries`, can be shadowed.

## 3. Layout

Indentation shows structure. It is made of tabs; a line indented with spaces is an error. Blank lines and comment lines do not count.

The lines indented below a line belong to it. A sequence of lines at one level is a **block**: any number of `let`s, `if`s and block `let`s, each using the lines after it, ending in one expression.

```
fn src
	let cs = (chars src)
	if (= cs ~)
		0
	else
		(count cs 0)
```

**Brackets are for one line.** `(…)`, `⟨…⟩` and `[…]` hold what fits on their line. Indentation is not read inside them.

| Form | Written |
| --- | --- |
| function | `fn x` or `fn (a b)`, the body in the block below |
| application | `f` or `f a`, then more arguments below, one to a line |
| let | `let x = e`, the rest of the block being its body |
| let with a block value | `let x =`, the value in the block below; the body follows at the `let`'s level |
| if | `if c`, the then-branch below; any `elseif c` lines; `else`; each at one level with its branch below |
| match | `match e`, one arm to a line below |
| arm | `pattern -> expr`, or `pattern ->` with a block below |
| cond | `cond`, one clause `test -> expr` or `test ->` to a line below |
| block let, letrec | `let` or `letrec` alone, the bindings below; the body follows at the same level as the `let` |
| record value | `Con`, one `field = value` to a line below |
| record update | `with e`, one `field = value` to a line below |

A field or binding may have a block value (`name =`). A `match`, `cond`, `with`, `let` or `if` with lines below it cannot be an argument line of an application: bind it with `let` first. A `fn` can.

```
let fact = fix
	fn self
		fn n
			(if (= n 0) 1 (* n (self (- n 1))))
(fact 5)
```

On one line, `(if c t e)` is written with all three parts. A function cannot be written on one line: there is no `(fn x x)`.

## 4. Expressions

```
expr ::= atom atom*            application, curried: f a b is (f a) b
       | app ?                 early return (section 8)
       | fn params block
       | let target = expr … | letrec name = expr …
       | if atom atom atom     nonzero is true
       | match expr arms | cond clauses
       | with atom fields
atom ::= Int | Str | name | ~ | [atom*] | ⟨atom atom atom*⟩ | (expr) | record
```

- `⟨a b⟩` is a pair; `⟨a b c⟩` is `⟨a ⟨b c⟩⟩`.
- `[a b c]` is a list, and `~` the empty one. A part that is a call needs parentheses: `[1 (f 2)]`.
- Arguments are evaluated before the call. A `let` in a function body evaluates its value even when unused.
- A **top-level** binding, before the file's value, is computed only when something uses it, and then once.
- Names are lexically scoped and may be shadowed. A function of no parameters does not exist. A function applied to fewer arguments than it has parameters gives a function.

### let, letrec and blocks

`let x = e` is not recursive. `letrec f = fn …` binds `f` within its own value, which must be a `fn`.

```
letrec
	even = fn n
		(if (= n 0) 1 (odd (- n 1)))
	odd = fn n
		(if (= n 0) 0 (even (- n 1)))
(even 10)
```

A `let` block binds in order, each seeing those before; a `letrec` block binds all at once, and each value is a `fn`. A call in tail position uses no stack.

`let` also takes a pattern that every value of the type matches, such as `let ⟨value rest⟩ = e`, in a block too. Its names are not generalized (section 7). `letrec` binds names only.

### cond

The first clause whose test is nonzero gives the value. The last clause is `_ -> …`, and is required.

## 5. Values

| Kind (`@`) | Value |
| ---: | --- |
| 0 | integer |
| 1 | `~` |
| 2 | pair, and so a non-empty list |
| 3 | function |
| 5 | constructor, and so a `Str` |
| 7 | map |

### Primitives

| Name | Type | Notes |
| --- | --- | --- |
| `+ - *` | `Int -> Int -> Int` | |
| `/ %` | `Int -> Int -> Result Int Str` | rounds down, so the remainder has the divisor's sign; `Err "division by zero"`, `Err "remainder by zero"` |
| `<` | `a -> a -> Int`, `a` being `Int` or `Str` | 1 or 0 (below) |
| `=` | `a -> a -> Int` | deep equality, 1 or 0; reaching a function is a run-time error |
| `@` | `a -> Int` | the kind |
| `head` | `[a] -> Result a Str` | `Err "head of an empty list"` |
| `tail` | `[a] -> Result [a] Str` | `Err "tail of an empty list"` |
| `cons` | `a -> [a] -> [a]` | |
| `fst snd` | `⟨a b⟩ -> a`, `-> b` | |
| `chars` | `Str -> [Int]` | the code points |
| `str` | `[Int] -> Str` | the numbers are not checked to be code points |
| `fix` | `(a -> a) -> a` | the fixed point |
| `mapEmpty` | `Map k v` | |
| `mapGet` | `Map k v -> k -> v -> v` | the value at a key, or the third argument |
| `mapPut` | `Map k v -> k -> v -> Map k v` | a new map |
| `mapEntries` | `Map k v -> [⟨k v⟩]` | the pairs (key . value), in key order |

An infix form does not exist.

### Order

`<` takes two `Int`s or two `Str`s. `Str`s are ordered by their code points, the first that differs deciding, and a `Str` comes before any longer one that starts with it. There is no locale, case folding or normalization: `"Z"` comes before `"a"`, and `"z"` before `"é"`. `lib/compare.l2` gives -1, 0 or 1.

### Str

A string literal is a `Str`, a type distinct from `[Int]`. `=` and map keys work on it; other work goes through `chars` and `str`. The library (`programs/lib/`) has `concat`, `join`, `split`, `lines`, `str_length`, `show_int` and `parse_int`.

### Maps

A key is any value holding no function and no map; otherwise the run ends with an error. Two maps are equal when their keys and values are, however they were built.

`mapEntries` lists keys in increasing order: `Int` keys and `Str` keys as `<` orders them. Other keys are ordered as `../SPEC.md` section 4 says (a pair by its first part, then its second; a list item by item, a prefix first; constructors by their place in the declaration, then their value).

## 6. Types

```
type ::= Int | Str | a | type -> type | ⟨type type type*⟩ | [type]
       | Result type type | Map type type | Name type* | (type)
```

Declarations come first in the program, before any `let`:

```
type Shape =
	| Dot
	| Circle Int
	| Rect ⟨Int Int⟩

type Box a = Box a

type Point = Point
	x: Int
	y: Int
```

A constructor carries one value or none. A declaration's type variables are lowercase and must be its parameters. `Ok` and `Err`, of the built-in `Result a e`, are declared already. A type or constructor name is declared once; `Int`, `Str`, `Result` and `Map` are taken.

A constructor with a value is a function (`(map Ok xs)`); one without is a value.

### Records

A constructor may have named fields instead of a value, one to a line. The type may be that one constructor, as `Point` above, or one of several:

```
type S =
	| Empty
	| Node
		left: S
		right: S
```

Each field name is also a function reading it, `(x p)`, so a field name is declared once among all records in sight. A value names every field once, in any order. `with p` then fields gives a copy with those changed; the fields' types stay the same, and the constructor is the one that has the first field named.

A field function and `with` work only on the fields of a type with one constructor. A value of a type with several may be any of them, so using one of their fields this way is a check error, and the value is taken apart with `match`.

```
let p = Point
	x = 1
	y = 2
let q = with p
	y = 3
(+ (x q) (y q))
```

## 7. Inference

Hindley–Milner: `let` and `letrec` bindings are generalized, parameters and pattern bindings are not. A `letrec` is monomorphic within its own group. There are no annotations.

There are no type classes, with one built-in exception. A type variable that `<` is used on is **ordered**: it stands for `Int` or `Str` and nothing else, and giving it another type is the error `< compares Ints or Strs, not T`. Being ordered is part of a generalized type, within a file and across imports, so `let less = fn (a b) (< a b)` works on both, and each use picks one. As always, a parameter is not generalized: a function passed `<` can use it at one type only. Which comparison runs is decided by the values, so a generic function needs no second copy.

In the program that is run, an ordered variable left in the input's type becomes `Int`: `fn p (< (fst p) (snd p))` takes `⟨Int Int⟩`, and refuses two `Str`s with `expected ⟨Int Int⟩`. The input check could not say "both `Int` or both `Str`". To take `Str`s, use the input somewhere only a `Str` can go. An imported file is not affected.

The value of the program that is run must be a function, and its input type one that can be checked (section 9). An error is reported as `stage: line L, column C: message`; when the checker finds several, `p9` shows the first.

## 8. Results and `?`

`e?` evaluates `e`, which is a `Result`. `Ok v` gives `v`; `Err x` returns `Err x` from the enclosing function, which must therefore return a `Result` with the same error type.

`?` applies to the whole application before it: `parse s?` is `(parse s)?`. So `(+ 1 (head l)?)` applies `?` to the sum; write `(+ 1 (head l?))`, or bind it with `let`.

It may appear where it runs whenever its function does: in a `let` value, an argument, a list item, a pair part, an `if` condition, a `match` scrutinee, or the body. In an `if` branch, a `match` arm or a `let` body it is allowed when that `if`, `match` or `let` is itself the function's result. Elsewhere it is an error.

## 9. The input check

The program's input is checked against its inferred input type before it runs. A refused input is not run: the result is `Err` of a `Str` such as `"expected Int"`, and `p9` prints `the input is refused:` and the message.

The check is deep: through integers, strings, pairs, lists, constructors, records and maps, whose every key and value is checked. A type variable in the input type is a part the program does not look into, and is not checked; a map whose key and value types are both variables is only checked to be a map. A part of a refused input is not named: the message gives the whole input type.

A program is refused when it is compiled, with a check error, when its input type cannot be checked:

- it holds a function, at any depth: `the input cannot be checked: its type (Int -> Int) holds a function`. A function could only be checked to be a function, not to take and give what the program needs. This counts a function in a pair, list, map, constructor or record, but not in a parameter that no constructor uses.
- it has a type that holds ever larger instances of itself, such as `type T a = | L | N (T [a])`: `... holds ever larger types made with T`. The check would have no end. The rule is that a type is not met inside eight smaller instances of itself.

This is about the program that is run. A file that is imported may have any value, and a function it gives may take functions. A program that takes a function as part of its input, such as `lib/map.l2`, can be imported but not run.

Checking walks the whole input. A map costs about 35 steps for each key when keys and values are integers, and makes a list of its pairs while it does.

## 10. Imports

`name` is one a `let` could bind: `head`, a keyword or a capitalized name is refused. `name = path` compiles the file at `path`, under the root folder (not relative to the importing file), and binds its value to `name`. An imported value may be anything, not only a function, and is generalized like a `let`.

Every type a file declares is visible to its importers, and to theirs, with its constructors and fields; it is not imported by name. A file reached by two routes declares its types once. Two different files declaring the same type or constructor name are an error. A file that imports itself, directly or not, is an error.

## 11. Patterns

```
pattern ::= part | Name part | cons part part
part    ::= _ | name | Int | Str | ~ | Name | ⟨part part part*⟩ | Name {fields} | (pattern)
```

| Pattern | Matches |
| --- | --- |
| `_` | anything |
| `name` | anything, and binds it |
| `-3`, `"a"` | a value `=` calls equal |
| `~` | the empty list |
| `cons h t` | any other list |
| `⟨a b⟩`, `⟨a b c⟩` | a pair; more parts nest to the right |
| `Name` | the constructor, ignoring any value |
| `Name p` | the constructor, its value matching `p` |
| a record | the constructor, binding every field |

Patterns nest. A constructor with a value, or `cons`, needs parentheses as a part: `Some (Ok v)`, `cons a (cons b _)`. A name appears once in a pattern. There are no list patterns `[a b]`, ranges, guards or or-patterns.

A record pattern names every field, binding each to a name or `_`, and in the layout is a whole arm:

```
match p
	Point
		x = a
		y = _
	-> a
```

The first arm that matches is taken. The arms must cover every value (`match does not cover Circle, Rect`), so a match on `Int` or `Str` needs a catch-all, and every arm must be reachable.

## 12. Tests

A test is `input => output fuel n`. Input and output are expressions, with the file's types and imports in scope but not its bindings; they are not type checked. The input is still checked as in section 9.

A test starts in the first column, and the indented lines after it continue it. So a record, or any laid-out value, is written without parentheses:

```
Point
	x = 1
	y = 2 => 3 fuel 1000
```

In place of the output, `error` expects a run-time error and `out_of_fuel` a run that exhausts its fuel. `not_data` expects a run whose value holds a function, which no output can be written for. A refused input is a value, `Err "…"`, not an error. The text is split at the first ` => ` and then at the first ` fuel `.

A step is one form evaluated or one call; `fuel` bounds them (`../SPEC.md` section 5).

## 13. Run-time errors and limits

Errors that types do not prevent:

- `=` reaching a function;
- a map key holding a function or a map;
- a field function or `with` on another constructor of the type (section 6).

A run that nests calls or forms more than 400,000 deep ends with `host_limit`. Tail calls do not nest.
