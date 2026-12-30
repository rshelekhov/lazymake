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
	// &: and &:: group the names before the separator.
	names = strings.TrimSuffix(line[:i], "&")
	// nextField handles spaces between names, including trailing blanks.
	// Keep escaped trailing spaces and Unicode bytes that are part of a name.
	return strings.TrimLeft(foldLines(names), " \t"), rhs, true
}

// nextField keeps escaped whitespace and the arguments of Make functions
// together on both sides of a rule.
func nextField(s, delimiters string) (field, rest string) {
	if i := separator(s, delimiters); i >= 0 {
		return s[:i], strings.TrimLeft(s[i:], " \t")
	}
	return s, ""
}

// An equals sign in a later prerequisite does not turn the entire rule
// into a target-specific variable assignment.
func isAssignment(s string) bool {
	i := separator(s, "=;#")
	if i < 0 || s[i] != '=' {
		return false
	}
	left := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(s[:i]), ":+?!"))
	// In "target:VAR=value" the assignment starts after the rule header.
	if separator(left, ":") >= 0 {
		return false
	}
	for left != "" {
		name, rest := nextField(left, " \t")
		if rest == "" {
			return true
		}
		switch name {
		case "private", "override", "export", "unexport":
			left = rest
		default:
			return false
		}
	}
	return false
}

func foldLines(s string) string {
	return strings.ReplaceAll(s, "\\\n", " ")
}

func unescapeName(s string) string {
	return nameEscapes.Replace(CanonicalName(s))
}

// CanonicalName removes leading current-directory components without
// resolving paths, symlinks or Make expressions.
func CanonicalName(s string) string {
	for len(s) > 2 && strings.HasPrefix(s, "./") {
		s = strings.TrimLeft(s[2:], "/")
	}
	return s
}

var (
	nameEscapes      = strings.NewReplacer(`\#`, "#", `\;`, ";", `\ `, " ", "\\\t", "\t", `\:`, ":", `\|`, "|", `\=`, "=")
	defineStart      = regexp.MustCompile(`^(?:(?:override|export|private)[ \t]+)*define[ \t]+([^ \t:=+?!]+)`)
	conditional      = regexp.MustCompile(`^(ifeq|ifneq|ifdef|ifndef|else|endif)([ \t#]|$)`)
	includeDirective = regexp.MustCompile(`^(-?include|sinclude)[ \t]+[^ \t:=#]`)
	evalCall         = regexp.MustCompile(`\$[({]eval[ \t]`)
	extraPrereqs     = regexp.MustCompile(`^(?:(?:override|export|private)[ \t]+)*\.EXTRA_PREREQS[ \t]*[:+?!]*=`)
	prefixSetting    = regexp.MustCompile(`^((?:(?:override|export|private)[ \t]+)*)\.RECIPEPREFIX[ \t]*([:+?!]*=)[ \t]*(.*)$`)
	prefixReset      = regexp.MustCompile(`^(?:override[ \t]+)?undefine[ \t]+\.RECIPEPREFIX[ \t]*(?:#.*)?$`)
	errRecipePrefix  = errors.New("cannot statically determine .RECIPEPREFIX")
)

func (p *parser) noteExpression(line string) {
	if p.inspection == nil {
		return
	}
	if i := separator(line, "#"); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, "$") || evalCall.MatchString(line) {
		p.inspection.HasDynamicRules = true
	}
	if extraPrereqs.MatchString(line) {
		p.inspection.HasExtraPrereqs = true
	}
}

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
	if strings.Contains(line, ".RECIPEPREFIX") {
		if handled, err := p.setRecipePrefix(line); handled {
			p.finishRule()
			p.noteExpression(line)
			return true, err
		}
	}
	// Variables can have directive names, e.g. "include ?= foo".
	if isAssignment(line) {
		p.noteExpression(line)
		p.finishRule()
		return true, nil
	}
	// Both branches are inspected. We cannot choose between their prefixes.
	if m := conditional.FindStringSubmatch(line); m != nil {
		switch m[1] {
		case "else":
			// Keep the current rule and nesting level for the other branch.
		case "endif":
			p.conditionalDepth = max(0, p.conditionalDepth-1)
		default:
			if p.inspection != nil {
				p.inspection.HasConditionals = true
			}
			p.conditionalDepth++
		}
		return true, nil
	}
	if includeDirective.MatchString(line) {
		if p.inspection != nil {
			p.inspection.HasIncludes = true
		}
		p.finishRule()
		return true, nil
	}
	return false, nil
}

// Refuse a computed prefix rather than accidentally publishing commands
// as targets. A literal assignment uses its first character, or resets to tab.
func (p *parser) setRecipePrefix(line string) (bool, error) {
	if prefixReset.MatchString(line) {
		if p.prefixOverride && !strings.HasPrefix(line, "override") {
			return true, nil
		}
		if p.conditionalDepth > 0 {
			return true, errRecipePrefix
		}
		p.prefix = "\t"
		p.prefixOverride = false
		return true, nil
	}
	m := prefixSetting.FindStringSubmatch(line)
	if m == nil {
		return false, nil
	}
	override := strings.Contains(m[1], "override")
	if p.prefixOverride && !override {
		return true, nil
	}
	if p.conditionalDepth > 0 || (m[2] != "=" && m[2] != ":=" && m[2] != "::=") {
		return true, errRecipePrefix
	}
	p.prefixOverride = override
	return p.applyPrefix(m[3])
}

func (p *parser) applyPrefix(value string) (bool, error) {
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
