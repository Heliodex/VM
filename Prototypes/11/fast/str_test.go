package fast

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

// < on Strs orders by code points, as map keys are ordered, so map.entries gives keys in the order < says. The strings include a prefix, the empty one, and code points that UTF-16 would order differently.
func TestStrOrderAgreesWithKeys(t *testing.T) {
	t.Parallel()

	words := []string{"b", "a", "ab", "", "aa", "B", "é", "～", "😀"}
	// Go compares UTF-8 by bytes, which is the order of the code points.
	sorted := slices.Sorted(slices.Values(words))
	quote := func(items []string) string {
		return `["` + strings.Join(items, `", "`) + `"]`
	}
	source := "use list\nuse map\n\nwords : [Str]\nwords = " + quote(words) + "\n\ntest list.map (\\(k, _) -> k) (map.entries (list.fold (\\m w -> map.put m w 0) map.empty words)) == " + quote(sorted) + "\n"

	for _, a := range words {
		less := make([]string, len(words))

		for i, b := range words {
			less[i] = "False"

			if a < b {
				less[i] = "True"
			}
		}

		source += fmt.Sprintf("test list.map (\\b -> \"%s\" < b) words == [%s]\n", a, strings.Join(less, ", "))
	}

	c, err := compileL3(t, files(map[string]string{"a.l3": source}), "a.l3")
	if err != nil {
		t.Fatalf("%v\n%s", err, source)
	}

	for i, test := range c.Tests {
		if o := c.Test(i); !Passed(o) {
			t.Errorf("line %d: %s %s", test.Line, o.Status, o.Message)
		}
	}
}
