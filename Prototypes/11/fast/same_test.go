package fast

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	p10 "proto10/fast"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type (
	// sameRun is what one of the two gave.
	sameRun struct {
		// refused is the refusal, or "" for a program that is accepted.
		refused string
		// tests are the report on each file, as JSON, and mains what main gave on each input.
		tests []Report
		mains []string
		// stopped are the tests that fuel or time stopped, by file and line, and the inputs whose main was, by number.
		stopped map[string]bool
	}

	sameness struct {
		t *testing.T
		workers *workers
		new *Cache
		old *p10.Cache
		earlier map[string]string
		// compared, accepted and apart are written by the workers.
		compared, accepted, apart int
	}
)

// Prototype 10 is the second implementation: the same L3 programs are compiled and run on both, and must give the same refusals, the same results of their tests, the same output of main and the same error messages. Steps and memory are not compared. Where the two are meant to differ, what differs is named here, left out, and counted: a test or a run of main that fuel stopped on Prototype 10, or time on this one, as only one of them has each, or that either stopped for its depth, which they bound differently. P11_SAME_FULL=1 takes every recorded case and many more generated ones.
//
// A Str's cons has a symbol of its own here, :., and a :: given a Str has a message of its own. A generated program with either is left out (strSymbol).
//
// A program whose other file Prototype 10 refuses at a line with a :. is left out too (strSymbolAt).
//
// A definition that ends in match, which only Prototype 11 has, is given to Prototype 10 written out on the same line (writtenOut), so that lines are numbered alike. A program that Prototype 11 refuses for this form, or for not using it, is left out (endsInMatch).
//
// A chain of < and <= is given to Prototype 10 as the two comparisons it is, joined by and. A program that Prototype 11 refuses for lack of a chain, or one with a chain that it refuses at all, is left out (chainsApart).
//
// A check on its own line is given to Prototype 10 as a let _ (checkLines). A program that Prototype 11 refuses for a check, or for a let in place of one, is left out (checksApart).
//
// Prototype 11 refuses a pattern after is that every value matches, and such a program is left out (irrefutableApart).
//
// Prototype 11 refuses alternatives of an or-pattern that differ in one part, which Prototype 10 allows, and such a program is left out (unjoinedApart).
//
// A constructor is written with its type's name only in Prototype 11, so Prototype 10 is given each without it, and the names are taken off what Prototype 11 says (unqualified). A program that needs the names to tell two constructors apart, or that Prototype 11 refuses for lack of one, can't be compared, and neither can one that Prototype 11 words as only it does (namesApart).
//
// Two messages say more in Prototype 11, and are compared as far as Prototype 10's go: that about as, which says what to write, and that about an undefined name that a file of the library has (sameWords).
//
// A mark on a field is only in Prototype 11, so a program that Prototype 10 refuses for one is left out (marksApart).
//
// Arms that share a pattern are one pattern with its conditions below it only in Prototype 11, which refuses them as two arms: a program with either is left out (groupsApart). An example program that uses what Prototype 10 has not is given to it as it was before (testdata/before), so that the two are still compared for what they do. A change to what such a program does is to be made there too.
//
// The functions of the library that Prototype 10 has not, or has otherwise, it is given in L3, in a file of its own (standIn, stoodIn).
//
// A main of Prototype 11 gives an io.Step, which Prototype 10 has not. It is given the library's io.l3, and a program with such a main is a file that another uses, whose main acts out the Step on a Str (shim), so that the two are compared for what is read and written. The other is a second account of how p11 does that. A program that Prototype 11 refuses for the type of its main, and Prototype 10 accepts, is left out (mainApart).
//
// It cannot check what only Prototype 11 has, and a mistake that both share passes.

// sameFuel and sameLimit stop a main of Prototype 10 and of this one that does not end.
const (
	sameFuel = 100_000_000
	sameLimit = 2 * time.Second
)

