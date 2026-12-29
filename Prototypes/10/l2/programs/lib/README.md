# The standard library, in L2

Each file here is an L2 program file (see `l2/SPEC.md`). Each one defines one function, and its tests run with the rest of the programs, with `l2 run file.l2` (see `Prototypes/8/fast/`). A program that uses a library function imports it by its path from the top of `l2/programs/`, such as `lib/sort.l2` importing `lib/insert.l2`.

This is the L2 counterpart of the L1 standard library it was ported from (in an earlier prototype's `programs/lib/`, in git history). The same functions are here, with the L2 conventions in place of the L1 ones.

## Conventions

- **One argument.** A function takes one input. Several values are passed as a pair, written `(a . b)`, so `gcd` takes `(a . b)` and `take` takes `(n . xs)`. A list is written `[a b c]`, a `Str` `"abc"` (`chars` gives its code points, `str` makes one of a list of them), and a pair is never a list, so `(1 . ~)` is a pair and `[1]` is a list.
- **Lists are taken apart with `match`**, with the patterns `~` and `cons h t`, so a function on a list gives a plain value. A `Result` is for what can fail: `nth` past the end, and `parse_int` on a `Str` that writes no number. `unwrap_or` turns a result into a plain value.
- **Lists end in `~`.** `~` is nil, and a list is built with `cons` or with the list literal.

## What is here

`map`, `filter` and `fold` take a function, which a program's input cannot hold (`../../SPEC.md` section 9), and `compare` takes two arguments, so they are used by importing them, and `higher_order.l2` holds their tests.

`<` compares two Ints or two Strs, so `max`, `min`, `insert` and `sort` work on either when imported. Run as the program, their input is Int (`../../SPEC.md` section 6).

| File | Input | Output |
|---|---|---|
| `length` | list | the number of items |
| `append` | `(xs . ys)` | xs followed by ys |
| `reverse` | list | the items in reverse |
| `sum` | list of integers | their sum |
| `max`, `min` | `(a . b)` | the larger, or the smaller |
| `abs` | integer | its absolute value |
| `gcd` | `(a . b)` | `Ok` of the greatest common divisor |
| `range` | n | the list 0 to n - 1 |
| `take` | `(n . xs)` | the first n items |
| `nth` | `(n . xs)` | `Ok` of the item, or `Err "index out of range"` |
| `contains` | `(x . xs)` | 1 if x is in xs, else 0 |
| `unwrap_or` | `(r . default)` | the `Ok` value, or the default |
| `insert` | `(x . xs)` | xs, sorted, with x inserted |
| `sort` | list | the sorted list (imports `insert`) |
| `map` | `(f . xs)` | the results of f on each item |
| `filter` | `(pred . xs)` | the items that pred accepts |
| `fold` | `(f . (init . xs))` | f applied from the left, starting from init |
| `compare` | `a`, then `b`: two Ints or two Strs | -1, 0 or 1 as a comes before, is or comes after b |
| `concat` | `(a . b)`, two Strs | the Str of a followed by b |
| `str_length` | Str | the number of its code points |
| `join` | `(separator . strs)` | the Strs with the separator between them, in linear time |
| `split` | `(code . s)` | the parts of s between each occurrence of the code point |
| `lines` | Str | its lines, without newlines |
| `show_int` | integer | it in decimal, as a Str |
| `parse_int` | Str | `Ok` of the number it writes in decimal, or `Err` |
| `triple` | integer | three times it (imported by `ninefold`) |
| `ninefold` | integer | nine times it (imports `triple`) |

## Not here

- **`equal`.** The L1 version compares any two data values, all the way down. In L2 that needs a type that covers every kind of value, and the checker has none. It can be added once untyped data has a form that the library can take apart.
