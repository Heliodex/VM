# The machine of Prototype 11

A small strict machine that runs programs. This document is complete: it needs no other.

`fast/` implements it (`DESIGN.md` says how, and what it costs).

## 1. Values

| Kind | What it is |
| --- | --- |
| integer | A signed whole number of any size. |
| bytes | A row of zero or more bytes, each a number from 0 to 255. |
| block | A row of zero or more values. |
| function | A definition of arity 1 or more, with the arguments it has so far (fewer than its arity). |
| map | A finite map from keys to values. |

Values never change. Sharing one, or building an equal one once and using it again, cannot be told apart by a program.

In this document `5` and `-2` are integers, `[a, b, c]` is a block of those items, `[]` the block of none, `<61 62>` bytes written in hexadecimal and `<>` no bytes. Items are numbered from 0.

A **list** is `[]`, or a block of two, `[head, tail]`, whose tail is a list. So the list of 1 and 2 is `[1, [2, []]]`.

## 2. Programs and runs

A **program** is a table of **definitions**, numbered from 0, and the number of its **entry**, which has arity 1. A definition is an **arity** (0 or more) and a **body** (a form).

A definition of arity 1 or more is a function. One of arity 0 is a **top-level value** (section 4.3).

A **run** takes a program and one value, the input, and applies the entry to it. It has one of these outcomes:

- **a value**: the result;
- **an error**: the program asked for something that cannot be done. The rules below say where ("an error"). The run ends at once; a program cannot catch an error. A message says why; its text is not specified;
- **a resource limit**: the implementation stopped the run (section 7). This says nothing about what the program would have given.

A run that does not end has no outcome.

The value or the error of a run is the same on every implementation.

**Applying what a run gave.** Whoever started a run that gave a value may apply a function in that value, or one a later application gave, to values of its own, by section 4.1. Each application has an outcome of its own, as above, and is part of the same run: a top-level value computed before (section 4.3) is kept. After an outcome that is not a value the run is over. What the functions are for, and what they are given, is between the program and its host: the machine has no input or output.

## 3. Forms

| Form | Parts |
| --- | --- |
| `lit c` | a constant: an integer or bytes |
| `local i` | a slot number |
| `global n` | a definition number |
| `call f e1 … en` | a form, and `n ≥ 0` forms |
| `if c t e` | three forms |
| `let e b` | two forms |
| `prim op e1 … en` | a primitive, and as many forms as its arity |
| `make e1 … en` | `n ≥ 0` forms |
| `field i e` | an item number, and a form |
| `switch e [k1: b1, …, kn: bn] d` | a form; `n ≥ 0` cases, each a label and a body, the labels all different whole numbers from 0 up; and a default form |
| `fall` | none |
| `lookup m k found missing` | four forms |

A number that is part of a form (a slot, definition, item, label, arity or count) is written into the program. It is not computed.

### 3.1 Frames

A form is evaluated with a row of **slots**, its frame, numbered from 0. A definition's body starts with its arguments in slots 0 to `arity - 1`.

`let e b` evaluates `e`, then evaluates `b` with one more slot, after those there are, holding the value of `e`. The slot exists only in `b`. So the number of slots at any place in a body is the arity plus the number of `let`s whose second part holds that place and of `lookup`s whose `found` holds it. No other form adds a slot.

So how many slots there are is known from the program alone. A program with `local i` anywhere that has `i` slots or fewer is not a program: it is refused before it runs.

A call makes a new frame. A function sees nothing of its caller's.

### 3.2 What each form gives

Parts are evaluated in the order written, each wholly before the next. A part that gives an error ends the run, and no later part is evaluated.

- **`lit c`** gives `c`.
- **`local i`** gives slot `i`. There is always one: see 3.1.
- **`global n`** gives the function of definition `n`, with no arguments yet, or the top-level value `n`.
- **`call f e1 … en`** evaluates `f`, then `e1` to `en`, then applies the value of `f` to the values (section 4.1).
- **`if c t e`** evaluates `c`, which must give an integer, or it is an error. If it is not 0, the result is that of `t`; if it is 0, that of `e`. The other is not evaluated.
- **`prim op e1 … en`** evaluates the parts, then applies the primitive (section 5).
- **`make e1 … en`** gives the block of the values, in order. `make` gives `[]`.
- **`field i e`** evaluates `e`, which must give a block with more than `i` items, or it is an error. It gives item `i`.

### 3.3 `switch` and `fall`

`switch e [k1: b1, …, kn: bn] d` evaluates `e`, which must give an integer, or it is an error. If the integer is the label `ki`, the result is that of `bi`; if it is no label (negative and very large integers included), it is that of `d`. Nothing else is evaluated, except by `fall`. Every switch has a default.