// The line that starts a definition which ends in match: its name, the parameters that are named, and match.
var matchHeader = regexp.MustCompile(`(?m)^([a-z_][A-Za-z0-9_]*(?: [^=\n]*?)?) match(\r?)$`)

// A chain whose sides are names and literals, which is all that the converted programs have.
const chainSide = `(?:'(?:\\.|[^'\\])'|"[^"\n]*"|-?\d+|\b[a-z][\w.]*)`

var chain = regexp.MustCompile(`(` + chainSide + `) (<=?) (` + chainSide + `) (<=?) (` + chainSide + `)`)

// chainsApart is whether the two differ for chains of comparisons.
func chainsApart(load Loader, path, refused string) bool {
	text, ok := load(path)

	return strings.Contains(refused, "from below and from above") || refused != "" && ok && chain.MatchString(text)
}

// The parameter that writtenOut names, and by how much it moves match along its line.
const (
	outName = "matched_"
	outShift = len(outName + " = ")
)

// The type and . before a constructor's name, which only Prototype 11 writes.
var qualifier = regexp.MustCompile(`\b[A-Z][A-Za-z0-9_]*\.(?:[A-Z])`)

// unqualified takes the types off the constructors of one line, or of a message. It gives too how many characters were taken out before the column.
func unqualified(line string, column int) (string, int) {
	var (
		out strings.Builder
		last, removed int
	)

	for _, m := range qualifier.FindAllStringIndex(line, -1) {
		// The match ends in the first letter of the constructor's name, which stays.
		from, to := m[0], m[1]-1
		if out.Len()+from-last < column-1 {
			removed += to - from
		}

		out.WriteString(line[last:from])
		last = to
	}

	out.WriteString(line[last:])

	return out.String(), removed
}

// What Prototype 11 alone says of a constructor, and what Prototype 10 alone refuses: a name that two constructors, or a constructor and a record, have.
var (
	namedRefusal = regexp.MustCompile(`is written with its type's name|is not a constructor: write |is an alias, and a constructor|is built in: write it alone|(?:^|: )(?:[a-z]\w*\.)?[A-Z]\w* has no constructor`)
	sharedName = regexp.MustCompile(`the constructor \S+ is declared twice|is both a record and a constructor`)
)

// The prefix before a constructor's name in a value or in one of prefixedMessage, which Prototype 10 leaves out.
var (
	valuePrefix = regexp.MustCompile(`\b[a-z]\w*\.([A-Z])`)
	prefixedMessage = regexp.MustCompile(`does not cover|has \d+ values, not|takes \d+ values`)
)

// namesApart is whether the two differ for how constructors are named.
func namesApart(was, refused string) bool {
	return namedRefusal.MatchString(refused) || sharedName.MatchString(was) && !sharedName.MatchString(refused)
}

// asPrototype10 is a source line as Prototype 10 has it: a comment is left as it is.
func asPrototype10(line string, column int) (string, int) {
	if strings.HasPrefix(strings.TrimLeft(line, "\t "), ";") {
		return line, 0
	}

	return unqualified(line, column)
}

// A line that ends in ? and has no let, = or @, which in a block that goes on at the same indentation is a check.
var checkLine = regexp.MustCompile(`^(\t+)([^\t;@=|][^@=]*\?)$`)

// checkLines puts let _ = before each check.
func checkLines(lines []string) {
	for i, line := range lines {
		m := checkLine.FindStringSubmatch(line)
		// A line that starts with a closing bracket ends brackets over several lines, and is no line of a block.
		if m == nil || strings.HasPrefix(m[2], "let ") || strings.ContainsAny(m[2][:1], ")]}") {
			continue
		}

		for _, next := range lines[i+1:] {
			rest := strings.TrimLeft(next, "\t")
			if rest == "" || strings.HasPrefix(rest, ";") {
				continue
			}

			if len(next)-len(rest) == len(m[1]) {
				lines[i] = m[1] + "let _ = " + m[2]
			}

			break
		}
	}
}

