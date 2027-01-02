#!/bin/sh
# The hindsight measurement of ../PLAN.md, on the benchmarks: A the Go machine, B the Blood design in Go (goB/, overlaid on a copy of fast/machine), C the Blood machine. Also B with Go's bounds checks off, and C with wrapping arithmetic in the interpreter's loop.
#
#	sh blood/hindsight/run.sh [runs]     (from Prototypes/11)
set -eu
runs=${1:-5}
here=$(pwd)
tmp=$(mktemp -d "${TMPDIR:-/tmp}/p11hindsight.XXXXXX")
trap 'rm -rf "$tmp"' EXIT

# Go, in a copy of the module.
mkdir -p "$tmp/11/hindsight"
ln -s "$here/../10" "$tmp/10"
cp -r go.mod fast l3 "$tmp/11/"
rm "$tmp"/11/fast/machine/*_test.go "$tmp"/11/fast/*_test.go
cp blood/hindsight/goB/vm.go.in "$tmp/11/fast/machine/b.go"
cp blood/hindsight/main.go.in "$tmp/11/hindsight/main.go"
(cd "$tmp/11" && go build -o "$tmp/three" ./hindsight && go build -gcflags=all=-B -o "$tmp/three-B" ./hindsight)

# Blood, as it is and with the loop wrapping.
(cd blood/run && blood --db "$tmp/store" build -o "$tmp/run")
mkdir -p "$tmp/wrap"
cp -r blood/workspace.blood blood/machine blood/run "$tmp/wrap/"
sed -i 's/^fn run(mut vm: Vm/@overflow(wrap)\nfn run(mut vm: Vm/' "$tmp/wrap/machine/vm.blood"
(cd "$tmp/wrap/run" && blood --db "$tmp/store-wrap" build -o "$tmp/run-wrap")

"$tmp/three" -run "$tmp/run" -wrap "$tmp/run-wrap" -also "$tmp/three-B" -runs "$runs"
