# The layout of L3

There is one way to write each L3 file. `p11 -fmt` writes a file that way, and `go test` fails while a file of the compiler, the library or the programs is not written so. It is no compile error.

From `../fast/`:

    go run ./cmd/p11 -fmt ../l3/programs/words.l3        # rewrites the files
    go run ./cmd/p11 -fmt-check ../l3/programs/*.l3      # names those it would change, and fails if there are any

The formatter is written in L3 (`compiler/format.l3` and `compiler/format/`), and is in the seed beside the compiler's stages. It reads the compiler's tokens and needs only that the file parses. `../fast/format.go` does not trust it: what it writes is parsed and compared with what it was given, positions and uses' order aside, and the comments with the comments. A file that fails this is not written.

## What is kept of the source

- The words, each as it is written: names, numbers, characters, strings, the text of backtick strings, puns (`x` and `x = x` are left as they are).
- The comments.
- Whether the writer broke something over lines. There is no limit to a line's length, and no line is ever broken or joined for its length.

Everything else is decided.

## One line or broken

What may be broken: a list, a tuple, a call, operands joined by operators, an `if` inside an expression, a lambda, the body of a definition, `let`, arm or test, a `type` of constructors, and the alternatives of a pattern. Each is on one line, or broken, as the writer had it: **it is broken when a line break or a comment comes between its parts**, or when a part of it is broken. So what holds something broken is broken.

Brackets that are taken away do not count, nor do line breaks in types or patterns, which are joined (but for lists, tuples and alternatives).

| Broken | Is written |
| --- | --- |
| list, tuple | `[`, an item to a line, each with `,`, and `]` on a line of its own |
| record with fields, update | always so; a record pattern never |
| call | in brackets, the function on the line of the `(`, **one argument to a line**, `)` on a line of its own |
| operators of one level | a line before **each** operator of that level, one tab further in |
| `if` | `if c then`, each branch below, `else if` and `else` on lines of their own |
| lambda | `\x ->`, and the body below |
| alternatives | each on a line starting with `\|`: as its first line in an arm, one tab further in elsewhere, and then the whole `is` is in brackets |
| `type` of constructors | each on a line starting with `\|` |

- Brackets that close are written together, as the language requires (`})`).
- An `if` on a line of a block, as the body of a definition, arm or test, or as a branch of a broken `if`, is broken, even if it was written on one line. As a `let`'s value, a lambda's body, an argument or an item, a one-line `if` stays.
- A type is written on one line, but for a record's declaration (broken, unless `{}`) and one of constructors. On one line a `type` of constructors has no leading `|`.
- A backtick string and a record pattern are on one line.

### After `=`, `=>` and `->`

- On one line, the body is on that line or below it, as the writer had it.
- Broken, it starts on that line when it **starts and ends with brackets** (a list, tuple, record, update, or a call or anything else in brackets) or is a lambda. Otherwise it is below: a block, `match`, `if`, or operators.
- Where a comment comes after the `=`, the body is below.
- A record field's value is on the line of its `=` unless it is broken and does not hug it.

## Brackets

Every bracket the source has is dropped, and brackets are put where the program needs them to mean the same. So `f (g x) (1)` is `f (g x) 1`, `a + (b * c)` is `a + b * c` and `Some (P {…})` is `Some P {…}`. They stay where taking them away would change the syntax tree: `(f a) b`, which is not the same tree as `f a b`, `(a + b) * c`, `a - (b - c)`, `-(5)`, `(not x) is True`, and an update after a constructor with no braces, `Ok { p with … }`. A broken call has its brackets wherever it is.

A `?` is written against a name or a bracket, `x?` and `(…)?`, and after a space where it follows a call, `f x ?`.

## Lines

- Indentation is tabs, one more than the line a thing starts on. A `match`'s arms are one tab in from it.
- One space on both sides of a binary operator, `=`, `=>`, `->`, `:` and `|`; after `,`; inside `{ }` of a record pattern and an update. None inside `( )` and `[ ]`, around `.`, after `-` that negates, or after `\`.
- No line ends in space, and the file ends in one newline.

## Declarations

- `use` lines come first, sorted by what follows `use`, with no lines between them. Definitions are never moved.
- One empty line stands between declarations, and none inside one; a signature is directly above its definition.
- Tests that are each one line and have no comment stand together with no empty line.

## Comments

- Where the author left an empty line between the comments at the top of a file (its header) and what follows, a `use` or a definition, exactly one is kept, and the header stays above everything. With no empty line there is none: the comment belongs to what follows. The header is all the comments above the first line of code, so where a comment follows the empty line, or is moved up to there (from a `use` by sorting, or from inside a type), there is none either.
- Empty lines between comments are removed, in a header too. A bare `;` parts paragraphs.
- A comment is on a line of its own: `;`, one space, and the text, as it was but for the space round it. It is not rewrapped.
- It goes above the first line that holds something written after it, indented as that line is; above a closing bracket, one tab further in.
- Comments above a `use` move with it, but those of a header and those above the first `use` of a file, which stay at the top. Comments after the last declaration stay at the end, after an empty line.
- A comment in a place where no line can be broken, as inside a type, is moved up above the line.