// The main of a program whose main gives an io.Step, and the file that Prototype 10 is given to act it out: input is what has not been read, and written what has been written. Its Err is what the program wrote and the text of its Fail, as one.
var acts = regexp.MustCompile(`(?m)^pub main : Str -> io\.Step\r?$`)

const (
	shimName = "same_shim.l3"
	shim = `use io
use list
use option
use str
use %s as shimmed

cut : [Int] -> [Int] -> ([Int], [Int])
cut text before =
	match text
		[] => (list.reverse before, [])
		c :: rest => if c == '\n' then (list.reverse before, rest) else cut rest (c :: before)

made : [Int] -> Str
made codes = option.or_else "" (str.of codes)

drive : Str -> Str -> io.Step -> Result Str Str
drive input written step =
	match step
		io.Done => Ok written
		io.Fail why => Err (written .. why)
		io.Write text next => drive input (written .. text) next
		io.Read go =>
			if input == "" then
				drive "" written (go None)
			else
				let (line, rest) = cut (str.chars input) []
				drive (made rest) written (go (Some (made line)))
		io.ReadAll go => drive "" written (go input)

pub main : Str -> Result Str Str
main input = drive input "" (shimmed.main %s)
`
)

// mainApart is whether the two differ for the type of main.
func mainApart(was, refused string) bool {
	return was == "" && strings.Contains(refused, "runs only a main")
}

// What each says of the type a main has.
var mainTypes = regexp.MustCompile(`(runs only a main of type) Str -> [^\n]*`)

// Where the two messages say the same and then go on each in its own way.
var sameWording = regexp.MustCompile(`(as follows a pattern that needs no brackets)[^\n]*|(is not defined): add use [a-z]+, a file of the library`)

// sameWords takes off a message what only one of the two says.
func sameWords(s string) string {
	return mainTypes.ReplaceAllString(sameWording.ReplaceAllString(s, "$1$2"), "$1")
}

// checksApart is whether the two differ for checks.
func checksApart(refused string) bool {
	return strings.Contains(refused, "a check")
}

// unjoinedApart is whether the two differ for alternatives that are to be one pattern.
func unjoinedApart(refused string) bool {
	return strings.Contains(refused, "differ in one part")
}

// irrefutableApart is whether the two differ for a pattern after is that every value matches.
func irrefutableApart(refused string) bool {
	return strings.Contains(refused, "every value matches the pattern after is")
}

// marksApart is whether the two differ for a mark on a field, which Prototype 10 refuses.
func marksApart(was string) bool {
	return strings.Contains(was, "may be marked with @: not a field")
}

// A line of a group of conditions under a pattern.
var groupLine = regexp.MustCompile(`(?m)^\t+(if [^\n]* =>|else =>)`)

// groupsApart is whether the two differ for arms that share a pattern, which Prototype 11 has as one pattern with its conditions below it, and for which it refuses two arms.
func groupsApart(load Loader, path, refused string) bool {
	text, ok := load(path)

	return strings.Contains(refused, "write the pattern once") || ok && groupLine.MatchString(text)
}

// The , after the last item of brackets over several lines, which Prototype 10 has no use for and refuses after a lambda's body.
var lastComma = regexp.MustCompile(`([^\s,]),(\r?\n(?:[\t ]*(?:;[^\n]*)?\n)*[\t ]*[)\]}])`)

// What Prototype 11 alone says of how brackets over several lines are written.
var bracketRefusal = regexp.MustCompile(`closed on a later line|over several lines|takes several lines|one tab more than line|at the end of the item's last line|after the last item on one line|is no tuple|with of a record update|after the closing bracket there|a line is indented with tabs`)

// bracketsApart is whether the two differ for how brackets are written.
func bracketsApart(refused string) bool {
	return bracketRefusal.MatchString(refused)
}

// bodyEndApart is whether the two differ for a , that ends a lambda's body inside brackets, where Prototype 10 ends none.
func bodyEndApart(load Loader, path, was string) bool {
	text, ok := load(path)

	return ok && strings.Contains(text, "->\n") && (strings.Contains(was, "but found ,") || strings.Contains(was, "a closing bracket ends it"))
}

