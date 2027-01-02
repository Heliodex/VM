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
# The self-compile is the tooling's, whose runs are made to go through a function that can be another machine's.
sed -i 's/o := machine.Run(stages\[stage\], {}, input)/o := Machine(stages[stage], input)/' "$tmp/11/fast/boot.go" "$tmp/11/fast/compile.go"
cat > "$tmp/11/fast/hindsight.go" <<'GO'
package fast

import "proto11/fast/machine"

// Machine runs a stage.
var Machine = func(p *machine.Program, input machine.Value) machine.Outcome {
	return machine.Run(p, machine.Limits{}, input)
}

func SelfSeed(root string) ([]byte, error) {
	stages, err := SeedStages()
	if err != nil {
		return nil, err
	}
	return selfSeed(stages, root)
}
GO
(cd "$tmp/11" && go build -o "$tmp/three" ./hindsight && go build -gcflags=all=-B -o "$tmp/three-B" ./hindsight)

# Blood, as it is and with the loop wrapping.
(cd blood/run && blood --db "$tmp/store" build -o "$tmp/run")
mkdir -p "$tmp/wrap"
cp -r blood/workspace.blood blood/machine blood/run blood/p11 blood/cmd "$tmp/wrap/"
sed -i 's/^fn run(mut vm: Vm/@overflow(wrap)\nfn run(mut vm: Vm/' "$tmp/wrap/machine/vm.blood"
(cd "$tmp/wrap/run" && blood --db "$tmp/store-wrap" build -o "$tmp/run-wrap")

"$tmp/three" -run "$tmp/run" -wrap "$tmp/run-wrap" -also "$tmp/three-B" -runs "$runs"

# The self-compile, A and B in the Go tooling (in a process each, for its memory), C in the Blood one.
echo "self-compile:"
for m in a b; do (cp -r l3/compiler "$tmp/11/l3/" 2>/dev/null; cd "$tmp/11" && mkdir -p fast/testdata && cp "$here/fast/testdata/l3seed.p11" fast/testdata/ && /usr/bin/env python3 -I -c 'import resource,subprocess,sys; subprocess.run(sys.argv[1:],check=True); print("   peak MB %.0f" % (resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss/1024))' "$tmp/three" -self $m -runs "$runs"); done
(cd blood/cmd && blood --db "$tmp/store" build -o "$tmp/p11b")
/usr/bin/env python3 -I -c 'import resource,subprocess,sys; subprocess.run(sys.argv[1:],check=True); print("C: peak MB %.0f (PERF is the median and least of the whole, MACHINE the least inside)" % (resource.getrusage(resource.RUSAGE_CHILDREN).ru_maxrss/1024))' "$tmp/p11b" time "$runs"
