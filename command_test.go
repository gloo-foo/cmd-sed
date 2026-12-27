package command_test

import (
	"errors"
	"regexp/syntax"
	"slices"
	"testing"

	gloo "github.com/gloo-foo/framework"

	command "github.com/gloo-foo/cmd-sed"
)

// run returns the output of a script for the given lines, and its error.
func run(t *testing.T, script command.SedScript, input ...string) ([]string, error) {
	t.Helper()
	in := make([][]byte, len(input))
	for i, line := range input {
		in[i] = []byte(line)
	}
	out, err := gloo.Collect(t.Context(), command.Sed(script).Execute(t.Context(), gloo.StreamOf(in...)))
	lines := make([]string, len(out))
	for i, line := range out {
		lines[i] = string(line)
	}
	return lines, err
}

func TestSed(t *testing.T) {
	for _, tt := range []struct {
		name   string
		script command.SedScript
		input  string
		want   []string
	}{
		{name: "S1 another delimiter", script: "s|/usr|/opt|", input: "/usr/bin", want: []string{"/opt/bin"}},
		{name: "S1 a letter", script: "sxaxbx", input: "a", want: []string{"b"}},
		{name: "S1 a long character", script: "s…a…b…", input: "a", want: []string{"b"}},
		{name: "S1 an escaped delimiter", script: `s/a\/b/c\/d/`, input: "a/b", want: []string{"c/d"}},
		{name: "S1 an escaped special delimiter", script: `s|a\|b|x|g`, input: "a|b", want: []string{"x|x"}},
		{name: "S1 an escaped &", script: `s&a&\&&`, input: "ab", want: []string{"&b"}},
		{name: "S1 an escaped digit", script: `s1a1\11`, input: "ab", want: []string{"1b"}},
		{name: "S1 an escaped n", script: `snan\nn`, input: "ab", want: []string{"nb"}},
		{name: "S1 a set", script: "s/[/]/x/", input: "a/b", want: []string{"axb"}},
		{name: "S1 an inverted set", script: "s/[^/]/x/g", input: "a/b", want: []string{"x/x"}},
		{name: "S1 a set that starts with a bracket", script: "s/[]/]/x/g", input: "a/]", want: []string{"axx"}},
		{name: "S1 a set with a class", script: "s/[[:digit:]/]/x/g", input: "a/1", want: []string{"axx"}},
		{name: "S1 a set with an escaped bracket", script: `s/[\]/]/x/g`, input: "a/]", want: []string{"axx"}},
		{name: "S1 a set with an escaped delimiter", script: `s/[\/b]/x/g`, input: "a/b", want: []string{"axx"}},
		{name: "S1 a set and a delimiter", script: "s/[a]b/x/", input: "ab", want: []string{"x"}},
		{name: "S1 two sets", script: "s/[/][/]/x/", input: "a//", want: []string{"ax"}},
		{name: "S1 an escaped open bracket", script: `s/\[/]/`, input: "a[b", want: []string{"a]b"}},
		{name: "S2 the longest match", script: "s/a|ab/x/", input: "abab", want: []string{"xab"}},
		{name: "S2 the first match", script: "s/b*/x/", input: "abb", want: []string{"xabb"}},
		{name: "S2 a start", script: "s/^a/x/g", input: "aaa", want: []string{"xaa"}},
		{name: "S2 no word boundary", script: `s/\Ba/x/g`, input: "aaa a", want: []string{"axx a"}},
		{name: "S2 an end", script: "s/a$/x/", input: "aaa", want: []string{"aax"}},
		{name: "S2 empty matches", script: "s/a*/x/g", input: "baaac", want: []string{"xbxcx"}},
		{name: "S2 invalid text", script: "s/b/x/", input: "\xffb", want: []string{"\xffx"}},
		{name: "S2 no match", script: "s/z/x/", input: "abc", want: []string{"abc"}},
		{name: "S2 an empty line", script: "s/^$/x/", input: "", want: []string{"x"}},
		{name: "S3 no replacement", script: "s/b//", input: "abc", want: []string{"ac"}},
		{name: "S3 the match", script: `s/b+/[&\0]/`, input: "abbc", want: []string{"a[bbbb]c"}},
		{name: "S3 groups", script: `s/(\w+) (\w+)/\2 \1/`, input: "hello world", want: []string{"world hello"}},
		{name: "S3 a group for each match", script: `s/(.)x/x\1/g`, input: "axbx", want: []string{"xaxb"}},
		{name: "S3 a group without a match", script: `s/a|(b)/[\1]/g`, input: "ab", want: []string{"[][b]"}},
		{name: "S3 the group 9", script: `s/(.)(.)(.)(.)(.)(.)(.)(.)(.)/\9/`, input: "abcdefghi", want: []string{"i"}},
		{name: "S3 a dollar sign", script: "s/a/$1${1}/", input: "a", want: []string{"$1${1}"}},
		{name: "S3 a tab", script: `s/a/\t/`, input: "a", want: []string{"\t"}},
		{name: "S3 other escapes", script: `s/a/\&\\\./`, input: "a", want: []string{`&\.`}},
		{name: "S3 invalid text", script: "s/a/\xff/", input: "a", want: []string{"\xff"}},
		{name: "S4 the first match", script: "s/a/x/", input: "aaa", want: []string{"xaa"}},
		{name: "S4 g", script: "s/a/x/g", input: "aaa", want: []string{"xxx"}},
		{name: "S4 a number", script: "s/a/x/2", input: "aaa", want: []string{"axa"}},
		{name: "S4 the number 1", script: "s/a/x/1", input: "aaa", want: []string{"xaa"}},
		{name: "S4 a long number", script: "s/a/x/11", input: "aaaaaaaaaaaa", want: []string{"aaaaaaaaaaxa"}},
		{name: "S4 a number after the last match", script: "s/a/x/4", input: "aaa", want: []string{"aaa"}},
		{name: "S4 a number and g", script: "s/a/x/2g", input: "aaa", want: []string{"axx"}},
		{name: "S4 g and a number", script: "s/a/x/g4", input: "aaa", want: []string{"aaa"}},
		{name: "S4 i", script: "s/a|b/x/gi", input: "AB", want: []string{"xx"}},
		{name: "S4 I", script: "s/a/x/I", input: "A", want: []string{"x"}},
		{name: "S5 p", script: "s/a/x/p", input: "abc", want: []string{"xbc", "xbc"}},
		{name: "S5 p without a replacement", script: "s/z/x/p", input: "abc", want: []string{"abc"}},
		{name: "S5 p with the same text", script: "s/a/a/p", input: "a", want: []string{"a", "a"}},
		{name: "S6 a newline", script: `s/,/\n/g`, input: "a,b,", want: []string{"a", "b", ""}},
		{name: "S6 a newline and p", script: `s/,/\n/p`, input: "a,b", want: []string{"a", "b", "a", "b"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, err := run(t, tt.script, tt.input); !slices.Equal(got, tt.want) || err != nil {
				t.Errorf("got %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestSed_Lines(t *testing.T) {
	want := []string{"xb", "b", "xa"}
	if got, err := run(t, "s/a/x/", "ab", "b", "aa"); !slices.Equal(got, want) || err != nil {
		t.Errorf("got %q, %v, want %q", got, err, want)
	}
	if got, err := run(t, "s/a/x/"); len(got) != 0 || err != nil {
		t.Errorf("got %q, %v, want no lines", got, err)
	}
}

func TestSed_WrongScripts(t *testing.T) {
	for _, tt := range []struct {
		want    error
		scripts []command.SedScript
	}{
		{want: command.ErrUnsupportedExpression, scripts: []command.SedScript{"", "s", "p", "y/a/b/", `s\a\b\`, "s\na\nb\n"}},
		{want: command.ErrIncompleteSubstitution, scripts: []command.SedScript{"s/", "s/a", "s/a/", "s/a/b", `s/a/b\/`, `s/a\/b/`, `s/a/\`, `s/a\`, "s/[/]/b"}},
		{want: command.ErrInvalidPattern, scripts: []command.SedScript{"s//x/", "s/(/x/", "s/[/x/"}},
		{want: command.ErrInvalidReplacement, scripts: []command.SedScript{`s/a/\1/`, `s/(a)/\2/`, `s/a/\U/`, `s/a/\é/`}},
		{want: command.ErrInvalidFlags, scripts: []command.SedScript{
			"s/a/b/z", "s/a/b/0", "s/a/b/gg", "s/a/b/pp", "s/a/b/1g2", "s/a/b/ ", "s/a/b/99999999999999999999", "s/a/b/c/",
		}},
	} {
		for _, script := range tt.scripts {
			if got, err := run(t, script, "a"); len(got) != 0 || !errors.Is(err, tt.want) {
				t.Errorf("S7: %q: got %q, %v, want %v", script, got, err, tt.want)
			}
		}
	}
	var cause *syntax.Error
	if _, err := run(t, "s/(/x/", "a"); !errors.As(err, &cause) {
		t.Errorf("S7: got %v, want the cause from regexp", err)
	}
}

// FuzzSed checks that each script gives an output or one of the errors.
func FuzzSed(f *testing.F) {
	for _, script := range []string{"s/a/b/", `s|(a)\|[|]|\1\n&|2gp`, "s/[]/]/x/I", `s/\`} {
		f.Add(script, "a/b|]")
	}
	f.Fuzz(func(t *testing.T, script, line string) {
		got, err := run(t, command.SedScript(script), line)
		if (len(got) == 0) != (err != nil) {
			t.Errorf("got %q, %v", got, err)
		}
	})
}
