package makefile

import (
	"errors"
	"regexp"
	"strings"
)

// separator finds an unescaped delimiter outside balanced Make references.
// No variable or function is evaluated.
func separator(s, delimiters string) int {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '$':
			if i+1 < len(s) {
				i++
				if s[i] == '(' || s[i] == '{' {
					i = referenceEnd(s, i)
				}
			}
		default:
			if strings.IndexByte(delimiters, s[i]) >= 0 {
				return i
			}
		}
	}
	return -1
}

func referenceEnd(s string, start int) int {
	open, closeChar := s[start], byte(')')
	if open == '{' {
		closeChar = '}'
	}
	depth := 1
	for i := start + 1; i < len(s); i++ {
		switch s[i] {
		case open:
			depth++
		case closeChar:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(s)
}

func splitRule(line string) (names, body string, ok bool) {
	i := separator(line, ":=#")
	if i < 0 || line[i] != ':' {
		return "", "", false
	}
	rhs := strings.TrimLeft(line[i:], ":")
	if strings.HasPrefix(rhs, "=") { // :=, ::= and :::= assignments
		return "", "", false
	}
	return strings.TrimSpace(line[:i]), rhs, true
}

func foldLines(s string) string {
	return strings.ReplaceAll(s, "\\\n", " ")
}

func unescapeName(s string) string {
	s = strings.ReplaceAll(s, `\#`, "#")
	return strings.ReplaceAll(s, `\;`, ";")
}

var (
	defineStart     = regexp.MustCompile(`^(?:(?:override|export|private)[ \t]+)*define[ \t]+([^ \t:=+?!]+)`)
	conditional     = regexp.MustCompile(`^(ifeq|ifneq|ifdef|ifndef|endif)([ \t]|$)`)
	prefixSetting   = regexp.MustCompile(`^(?:(?:override|export|private)[ \t]+)*\.RECIPEPREFIX[ \t]*([:+?!]*=)[ \t]*(.*)$`)
	prefixReset     = regexp.MustCompile(`^(?:override[ \t]+)?undefine[ \t]+\.RECIPEPREFIX[ \t]*(?:#.*)?$`)
	errRecipePrefix = errors.New("cannot statically determine .RECIPEPREFIX")
)

func (p *parser) directive(line string) (bool, error) {
	if m := defineStart.FindStringSubmatch(line); m != nil {
		if p.defineDepth == 0 && m[1] == ".RECIPEPREFIX" {
			return true, errRecipePrefix
		}
		p.finishRule()
		p.defineDepth++
		return true, nil
	}
	if p.defineDepth > 0 {
		if directive, _, _ := strings.Cut(line, "#"); strings.TrimSpace(directive) == "endef" {
			p.defineDepth--
		}
		return true, nil
	}
	// Both branches are inspected. We cannot choose between their prefixes.
	if m := conditional.FindStringSubmatch(line); m != nil {
		if m[1] == "endif" {
			p.conditionalDepth = max(0, p.conditionalDepth-1)
		} else {
			p.conditionalDepth++
		}
		return true, nil
	}
	if strings.Contains(line, ".RECIPEPREFIX") {
		return p.setRecipePrefix(foldLines(line))
	}
	return false, nil
}

// Refuse a computed prefix rather than accidentally publishing commands
// as targets. A literal assignment uses its first character, or resets to tab.
func (p *parser) setRecipePrefix(line string) (bool, error) {
	if prefixReset.MatchString(line) {
		if p.conditionalDepth > 0 {
			return true, errRecipePrefix
		}
		p.prefix = "\t"
		return true, nil
	}
	m := prefixSetting.FindStringSubmatch(line)
	if m == nil {
		return false, nil
	}
	if p.conditionalDepth > 0 || (m[1] != "=" && m[1] != ":=" && m[1] != "::=") {
		return true, errRecipePrefix
	}
	value := m[2]
	switch {
	case value == "" || value[0] == '#':
		p.prefix = "\t"
	case value[0] == '$':
		return true, errRecipePrefix
	case strings.HasPrefix(value, `\#`):
		p.prefix = "#"
	default:
		p.prefix = value[:1]
	}
	return true, nil
}
