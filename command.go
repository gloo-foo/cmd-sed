// Package command provides sed, which replaces text in each line.
package command

import (
	"bytes"

	gloo "github.com/gloo-foo/framework"
	"github.com/gloo-foo/framework/patterns"
)

const (
	// ErrUnsupportedExpression is the error of a script that is not an s command.
	ErrUnsupportedExpression gloo.Error = "sed: unsupported expression"
	// ErrIncompleteSubstitution is the error of a script without 3 delimiters.
	ErrIncompleteSubstitution gloo.Error = "sed: incomplete substitution"
	// ErrInvalidPattern is the error of a pattern that is empty or does not compile.
	ErrInvalidPattern gloo.Error = "sed: invalid pattern"
	// ErrInvalidReplacement is the error of a replacement with an unknown escape or
	// with a group that the pattern does not have.
	ErrInvalidReplacement gloo.Error = "sed: invalid replacement"
	// ErrInvalidFlags is the error of flags that are unknown, or that are there twice.
	ErrInvalidFlags gloo.Error = "sed: invalid flags"
)

// SedScript is an s command: "s/pattern/replacement/flags".
type SedScript string

// Sed replaces text in each line, as the s command of GNU "sed -E" does.
//
//   - S1: The character after the "s" is the delimiter. It is not a backslash or a
//     newline. After a backslash the delimiter is a part of the text, without the
//     backslash. In a set of the pattern, such as "[/]", it needs no backslash.
//   - S2: The pattern has the syntax of package regexp, where "\w" and "\b" are for
//     ASCII letters only. A match starts as early as possible, and from there it is as
//     long as possible.
//   - S3: In the replacement, "&" and "\0" are the match, and "\1" to "\9" are its
//     groups. "\n" is a newline and "\t" is a tab. A backslash before another letter is
//     an error. A backslash before any other character gives that character.
//   - S4: Without flags, the first match is replaced. The flag N, a number from 1, is
//     for match N. The flag "g" is for that match and each one after it. The flag "i" or
//     "I" ignores the case.
//   - S5: The flag "p" outputs a line with a replacement twice.
//   - S6: The new text of a line is cut into lines at its newlines.
//   - S7: A wrong script fails with one of the errors above, and no line is read.
func Sed(script SedScript) gloo.Command[[]byte, []byte] {
	s, err := parse(script)
	if err != nil {
		return patterns.Fail[[]byte](err)
	}
	return patterns.Expand(s.apply)
}

// apply returns the lines that take the place of line.
func (s substitution) apply(line []byte) ([][]byte, error) {
	matches := s.pattern.FindAllSubmatchIndex(line, s.flags.limit())
	if len(matches) < s.flags.first {
		return [][]byte{line}, nil
	}
	lines := bytes.Split(s.replace(line, matches[s.flags.first-1:]), []byte{'\n'})
	if s.flags.isPrinted {
		lines = append(lines, lines...)
	}
	return lines, nil
}

// replace returns line with the replacement in the place of each match.
func (s substitution) replace(line []byte, matches [][]int) []byte {
	var out []byte
	end := 0
	for _, match := range matches {
		out = append(out, line[end:match[0]]...)
		for _, part := range s.replacement {
			out = part.appendTo(out, line, match)
		}
		end = match[1]
	}
	return append(out, line[end:]...)
}

// appendTo adds the text of the part to out.
func (p part) appendTo(out, line []byte, match []int) []byte {
	if p.group == noGroup {
		return append(out, p.text...)
	}
	start, end := match[2*p.group], match[2*p.group+1]
	if start < 0 { // the group is not a part of this match
		return out
	}
	return append(out, line[start:end]...)
}