`fall` gives up on a case and takes the default instead. It may stand only at a **fall point** of a switch:

- each case body of a switch is a fall point of that switch;
- if an `if` is at a fall point, so are its `t` and `e`;
- if a `let` is at a fall point, so is its `b`;
- if a `lookup` is at a fall point, so are its `found` and `missing`;
- if a `switch` is at a fall point, so is its default, for the same outer switch. (Its case bodies are fall points of itself.)

A program with `fall` anywhere else is not a program: it is refused before it runs.

Evaluating `fall` at a fall point of switch S evaluates the default of S, and that value is the value of S. The default sees the frame S was evaluated in: slots added inside the case are gone. If the default is itself `fall` (S being a case of, or at a fall point of, an outer switch), the rule applies again, outward.

Because a fall point is the last thing its case does, nothing is left half done when `fall` is evaluated.

### 3.4 `lookup`

`lookup m k found missing` looks a key up in a map (section 5.3):

1. It evaluates `m`, then `k`.
2. If the value of `m` is not a map, it is an error. Then, if the value of `k` is not a key, it is an error: also when the map is empty.
3. If the map has that key, the result is that of `found`, evaluated with one more slot, after those there are, holding the key's value in the map. If not, the result is that of `missing`, with no more slot.

Only one of `found` and `missing` is evaluated, and the slot exists only in `found`.

## 4. Functions

### 4.1 Applying

To apply a value `v` to `n` argument values:

1. If `v` is not a function, it is an error. (The arguments have been evaluated by then, so an error among them comes first. This holds for `n = 0` too.)
2. Let `r` be the arity of its definition less the number of arguments it already holds.
3. If `n < r`, the result is the function holding its old arguments and the `n` new ones. With `n = 0`, this is `v`.
4. If `n = r`, the definition's body is evaluated in a new frame of all the arguments, in order. Its value is the result.
5. If `n > r`, the definition is applied to the first `r` as in step 4, and the value of that is applied to the other `n - r`, by these rules.

### 4.2 Tail position

These are in **tail position**: a definition's body; `t` and `e` of an `if` in tail position; `b` of a `let` in tail position; `found` and `missing` of a `lookup` in tail position; every case body and the default of a `switch` in tail position.

A call in tail position keeps nothing of the frame it was made in. So a chain of such calls, however long, does not add to the machine's stack, unless a call in it has more arguments than its function takes: the extra arguments are kept until that function gives its value.

### 4.3 Top-level values

The first time `global n` of an arity-0 definition is evaluated, the body of `n` is evaluated with no slots, and its value is kept for the rest of the run. Later uses give the kept value. One that is never used is never evaluated.

If `global n` is evaluated while the value of `n` is still being computed, directly or through other definitions, it is an error.

## 5. Primitives

The arguments are evaluated before the primitive looks at any of them. An argument of the wrong kind is an error.

| No. | Name | Arguments | Gives |
| ---: | --- | --- | --- |
| 0 | `add` | integers `a b` | `a + b`, exact |
| 1 | `sub` | integers `a b` | `a - b`, exact |
| 2 | `mul` | integers `a b` | `a × b`, exact |
| 3 | `div` | integers `a b` | the quotient rounded down (towards negative infinity). `b = 0` is an error |
| 4 | `mod` | integers `a b` | `a - b × div(a, b)`: 0 or of the sign of `b`. `b = 0` is an error |
| 5 | `lt` | `a b` | 1 if `a` is before `b` in the order of section 5.1, else 0 |
| 6 | `eq` | `a b` | 1 if `a` and `b` are equal by section 5.2, else 0 |
| 7 | `empty` | none | the map with no keys |
| 8 | `put` | map `m`, key `k`, `v` | a map as `m` but with `k` set to `v` |
| 9 | `entries` | map `m` | the list of the blocks `[key, value]` of `m`, one for each key, keys in increasing order |
| 10 | `length` | bytes `s` | how many bytes `s` has |
| 11 | `at` | bytes `s`, integer `i` | byte `i` of `s`, as an integer. Error unless `0 ≤ i < length s` |
| 12 | `slice` | bytes `s`, integers `i j` | bytes `i` up to but not including `j`. Error unless `0 ≤ i ≤ j ≤ length s` |
| 13 | `join` | a list `l` of bytes | the bytes of all of them, one after another. `[]` gives `<>`. Error if `l` is not a list or an item is not bytes |
| 14 | `pack` | a list `l` of integers | the bytes with those numbers. Error if `l` is not a list or an item is not an integer from 0 to 255 |
| 15 | `remove` | map `m`, key `k` | a map as `m` but without the key `k`. If `m` has no key `k`, a map as `m` |