// beforeFolder holds programs of l3Programs as they were before they used what Prototype 10 has not, by their paths there.
const beforeFolder = "testdata/before/"

// before gives, by the text of each such program as it is now, the text it had.
func before(t *testing.T) map[string]string {
	t.Helper()

	texts := map[string]string{}

	if err := filepath.WalkDir(beforeFolder, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		was, err := os.ReadFile(path)
		if err != nil {
			return err
		}

		name, err := filepath.Rel(beforeFolder, path)
		if err != nil {
			return err
		}

		is, err := os.ReadFile(filepath.Join(l3Programs, name))
		texts[string(is)] = string(was)

		return err
	}); err != nil {
		t.Fatal(err)
	}

	return texts
}

// standInName is the file that holds what Prototype 10's library has not.
const standInName = "stand_in"

// The functions that Prototype 10 is given in standIn.
var stoodInUse = regexp.MustCompile(`\b(str)\.(find|split|strip_prefix|span_end|span)\b|\b(list)\.(range|filter_map|try_map|try_fold)\b|\b(map)\.(remove)\b`)

const standIn = `use list
use map
use option
use str

; What follows mark, when the text starts with it.
after : [Int] -> [Int] -> Option [Int]
after mark text =
	match (mark, text)
		([], _) => Some text
		(m :: more, c :: rest) if c == m => after more rest
		_ => None

cut : [Int] -> [Int] -> [Int] -> Option ([Int], [Int])
cut mark before text =
	match after mark text
		Some rest => Some (list.reverse before, rest)
		None =>
			match text
				[] => None
				c :: rest => cut mark (c :: before) rest

made : [Int] -> Str
made codes = option.or_else "" (str.of codes)

pub str_find : Str -> Str -> Option (Str, Str)
str_find mark text =
	match cut (str.chars mark) [] (str.chars text)
		Some (before, rest) => Some (made before, made rest)
		None => None

pub str_split : Str -> Str -> [Str]
str_split mark text =
	if mark == "" then
		[text]
	else
		match str_find mark text
			Some (before, rest) => before :: str_split mark rest
			None => [text]

pub str_strip_prefix : Str -> Str -> Option Str
str_strip_prefix mark text = option.map made (after (str.chars mark) (str.chars text))

passing : (Int -> Bool) -> [Int] -> [Int] -> ([Int], [Int])
passing fits before text =
	match text
		c :: rest if fits c => passing fits (c :: before) rest
		_ => (before, text)

pub str_span : (Int -> Bool) -> Str -> (Str, Str)
str_span fits text =
	let (before, rest) = passing fits [] (str.chars text)
	(made (list.reverse before), made rest)

pub str_span_end : (Int -> Bool) -> Str -> (Str, Str)
str_span_end fits text =
	let (end, rest) = passing fits [] (list.reverse (str.chars text))
	(made (list.reverse rest), made end)

pub map_remove : Key k. Map k v -> k -> Map k v
map_remove m key = list.fold (\left (k, v) -> if k == key then left else map.put left k v) map.empty (map.entries m)

pub list_range : Int -> Int -> [Int]
list_range from to = if from >= to then [] else from :: list_range (from + 1) to

pub list_filter_map : (a -> Option b) -> [a] -> [b]
list_filter_map f xs =
	match xs
		[] => []
		x :: rest =>
			match f x
				Some y => y :: list_filter_map f rest
				None => list_filter_map f rest

pub list_try_fold : (b -> a -> Result b e) -> b -> [a] -> Result b e
list_try_fold f start xs =
	match xs
		[] => Ok start
		x :: rest =>
			match f start x
				Ok next => list_try_fold f next rest
				Err e => Err e

pub list_try_map : (a -> Result b e) -> [a] -> Result [b] e
list_try_map f xs =
	match xs
		[] => Ok []
		x :: rest =>
			match f x
				Ok y =>
					match list_try_map f rest
						Ok ys => Ok (y :: ys)
						Err e => Err e
				Err e => Err e
`

