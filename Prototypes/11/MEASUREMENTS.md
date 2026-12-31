# Prototype 11: measurements on Prototype 10

Taken at f73825c on Go 1.28rc1, 4 cores. Nothing here is in Prototype 10: a throwaway copy was instrumented.

## Method

- Steps and allocations are counted in the evaluator. To tell the sources of cells apart, the copy's lowering marked the cells of records and tuples, of constructor payloads and of string literals, and product field reads, with primitives of their own, and its seed was rebuilt. The counts of steps are otherwise the machine's own.
- An "allocation" is one machine object: a cell, constructor, map node, function, or integer boxed by Go. The total for the self-compile (about 12.0 million) is close to Go's `Mallocs` on an uninstrumented copy (12.3 million).
- Times are the mean of 3 runs in one process, uninstrumented.
- **Self-compile**: the five stages compiling their own sources (`l3SelfSeed`). **words**, **json**: `main` of `l3/programs/words.l3` and `json.l3` on random inputs of 418 KB and 148 KB.
- `core.l3`, `props.l3`, `edges.l3`, `layout.l3`: their tests only. They are small; `core.l3` is one loop of a million turns (13 million steps, 2 million boxed integers), and the other three allocate under 25,000 objects. They are left out below.

## Totals

| | self-compile | words | json |
| --- | ---: | ---: | ---: |
| steps (millions) | 173.4 | 47.6 | 23.1 |
| time, s | 4.2 | 1.01 | 0.39 |
| MB allocated | 372 | 101 | 27 |
| collections | 52 | 5 | 2 |

Compiling `words.l3` takes 7.5 million steps, `count.l3` 6.0 and `json.l3` 11.8, with the same mix as the self-compile (strings and products the largest parts).

## Allocations by kind (thousands)

| | self-compile | words | json |
| --- | ---: | ---: | ---: |
| cells: string literals | 3,381 | 0 | 31 |
| cells: records and tuples | 2,633 | 58 | 76 |
| cells: constructor payloads | 301 | 0 | 0 |
| cells: lists and the rest (map entries too) | 1,637 | 868 | 593 |
| **cells** | **7,952** | **926** | **700** |
| constructors: string wrappers, literal | 1,625 | 0 | 8 |
| constructors: string wrappers, computed | 89 | 72 | 15 |
| constructors: no value (`char.Letter`, `None`, …) | 380 | 486 | 3 |
| constructors: map's `Some` | 80 | 68 | 0 |
| constructors: other | 1,144 | 68 | 64 |
| **constructors** | **3,318** | **693** | **90** |
| map nodes | 385 | 749 | 0 |
| functions (2 Go allocations each) | 112 | 0 | 0 |
| boxed integers | 161 | 1 | 0 |
| big integers | 0 | 0 | 0 |

## Products

- Self-compile: 1.51 million records and tuples of 2 or more fields, made of 2.63 million cells, and 0.25 million constructor payloads of 2 or more, made of 0.30 million.
- Reading fields: 5.0 million `head` and 6.1 million `tail` steps (6.4% of steps together).

## Strings

- Self-compile: 5.0 million allocations (42%) are string literals, built again at every evaluation. Computed strings add about 0.7 million (6%): wrappers, and the lists wrapped.
- `str.chars` is free today (it hands out the list). Called 131,000 times in the self-compile for 0.88 million code points: 61 calls and 0.25 million in the lexer (the sources), nearly all the rest in the checker on short names (0.62 million). words: 8,500 calls, 450,000 code points (the input is 418,000). json: 23,000 and 246,000.
- Map keys that are strings, words: 1.48 million comparisons reading 2.87 million cell pairs, so under 2 each. `order` is 2% of the CPU profile of the three programs together.

## Maps

| | self-compile | words |
| --- | ---: | ---: |
| `put` (one `Some` each) | 80,000 | 68,000 |
| `get` and `has` that find the key | 104,000 | 63,000 |
| that do not | 120,000 | 4,000 |
| keys walked by `entries` | 13,000 | 4,000 |

A `get` builds its default `None` before looking, found or not.

## Matching (self-compile)

| Test | Times | Succeeding | Steps each | Share of steps |
| --- | ---: | ---: | ---: | ---: |
| constructor tag | 5.12 million | 25% | 5 | 15% |
| empty list | 4.90 million | 19% | 4 | 11% |
| number or character | 1.63 million | 9% | 4 | 4% |

Time in tag tests was not measured on its own; the shares are of steps.

In words, one line (`scan`'s `match (word, text)` with its `== char.Letter` guards) makes 339,000 tuples only to take them apart, and words' 340,000 constructors with no value besides `None` are most of the 486,000 above: together 29% of the run's allocations.

## Nesting

| | self-compile | words | json |
| --- | ---: | ---: | ---: |
| nested evaluations (limit 400,000) | 4,798 | 58 | 122 |
| calls not in tail position | 572 | 12 | 16 |
| operands waiting | 1,662 | 24 | 45 |

The compiler is far from the limit. User programs reach it:

- a plain recursive `sum` of a list ends `host_limit` at 100,000 items (50,000 runs);
- so does `..` on a string of 100,000 code points, because the prelude's `append` is not a tail call.

With `MaxNesting` and Go's stack limit raised instead, `sum` of 400,000 items ran and reserved 1 GB of Go stack (about 2.5 KB a level), and 1,000,000 killed the process with a stack overflow, which cannot be recovered from. It reported a limit of 2 GB although 8 GB had been asked for; I did not find out why.

## Big integers in Go

`big.Int.Bits()` gives the words of the number without copying, least significant first. Benchmarked on strings of 1 KB and 1 MB:

| | 1 KB | 1 MB |
| --- | ---: | ---: |
| read a byte through `Bits` | 8 ns | 6 ns |
| 8-byte slice, copying only its words | 77 ns | 95 ns |
| 8-byte slice with `Rsh` then `And` | 0.5 µs | 374 µs |
| copy with room for one more word (the cost of any append) | 0.3 µs | 281 µs |

So a byte read is O(1). A slice is O(its length) only if written on `Bits` and `SetBits`: `Rsh` copies everything above the start, which makes a lexer that slices tokens off quadratic.