So `div(-7, 2)` is -4 and `mod(-7, 2)` is 1; `div(7, -2)` is -4 and `mod(7, -2)` is -1. `slice(<61 62 63>, 1, 3)` is `<62 63>`, and `slice(s, i, i)` is `<>`.

### 5.1 Order

One order serves `lt`, map keys and `entries`. It compares `a` with `b` so:

1. If either is a function or a map, it is an error.
2. If their kinds differ: integers come first, then bytes, then blocks.
3. Integers go by value. Bytes go byte by byte from the first, and blocks item by item from the first, by these rules; the first difference decides. If there is none, the shorter comes first.

The comparison stops at the first difference. A function or map after it is not reached, and is no error.

So `[] < [0] < [0, 0] < [1]`, `5 < <> < []` and `<01 ff> < <02>`.

### 5.2 Equality

`eq` compares `a` with `b` so:

1. If either is a function, it is an error.
2. If their kinds differ, they are not equal.
3. Integers are equal if they are the same number, bytes if they have the same bytes.
4. Blocks of different lengths are not equal, and no item is looked at. Else the items are compared from the first, stopping at the first pair that is not equal.
5. Maps with different numbers of keys are not equal. Else the keys of `a` are taken in increasing order: if `b` lacks one, they are not equal; else the two values are compared. It stops at the first failure.

A function is an error only when the comparison reaches it, even when `a` and `b` are the very same value. So `eq([f], [])` is 0, and `eq([f], [f])` is an error.

### 5.3 Maps

A **key** is an integer, bytes, or a block whose items are all keys. `put`, `remove` and `lookup` given a key that holds a function or a map anywhere in it end with an error, whatever the map holds. Two keys are the same when neither comes before the other.

`put`, `remove` and `lookup` check first that `m` is a map, then the key: also when the map is empty. A map's values may be any values. `put` and `remove` leave `m` as it was. A removed key leaves nothing behind: the map equals, and has the entries of, one that never had it.

## 6. Examples

Each is checked by hand against the rules above.

**Sum of a list.** A program of one definition, the entry, of arity 1:

    0 (arity 1): if (prim eq (local 0) (make))
                    (lit 0)
                    (prim add (field 0 (local 0))
                              (call (global 0) (field 1 (local 0))))

With the input `[1, [2, [3, []]]]` it gives 6. With the input 4 it is an error: `eq` gives 0, and `field 0` needs a block.

**Slots.** With the input 41 this gives 42: slot 1 holds `[41, 1]` and slot 2 holds 41.

    let (make (local 0) (lit 1))
        (let (field 0 (local 1))
             (prim add (local 2) (field 1 (local 1))))

**Partial and extra arguments.**

    1 (arity 2): prim add (local 0) (local 1)
    2 (arity 1): global 1
    3 (arity 0): call (global 1) (lit 1)

`call (global 3) (lit 5)` gives 6: definition 3 is the function of 1 holding one argument. `call (global 2) (lit 0) (lit 2) (lit 3)` gives 5: definition 2 takes 0 and gives the function of 1, which takes 2 and 3.

**Switch and fall.** The body of a definition of arity 1:

    switch (field 0 (local 0))
      [ 0: if (prim lt (field 1 (local 0)) (lit 10))
              (field 1 (local 0))
              fall,
        1: prim add (field 1 (local 0)) (field 2 (local 0)) ]
      (lit -1)

| Input | Gives | Why |
| --- | --- | --- |
| `[0, 5]` | 5 | case 0, the test holds |
| `[0, 12]` | -1 | case 0 falls to the default |
| `[1, 2, 3]` | 5 | case 1 |
| `[2]` | -1 | no case 2 |
| `[[], 1]` | error | the subject is not an integer |

**Looking up.** The body of the entry, of arity 1. The map is in slot 1, and in `found` its value is in slot 2:

    let (prim put (prim empty) (lit <61>) (lit 4))
        (lookup (local 1) (lit <61>)
                (prim add (local 2) (lit 1))
                (lit 0))

It gives 5. With `<62>` as the key of the `lookup` it gives 0. With `(local 1)` replaced by `(lit 7)` it is an error.

**Removing.** The body of the entry, of arity 1. It takes the input as a key out of a map that has `<61>`:

    prim entries (prim remove (prim put (prim empty) (lit <61>) (lit 4)) (local 0))

With the input `<61>` it gives `[]`, and with `<62>` it gives `[[<61>, 4], []]`. With a function as the input it is an error. In binary:

    00 01 01
    06 09                          prim entries
       06 0f                       prim remove
          06 08                    prim put
             06 07                 prim empty
             00 02 01 61           lit <61>
             00 00 04              lit 4
          01 00                    local 0
    00