// stoodIn is a file's text with each function that Prototype 10 has not taken from standIn. A file whose uses would be left with nothing of them gets a definition that uses each.
func stoodIn(text string) string {
	kept := map[string]string{
		"str": "pub stand_in_str : Str -> Int\nstand_in_str = str.length\n",
		"list": "pub stand_in_list : [Int] -> Int\nstand_in_list = list.sum\n",
		"map": "pub stand_in_map : Map Int Int -> [(Int, Int)]\nstand_in_map = map.entries\n",
	}
	found := map[string]bool{}

	lines := strings.Split(text, "\n")

	// A comment names functions that the file does not use.
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimLeft(line, "\t "), ";") {
			continue
		}

		for _, m := range stoodInUse.FindAllStringSubmatch(line, -1) {
			found[m[1]+m[3]+m[5]] = true
		}

		lines[i] = stoodInUse.ReplaceAllString(line, standInName+".${1}${3}${5}_${2}${4}${6}")
	}

	if len(found) == 0 {
		return text
	}

	text = strings.Join(lines, "\n") + "\nuse " + standInName + "\n"

	for _, module := range sortedKeys(found) {
		text += "\n" + kept[module]
	}

	return text
}

var testLine = regexp.MustCompile(`(?m)^test .*$`)

// writtenOut loads each file with its definitions that end in match, and its constructors, written as Prototype 10 has them. A file that earlier has a text for is loaded as that.
func writtenOut(load Loader, earlier map[string]string) Loader {
	return func(path string) (string, bool) {
		if path == standInName+".l3" {
			return standIn, true
		}

		text, ok := load(path)
		if path == "io.l3" && !ok {
			// The library's, without its tests, which are not a program's.
			b, err := stdFiles.ReadFile("std/io.l3")
			text, ok = testLine.ReplaceAllString(string(b), ""), err == nil
		}

		if was, has := earlier[text]; has {
			text = was
		}

		lines := strings.Split(matchHeader.ReplaceAllString(lastComma.ReplaceAllString(text, "${1}${2}"), "$1 "+outName+" = match "+outName+"$2"), "\n")

		for i, line := range lines {
			lines[i], _ = asPrototype10(line, 0)

			if !strings.HasPrefix(strings.TrimLeft(line, "\t "), ";") {
				lines[i] = chain.ReplaceAllString(lines[i], "$1 $2 $3 and $3 $4 $5")
			}
		}

		checkLines(lines)

		return stoodIn(strings.Join(lines, "\n")), ok
	}
}

// asWritten moves a refusal of Prototype 10 on a line that writtenOut changed back to where Prototype 11 has it.
func asWritten(load Loader, refused string) string {
	m := refusalPlace.FindStringSubmatch(refused)
	if m == nil {
		return refused
	}

	text, ok := load(m[1])
	lines := strings.Split(text, "\n")
	line, _ := strconv.Atoi(m[2])
	column, _ := strconv.Atoi(m[3])

	if !ok || line < 1 || line > len(lines) {
		return refused
	}

	_, removed := asPrototype10(matchHeader.ReplaceAllString(lines[line-1], "$1 "+outName+" = match "+outName+"$2"), column)
	at := column + removed

	if matchHeader.MatchString(lines[line-1]) && at > outShift {
		at -= outShift
	}

	return strings.Replace(refused, m[0], fmt.Sprintf("%s: line %d, column %d", m[1], line, at), 1)
}

var refusalPlace = regexp.MustCompile(`([^ :]+\.l3): line (\d+), column (\d+)`)

// endsInMatch is whether Prototype 11 refused a program for the form that ends in match, which Prototype 10 knows nothing of.
func endsInMatch(refused string) bool {
	return strings.Contains(refused, "ends in match") || strings.Contains(refused, "end in match")
}

