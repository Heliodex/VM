package fast

import "testing"

// A call in tail position uses no stack in a function that has a ? too: each of these recurses further than a run may nest.
func TestL3TailCallsBesideTry(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"another arm":      "f n o =\n\tmatch n\n\t\t0 => Some (o?)\n\t\t_ => f (n - 1) o\n",
		"argument":         "f n o = if n == 0 then o else f (n - 1) (Some (o?))\n",
		"if":               "f n o =\n\tif n == 0 then\n\t\to\n\telse\n\t\tlet x = o?\n\t\tf (n - 1) (Some x)\n",
		"lambda":           "f n o =\n\tlet g = \\m ->\n\t\tmatch same o ?\n\t\t\t0 => Some 0\n\t\t\tx => if m == 0 then Some x else f (m - 1) (Some x)\n\tg n\n\nsame : Option Int -> Option Int\nsame o = o\n",
		"match":            "f n o =\n\tmatch n\n\t\t0 => o\n\t\t_ =>\n\t\t\tlet x = o?\n\t\t\tf (n - 1) (Some x)\n",
		"nested":           "f n o =\n\tmatch n\n\t\t0 => o\n\t\t_ =>\n\t\t\tif n > 0 then\n\t\t\t\tmatch o\n\t\t\t\t\tSome _ if n > 1 => f (n - 1) (Some (o?))\n\t\t\t\t\t_ => f (n - 1) o\n\t\t\telse\n\t\t\t\tNone\n",
		"pattern of a let": "f n o =\n\tlet (m, _) = (n, 0)\n\tif m == 0 then o else\n\t\tlet (x, _) = (o?, 0)\n\t\tf (m - 1) (Some x)\n",
	}

	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			c, err := compileL3(t, files({
				"a.l3": "f : Int -> Option Int -> Option Int\n" + source + "\ntest f 1000000 (Some 1) == Some 1\n",
			}), "a.l3")
			if err != nil {
				t.Fatal(err)
			}

			if o := c.Test(0); !Passed(o) {
				t.Fatalf("%s %s %v", o.Status, o.Message, o.Value)
			}
		})
	}
}