**A value that needs itself.** `0 (arity 0): prim add (global 0) (lit 1)`: any use of `global 0` is an error.

## 7. Resources

The number of steps a run takes is not limited, and not part of its meaning.

A run uses a **stack** for work that waits: calls not in tail position, parts whose values wait for the others, extra arguments, top-level values being computed. How deep a program may recurse is bounded only by the memory the stack may use. The limit is 1 GB by default and can be set. **It is a limit on the stack alone, not on memory: the values a program builds (integers, bytes, blocks, functions, maps) are not counted towards it**, so a run may use far more than 1 GB in all. How the stack's size is measured is for the implementation to say. Going over it ends the run with a resource limit, and a message that gives the limit and how to set it. No depth or nesting of values or forms may crash an implementation: comparing, checking keys and reading a program are under the same rule.

Whoever starts a run may also give it a time limit. A run over it ends with a resource limit. An implementation may end a run the same way if it runs out of any other resource, such as memory for values.

## 8. Binary format of programs

### 8.1 Numbers

A **magnitude** is a whole number from 0 up, written in groups of 7 bits, the least significant group first, one group to a byte, with the top bit set on every byte but the last. The last byte is not zero unless it is the only one, so each number has one encoding. 300 is `ac 02`.

A **position** is a magnitude used as a number that is part of a program: a count, arity, slot, item, label, primitive or definition number. An implementation accepts positions up to 2^53 − 1 at least, and may refuse larger ones, saying why. Integer constants have no limit.

### 8.2 Layout

A program is:

    00  count  (arity body) × count  entry

`00` marks a program. `count`, each `arity` and `entry` are positions; each `body` is a form. Nothing follows.

A form is a tag byte and its parts, in this order:

| Tag (hex) | Form | After the tag |
| ---: | --- | --- |
| `00` | `lit` | a constant |
| `01` | `local` | slot |
| `02` | `global` | definition number |
| `03` | `call` | `n`, then `f`, then `e1` to `en` |
| `04` | `if` | `c`, `t`, `e` |
| `05` | `let` | `e`, `b` |
| `06` | `prim` | primitive number, then as many forms as its arity |
| `07` | `make` | `n`, then `e1` to `en` |
| `08` | `field` | item number, then `e` |
| `09` | `switch` | `e`, then `n`, then `n` times a label and its body, then the default |
| `0a` | `fall` | nothing |
| `0b` | `lookup` | `m`, `k`, `found`, `missing` |

A switch's labels are written in increasing order.

A constant is a tag byte and:

| Tag (hex) | Constant | After the tag |
| ---: | --- | --- |
| `00` | integer, zero or positive | magnitude |
| `01` | integer, negative | magnitude of its absolute value, at least 1 |
| `02` | bytes | count, then that many bytes |

### 8.3 What a reader refuses

With a message that gives the reason: a first byte that is not `00`; a form, constant or primitive number not listed; a magnitude not in its shortest form; negative zero; bytes that end too early, or go on after the entry; a `global` or entry number not less than `count`; an entry whose arity is not 1; labels not in increasing order; `fall` not at a fall point; a `local` whose slot does not exist there (3.1).

A reader does not check item numbers, which depend on the block that is reached. A bad one is an error of the run.

### 8.4 Examples

The sum of a list, from section 6:

    00 01                          program, 1 definition
    01                             arity 1
    04                             if
       06 06  01 00  07 00           prim eq (local 0) (make)
       00 00 00                      lit 0
       06 00                         prim add
          08 00 01 00                  field 0 (local 0)
          03 01  02 00  08 01 01 00    call (global 0) (field 1 (local 0))
    00                             entry 0

A program that doubles item 1 of its input when item 0 is 0, and gives 0 otherwise, `switch (field 0 (local 0)) [0: prim mul (field 1 (local 0)) (lit 2)] (lit 0)`:

    00 01 01
    09  08 00 01 00                switch (field 0 (local 0))
    01                             1 case
    00  06 02 08 01 01 00 00 00 02     label 0: prim mul (field 1 (local 0)) (lit 2)
    00 00 00                       default: lit 0
    00

With the input `[0, 21]` it gives 42.

The program of "Looking up" in section 6:

    00 01 01
    05                             let
       06 08                         prim put
          06 07                        prim empty
          00 02 01 61                  lit <61>
          00 00 04                     lit 4
       0b                            lookup
          01 01                        local 1
          00 02 01 61                  lit <61>
          06 00 01 02 00 00 01         prim add (local 2) (lit 1)
          00 00 00                     lit 0
    00

## Appendix: moving values in and out

A format for values apart from programs is not decided, and this document has none. How the input reaches a run and the result leaves it is the implementation's. (`fast/` has a format of its own for what its tools keep in their cache, which is no part of the machine.)
