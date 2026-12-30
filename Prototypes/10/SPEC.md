# Prototype 9: the machine

The machine of `DESIGN.md`. It is Prototype 7's core (`../7/SPEC.md`, called "the old spec" here) with a table of definitions in place of laws, and a map. What is not written here is as the old spec says.

## 1. Values

| Kind | Name | What it is |
| ---: | --- | --- |
| 0 | integer | A signed whole number of any size. |
| 1 | nil | The empty list. |
| 2 | cell | A pair of values. |
| 3 | function | A definition of arity 1 or more, with the arguments it has so far (fewer than its arity). |
| 5 | con | A constructor: a tag and a payload. |
| 7 | map | An immutable map from keys to values. |

The other numbers are unused.

A `Str` of L2 is not a kind: it is a con with the tag 2^30 (1073741824), whose payload is the list of its code points. No sum reaches the tag. The number is written once in the desugarer (`l2/programs/boot/desugar.l2`) and once in Go (`fast/value.go`). L2 code can neither match on it nor see it, so the representation can change without changing any program.

A function means something only next to its program's table, so it has no binary form.

## 2. Programs

A **program** is a table of definitions, numbered from 0, and the number of its **entry**, which has arity 1. A **definition** is an arity and a body (a form).

A definition of arity 1 or more is a function. One of arity 0 is a **top-level value**: it is computed the first time it is used, and kept for the rest of the run. A top-level value that needs itself while it is being computed is an error. One that is never used is never computed.

A body runs in a frame: the arguments in slots 0 to `arity - 1`, then one slot for each `let`. A function reaches itself, and any other definition, with `global`, so mutual recursion needs nothing more.

## 3. Forms

| Form | Gives |
| --- | --- |
| `lit v` | the value `v`, which holds no function |
| `arg i` | slot `i` of the frame |
| `global n` | definition `n`: the function, or the top-level value |
| `call f e1 … en` | as in the old spec |
| `con k e` | as in the old spec |
| `if c t e` | as in the old spec |
| `let e b` | as in the old spec |
| `prim op a1 … an` | the primitive applied to its arguments |

## 4. Primitives

Tags 0 to 12 are the old spec's, except that `<` (tag 5) also takes two `Str`s: it gives 1 when the list of code points of the first is before that of the second in the order of keys (below), and else 0. Anything but two integers or two `Str`s ends the run with an error. Four more work on maps:

| Tag | Name | Arity | Rule |
| ---: | --- | ---: | --- |
| 13 | empty | 0 | the map with no keys |
| 14 | get | 3 | `get m k d`: the value of key `k` in `m`, or `d` when it has none |
| 15 | put | 3 | `put m k v`: `m` with key `k` set to `v`; `m` is unchanged |
| 16 | entries | 1 | `entries m`: the list of the pairs (key . value) of `m`, one for each key, in increasing order of the keys; nil when it has none |

`entries` is the only way to walk a map. L2 calls it `mapEntries`, and the compiler's input check uses it too.

`m` must be a map and `k` a key, or the run ends with an error. A key is any value with no function and no map in it. Keys are ordered by kind (integers, then nil, cells, constructors), then by contents: integers by value, cells by head and then tail, constructors by tag and then payload.

`eq` compares two maps by their keys and values, whatever order they were put in.

## 5. Fuel

Fuel is a safety limit, not part of the answer (old spec, decision 19). Each form evaluated costs one step, each saturated call costs one, and computing a top-level value costs one. There are no jets and no memo. A primitive costs no more than its form, however much it does: `eq` on two large values is one step, and so is `entries` on a large map, though it makes two cells for each key.

## 6. Binary format

Magnitudes and data are as in the old spec (section 12). A value starts with the byte 1, a program with the byte 2.

Values: tags 0 to 4 are the old spec's (nil, cell, the two integers, constructor). Tag 8 is a map: the number of keys, then each key and its value, with the keys in increasing order. So a map has one encoding. Tags 5 to 7 are refused.

A program is the number of definitions, then each definition's arity and body, then the number of the entry.

Forms: `16 lit`, `17 arg`, `18 call`, `19 global`, `20 con`, `22 if`, `23 let`, `26 prim`, each followed by its parts as in the old spec. `prim` is followed by the primitive's tag, which must be 0 to 16, and then as many forms as its arity: tag 16 takes one. `global` is followed by the definition's number, which must be less than the number of definitions.

## 7. How L2 and L3 lay out their data

The machine has only the values of section 1. This section says how the two compilers use them for their languages' types. No part of compiling or running L3 runs L2, and no value of an L2 program reaches an L3 one, so L3's layout is its own to change, but for what reads it:

- The Go code reads what the L3 compiler gives: the declarations of a file, the checked program, the types of the properties and the module (`fast/l3.go`, `l3boot.go`, `property.go`, `link.go`).
- The machine's primitives and the Go code make and read `Str`, lists and maps, the same for both languages (the map's difference below is L3's library's doing).
- One test holds L3's lift against L2's (`fast/l3lift_test.go`): it gives the lowering's code to both, so `code.Code` in L3 has to stay laid out as `Code` in `lift.l2`. The forms of a module are the same for both because the machine reads them.

A **product** of values is nil for none, the value itself for one, and for more the cell (first . product of the rest). So three are (a . (b . c)), with nothing to mark the end.

| Written in L3 | Written in L2 | Value |
| --- | --- | --- |
| `Int`, `'a'` | `Int` (no character literals) | an integer; a character is its code point |
| `True`, `False` | the 1 and 0 that comparisons give | the integers 1 and 0 |
| `~` | no such type; `~` is the value of the empty list and the empty product | nil: the product of no values |
| `[]`, `h :: t`, `[a, b]` | `~`, `(cons h t)`, `[a b]` | nil, and cells (head . tail) |
| a tuple `(a, b, c)` | `⟨a b c⟩` | the product |
| `Str` | `Str` | a con with the tag 2^30, whose payload is the list of code points |
| a constructor with n values, `C a b c` | `C ⟨a b c⟩`, one value that is a product | a con: the tag is the constructor's place in its `type`, from 0, and the payload is the product of the values |
| a record `{ x, y, z }` | none | the product of the fields, in the order the type declares them. No con |
| none | a record constructor, `C` with fields | a con with the constructor's tag, whose payload is the product of the fields in the order declared |
| `Some a`, `None` | no built-in; a `type` declaring `Some a`, then `None` | cons with the tags 0 and 1 |
| `Ok a`, `Err e` | `Ok a`, `Err e` | cons with the tags 0 and 1 |
| `Map k v` | `Map k v` | a map. **L3 holds each value inside `Some`; L2 holds the value itself** |

So, for a type that is to be the same in both:

- A type that both use is declared in L3 with constructors, in the same order, each with as many values as the L2 constructor's product has parts (or one value that is a tuple). An L2 record constructor is an L3 constructor with a value for each field, **not** an L3 record, which has no con.
- A map cannot be passed from one to the other as it is.
- A type with one constructor still has its con, with the tag 0.
- A constructor with no value has the payload nil.