// sameMain is what main gave, as text.
func sameMain(status, message, output string, failed bool, at []string) string {
	if status == "value" {
		return fmt.Sprintf("main: %q, failed %v", output, failed)
	}

	return fmt.Sprintf("main: %s %s %s", status, message, strings.Join(at, " "))
}

// sameName makes a message of Prototype 10 name this command.
func sameName(s string) string {
	return strings.ReplaceAll(s, "p10 ", "p11 ")
}

// text is all that was given but what either run stopped.
func (r *sameRun) text(stopped map[string]bool) string {
	if r.refused != "" {
		return r.refused
	}

	out := []string{"accepted"}

	for _, report := range r.tests {
		report.Cached = false
		report.Failures = slices.DeleteFunc(slices.Clone(report.Failures), func(f Failure) bool {
			return stopped[fmt.Sprintf("%s line %d", report.File, f.Line)]
		})

		if len(report.Failures) == 0 {
			report.Failures = nil
		}

		b, err := json.Marshal(report)
		if err != nil {
			return err.Error()
		}

		out = append(out, string(b))
	}

	for i, m := range r.mains {
		if !stopped[fmt.Sprintf("main %d", i)] {
			out = append(out, m)
		}
	}

	return strings.Join(out, "\n")
}

// sameStopped is whether a run was stopped by what only one of the two has.
func sameStopped(status string) bool {
	return status == "out_of_fuel" || status == "timeout" || status == "host_limit"
}

// add notes the tests of the reports that were stopped.
func (r *sameRun) add() {
	for _, report := range r.tests {
		for _, f := range report.Failures {
			if sameStopped(f.Status) {
				r.stopped[fmt.Sprintf("%s line %d", report.File, f.Line)] = true
			}
		}
	}
}

func same10(load Loader, earlier map[string]string, path, argument string, inputs []string, cache *p10.Cache) (r sameRun) {
	r.stopped = {}
	theirs := writtenOut(load, earlier)
	c, err := p10.CompileL3Cached(cache, nil, p10.Loader(theirs), path)

	if text, ok := load(path); ok && err != nil && acts.MatchString(text) && strings.Contains(err.Error(), "runs only a main") {
		c, err = p10.CompileL3Cached(cache, nil, func(name string) (string, bool) {
			if name == shimName {
				return fmt.Sprintf(shim, strings.TrimSuffix(path, ".l3"), quoted(argument)), true
			}

			return theirs(name)
		}, shimName)
	}

	if err != nil {
		r.refused = asWritten(load, sameName(l3Refusal(err)))

		return r
	}

	// The reports of the two have the same fields.
	b, err := json.Marshal(c.RunTests())
	if err == nil {
		err = json.Unmarshal([]byte(sameName(string(b))), &r.tests)
	}

	if err != nil {
		r.refused = err.Error()

		return r
	}

	r.add()

	if !c.HasMain {
		return r
	}

	for i, in := range inputs {
		o, err := c.Main([]byte(in), sameFuel)
		if err != nil {
			r.mains = append(r.mains, "main: "+err.Error())
			continue
		}

		var (
			output string
			failed bool
			at []string
		)

		if o.Status == "value" {
			output, failed = p10.L3Output(o.Value)
		}

		for _, def := range o.At {
			file, line := c.Place(def)
			if file == shimName {
				continue
			}

			at = append(at, fmt.Sprintf("%s:%d", file, line))
		}

		if sameStopped(o.Status) {
			r.stopped[fmt.Sprintf("main %d", i)] = true
		}

		r.mains = append(r.mains, sameMain(o.Status, o.Message, output, failed, at))
	}

	return r
}

