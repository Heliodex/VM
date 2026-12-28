# Prototype 9: the machine (Go)

The machine of `../SPEC.md`. So far it is step 1 of `../DESIGN.md`: nothing compiles to it yet.

- `value.go`, `int.go`: the values and the integer operations.
- `map.go`: the map, an AVL tree.
- `node.go`: forms.
- `eval.go`: the evaluator, Prototype 8's without the jets and the memo.
- `prim.go`, `equal.go`: the primitives and deep equality.
- `format.go`: the writer and the reader of section 6.

## Tests

From this folder:

    go test ./...
    forkmat -all -w .

`table_test.go` tests what is new: the table, top-level values and the map. `p8_test.go` turns each of Prototype 8's cases into a table and requires the same result, message and step count. It is the only thing that imports Prototype 8, and it goes when Prototype 8's cases are no longer the reference.
