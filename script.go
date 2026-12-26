package command

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// substitution is a script that is ready to run.
type substitution struct {
	pattern     *regexp.Regexp
	replacement []part
	flags       flags
}

// part is a part of a replacement: a text, or a group of the match.
type part struct {
	text  string
	group group
}

// group is the number of a group. The group 0 is the match.
type group int

// noGroup is the group of a part that is a text.
const noGroup group = -1

// flags are the flags of a script.
type flags struct {
	first       int // the number of the first match to replace, from 1
	isGlobal    bool
	isPrinted   bool
	isAnyCase   bool
	hasPosition bool
}

// limit is the number of matches to look for, or -1 for each match.
func (f flags) limit() int {
	if f.isGlobal {
		return -1
	}
	return f.first
}

// text is a part of a script.
type text string

// next cuts the first character from t.
func (t text) next() (character, rest text) {
	_, size := utf8.DecodeRuneInString(string(t))
	return t[:size], t[size:]
}

// parse returns the substitution of a script.
func parse(script SedScript) (substitution, error) {
	command, rest := text(script).next()
	delimiter, rest := rest.next()
	if command != "s" || slices.Contains([]text{"", "\\", "\n"}, delimiter) {
		return substitution{}, ErrUnsupportedExpression.With(nil, "script", string(script))
	}
	source, rest, err := parsePattern(rest, delimiter)
	if err != nil {
		return substitution{}, err
	}
	replacement, rest, err := parseReplacement(rest, delimiter)
	if err != nil {
		return substitution{}, err
	}
	options, err := parseFlags(rest)
	if err != nil {
		return substitution{}, err
	}
	pattern, err := compile(source, options, replacement)
	return substitution{pattern: pattern, replacement: replacement, flags: options}, err
}

// parsePattern cuts the pattern and its delimiter from t.
func parsePattern(t, delimiter text) (pattern, rest text, err error) {
	for t != "" {
		if after, isEnd := strings.CutPrefix(string(t), string(delimiter)); isEnd {
			return pattern, text(after), nil
		}
		unit := t.unit()
		t = t[len(unit):]
		if unit == "\\"+delimiter {
			unit = delimiter
		}
		pattern += unit
	}
	return "", "", ErrIncompleteSubstitution
}

// unit returns the start of a pattern: a set such as "[a-z]", an escaped character, or
// one character.
func (t text) unit() text {
	units := regexp.MustCompile(`^(?s:\[\^?\]?(\[:\w*:\]|\\.|[^\]\\])*\]|\\.|.)`)
	return text(units.FindString(string(t)))
}

// parseReplacement cuts the replacement and its delimiter from t.
func parseReplacement(t, delimiter text) (parts []part, rest text, err error) {
	for t != "" {
		var character text
		character, t = t.next()
		next := part{text: string(character), group: noGroup}
		switch character {
		case delimiter:
			return parts, t, nil
		case "&":
			next = part{}
		case "\\":
			character, t = t.next()
			if next, err = parseEscape(character, delimiter); err != nil {
				return nil, "", err
			}
		}
		parts = append(parts, next)
	}
	return nil, "", ErrIncompleteSubstitution
}

// parseEscape returns the part for a character after a backslash.
func parseEscape(character, delimiter text) (part, error) {
	r, _ := utf8.DecodeRuneInString(string(character))
	switch {
	case character == delimiter:
	case character == "n":
		character = "\n"
	case character == "t":
		character = "\t"
	case r >= '0' && r <= '9':
		return part{group: group(r - '0')}, nil
	case unicode.IsLetter(r):
		return part{}, ErrInvalidReplacement.With(nil, "escape", "\\"+string(character))
	}
	return part{text: string(character), group: noGroup}, nil
}

// parseFlags returns the flags of t, which is the end of a script.
func parseFlags(t text) (flags, error) {
	f := flags{first: 1}
	for t != "" {
		digits := len(t) - len(strings.TrimLeft(string(t), "0123456789"))
		size := max(1, digits)
		next, ok := f.with(t[:size])
		if !ok {
			return flags{}, ErrInvalidFlags.With(nil, "flags", string(t))
		}
		f, t = next, t[size:]
	}
	return f, nil
}

// with returns the flags with one more flag. It returns false if the flag is unknown,
// or is there already.
func (f flags) with(flag text) (flags, bool) {
	before := f
	switch flag {
	case "g":
		f.isGlobal = true
		return f, !before.isGlobal
	case "p":
		f.isPrinted = true
		return f, !before.isPrinted
	case "i", "I":
		f.isAnyCase = true
		return f, true
	}
	number, err := strconv.Atoi(string(flag))
	f.first, f.hasPosition = number, true
	return f, err == nil && number > 0 && !before.hasPosition
}

// compile returns the pattern of a script. It checks the groups of the replacement.
func compile(source text, options flags, replacement []part) (*regexp.Regexp, error) {
	if source == "" {
		return nil, ErrInvalidPattern.With(nil, "reason", "the pattern is empty")
	}
	if options.isAnyCase {
		source = "(?i)" + source
	}
	pattern, err := regexp.Compile(string(source))
	if err != nil {
		return nil, ErrInvalidPattern.With(err)
	}
	pattern.Longest()
	for _, p := range replacement {
		if int(p.group) > pattern.NumSubexp() {
			return nil, ErrInvalidReplacement.With(nil, "group", int(p.group))
		}
	}
	return pattern, nil
}