func same11(load Loader, path, argument string, inputs []string, cache *Cache) (r sameRun) {
	r.stopped = {}

	c, err := CompileCached(cache, nil, load, path)
	if err != nil {
		r.refused = l3Refusal(err)

		return r
	}

	c.Limit = sameLimit
	r.tests = c.RunTests()

	for _, report := range r.tests {
		for i := range report.Failures {
			// Only Prototype 11 tells what was compared.
			report.Failures[i].Compared = nil

			values, _ := unqualified(report.Failures[i].Values, 0)
			report.Failures[i].Values = valuePrefix.ReplaceAllString(values, "$1")
		}
	}

	r.add()

	if !c.HasMain {
		return r
	}

	for i, in := range inputs {
		late, stop := startClock(sameLimit)
		o, output, failed, err := c.actOn(argument, in, late)

		stop()

		if err != nil {
			// Prototype 11 says which line, when a program reads by lines.
			r.mains = append(r.mains, "main: "+badLine.ReplaceAllString(err.Error(), "the text is"))
			continue
		}

		var at []string

		for _, p := range c.Places(o) {
			at = append(at, fmt.Sprintf("%s:%d", p.File, p.Line))
		}

		if sameStopped(o.Status) {
			r.stopped[fmt.Sprintf("main %d", i)] = true
		}

		r.mains = append(r.mains, sameMain(o.Status, o.Message, output, failed, at))
	}

	return r
}

var badLine = regexp.MustCompile(`line \d+ is`)

// strSymbol is whether the two differ for the symbol of a Str's cons, which Prototype 11 has and Prototype 10 has not: the source has a :., which it reads as one symbol, or it refused a :: for being given a Str.
func strSymbol(load Loader, path, refused string) bool {
	text, ok := load(path)

	return ok && strings.Contains(text, ":.") || strings.Contains(refused, ":: is for lists")
}

// strSymbolAt is whether Prototype 10 refused a line that has a :., in whichever file of the program it is. load gives the files as Prototype 10 was given them, which may not have their lines where they are now.
func strSymbolAt(load Loader, refused string) bool {
	m := refusalPlace.FindStringSubmatch(refused)
	if m == nil {
		return false
	}

	text, ok := load(m[1])
	lines := strings.Split(text, "\n")
	line, _ := strconv.Atoi(m[2])

	return ok && line >= 1 && line <= len(lines) && strings.Contains(lines[line-1], ":.")
}

func (s *sameness) compare(name string, load Loader, path string, inputs []string) {
	s.compareWith(name, load, path, "", inputs)
}

// compareWith is compare with this argument of main.
func (s *sameness) compareWith(name string, load Loader, path, argument string, inputs []string) {
	s.workers.do(func() {
		a, b := same10(load, s.earlier, path, argument, inputs, s.old), same11(load, path, argument, inputs, s.new)
		stopped := map[string]bool{}

		maps.Copy(stopped, a.stopped)
		maps.Copy(stopped, b.stopped)

		was, is := a.text(stopped), b.text(stopped)
		is, _ = unqualified(is, 0)

		if a.refused != "" && b.refused != "" {
			was, is = sameWords(was), sameWords(is)
		}

		// These messages name a constructor of another file with its prefix, which Prototype 10 leaves out.
		if prefixedMessage.MatchString(is) {
			is = valuePrefix.ReplaceAllString(is, "$1")
		}

		s.workers.mu.Lock()

		defer s.workers.mu.Unlock()

		s.apart += len(stopped)

		if was != is && (strSymbol(load, path, b.refused) || strSymbolAt(writtenOut(load, s.earlier), a.refused) || endsInMatch(b.refused) || namesApart(a.refused, b.refused) || chainsApart(load, path, b.refused) || checksApart(b.refused) || unjoinedApart(b.refused) || irrefutableApart(b.refused) || marksApart(a.refused) || groupsApart(load, path, b.refused) || bracketsApart(b.refused) || bodyEndApart(load, path, a.refused) || mainApart(a.refused, b.refused)) {
			s.apart++

			return
		}

		if was != is {
			s.t.Errorf("%s:\nPrototype 10: %.2000s\nPrototype 11: %.2000s", name, was, is)
			return
		}

		s.compared++

		if a.refused == "" {
			s.accepted++
		}
	})
}

