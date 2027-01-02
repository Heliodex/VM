package fast

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// cmd/p11/default.pgo is a profile of the benchmarks of perf_test.go, which go build and go run optimise the command by. To make it again, after a change to the machine, from this folder:
//
//	P11_PGO=1 go test -trimpath -count=1 -run PGO
//
// -trimpath keeps the paths of the machine it is made on out of it. A profile that is out of date is only a weaker one: what it no longer matches is compiled as without it.

const (
	profilePath = "cmd/p11/default.pgo"
	// profileTime is how long each benchmark is run for, so that each has the same weight.
	profileTime = 8 * time.Second
)

func TestPGO(t *testing.T) {
	if os.Getenv("P11_PGO") == "" {
		t.Skip("set P11_PGO=1, and give go test -trimpath")
	}

	if name := os.Getenv("P11_PGO_CASE"); name != "" {
		for _, p := range perfCases {
			if p.name == name {
				run, err := p.prepare(os.Getenv("P11_BENCH_CACHE"))
				if err != nil {
					t.Fatal(err)
				}

				for start := time.Now(); time.Since(start) < profileTime; {
					if err := run(); err != nil {
						t.Fatal(err)
					}
				}
			}
		}

		return
	}

	dir := t.TempDir()
	cache := filepath.Join(dir, "cache")
	merge := []string{"tool", "pprof", "-proto"}

	for _, p := range perfCases {
		if p.file != "" {
			if _, err := p.prepare(cache); err != nil {
				t.Fatal(p.name, err)
			}
		}

		profile := filepath.Join(dir, p.name+".prof")
		cmd := exec.Command(os.Args[0], "-test.run=^TestPGO$", "-test.cpuprofile="+profile)
		cmd.Env = append(os.Environ(), "P11_PGO_CASE="+p.name, "P11_BENCH_CACHE="+cache)

		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(p.name, ": ", err, "\n", string(out))
		}

		merge = append(merge, profile)
	}

	merged, err := exec.Command("go", merge...).Output()
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(profilePath, merged, 0o644); err != nil {
		t.Fatal(err)
	}
}