func TestSameAsPrototype10(t *testing.T) {
	t.Parallel()

	s := &sameness{
		t: t,
		workers: newWorkers(),
		earlier: before(t),
		new: {
			Dir: t.TempDir(),
		},
		old: {
			Dir: t.TempDir(),
		},
	}
	full := os.Getenv("P11_SAME_FULL") != ""
	each, generated := 4, 60

	if full {
		each, generated = 1, 3_000
	}

	// The example programs, each file as a program, with the folder of l3/programs it is under as its root.
	inputs := []string{
		"",
		"a b a",
		"the cat saw The dog; the end.",
		`{"a": [1, 2.5, "x\u00e9"], "b": {}}`,
		"[1,\n 2,\n x]",
		"ÉCOLE école 日本語 😀",
		"\xff",
	}

	if err := filepath.WalkDir(l3Programs, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".l3" {
			return err
		}

		root := filepath.Clean(l3Programs)
		if strings.HasPrefix(path, filepath.Join(root, "behaviour")+string(filepath.Separator)) {
			root = filepath.Join(root, "behaviour")
		}

		name, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		s.compare(path, FileLoader(root), filepath.ToSlash(name), inputs)

		return nil
	}); err != nil {
		t.Fatal(err)
	}

	for _, p := range []struct {
		name string
		input []byte
	}{
		{
			name: "words",
			input: wordsInput(),
		},
		{
			name: "json",
			input: jsonInput(),
		},
	} {
		s.compare(p.name+" on a long input", FileLoader(l3Programs), p.name+".l3", {string(p.input[:20_000]), string(p.input)})
	}

	// The game on the commands kept beside it, a game won and a game lost, each with its seed.
	for _, g := range []struct {
		name, seed string
	}{
		{
			name: "win.txt",
			seed: "5",
		},
		{
			name: "sample.txt",
			seed: "3",
		},
	} {
		b, err := os.ReadFile(l3Programs + "game/" + g.name)
		if err != nil {
			t.Fatal(err)
		}

		s.compareWith("game on "+g.name, FileLoader(l3Programs), "game.l3", g.seed, {string(b)})
	}

	corpus := l3Corpus(t)

	for _, file := range sortedKeys(corpus) {
		for i, c := range corpus[file] {
			// The behaviour of programs is all taken; of the refusals, some.
			if c.File != "" {
				s.compare(fmt.Sprintf("%s case %d", file, i+1), FileLoader(filepath.Dir(c.File)), filepath.Base(c.File), {c.In})
			} else if i%each == 0 || strings.HasPrefix(c.Out, "accepted") {
				s.compare(fmt.Sprintf("%s case %d %q", file, i+1, c.Src), l3Loader(c.Src), "a.l3", {c.In})
			}
		}
	}

	typed := &l3Typed{
		r: rand.New(rand.NewPCG(41, 42)),
	}
	grammar := l3Generator{rand.New(rand.NewPCG(43, 44))}
	r := rand.New(rand.NewPCG(45, 46))

	for i := range generated {
		typed.wrong = []int{0, 0, 3, 10, 40}[i%5]
		text := typed.program()

		s.compare(fmt.Sprintf("typed %d %q", i, text), l3Loader(text), "a.l3", nil)

		text = grammar.program()

		s.compare(fmt.Sprintf("grammar %d %q", i, text), l3Loader(text), "a.l3", nil)

		text = mutate(r, text)

		s.compare(fmt.Sprintf("grammar %d mutated %q", i, text), l3Loader(text), "a.l3", nil)
	}

	s.workers.wait()
	t.Logf("%d programs the same, %d of them accepted; %d tests or runs of main left out, which fuel, time, depth the cons of a Str, a definition that ends in match, chains of comparisons, checks, alternatives that differ in one part, is with a pattern that every value matches, marks on fields, conditions under one pattern, the names of constructors, the type of main or how brackets are written set apart", s.compared, s.accepted, s.apart)

	if s.accepted < generated/3 {
		t.Errorf("only %d accepted programs are compared", s.accepted)
	}
}
