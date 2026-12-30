package makefile

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
)

// CommentType represents the type of comment found
type CommentType int

const (
	CommentNone   CommentType = iota // No comment
	CommentSingle                    // # comment
	CommentDouble                    // ## comment (industry standard for documentation)
)

// Target represents a Makefile target
type Target struct {
	Name         string
	Description  string
	CommentType  CommentType
	Dependencies []string // List of target names this target depends on
	Recipe       []string // Recipe lines (commands to execute)

	// IsPatternRule is true for pattern rules such as `build-%` or `%.o`.
	// Make expands the `%` at invocation time, so these cannot be run
	// as-is: the caller has to substitute a concrete stem first.
	IsPatternRule bool
}

// commentInfo holds information about a comment
type commentInfo struct {
	text        string
	commentType CommentType
}

func Parse(filename string) ([]Target, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("failed to open Makefile: %w", err)
	}
	defer file.Close()
	return ParseReader(file)
}

// ParseReader inspects an already opened Makefile without evaluating it.
func ParseReader(r io.Reader) ([]Target, error) {
	p := parser{}
	if err := p.parse(r); err != nil {
		return nil, err
	}
	return p.targets, nil
}

// Inspection retains the source details needed to explain incomplete results.
// Targets include file, order-only and unevaluated prerequisites. Each recipe
// entry is one logical command, preserving its backslash-newline pairs.
type Inspection struct {
	Targets         []Target
	Declarations    []Declaration
	HasIncludes     bool
	HasConditionals bool
	HasDynamicRules bool
	HasExtraPrereqs bool
}

// Declaration keeps the owners of a shared recipe together in source order.
// Unlike the target browser, a file-wide check also needs dot-prefixed recipes.
type Declaration struct {
	Names    []string
	Commands []Command
}

// Command records the first physical line of a logical recipe command.
type Command struct {
	Line int
	Text string
}

// Bound both the input (including continued lines) and the number of records
// the scanner can produce from a compact multi-target declaration.
const (
	maxInspectionBytes = 8 << 20
	maxDeclarations    = 50000
	maxSourceFields    = 200000
)

var errSourceFields = fmt.Errorf("input exceeds the %d prerequisite and recipe limit", maxSourceFields)

// InspectReader retains logical commands and their owners in source order
// alongside the named targets used for dependency inspection.
func InspectReader(r io.Reader) (Inspection, error) {
	return inspectReader(r, true)
}

// InspectTargetsReader keeps the graph view only. Dot-prefixed recipes and
// their source locations need no storage or analysis budget for explain.
func InspectTargetsReader(r io.Reader) (Inspection, error) {
	return inspectReader(r, false)
}

func inspectReader(r io.Reader, keepDeclarations bool) (Inspection, error) {
	var result Inspection
	p := parser{inspection: &result, keepDeclarations: keepDeclarations}
	input := &io.LimitedReader{R: r, N: maxInspectionBytes + 1}
	if err := p.parse(input); err != nil {
		return Inspection{}, err
	}
	if input.N == 0 {
		return Inspection{}, fmt.Errorf("input exceeds the %d MiB inspection limit", maxInspectionBytes>>20)
	}
	result.Targets = p.targets
	return result, nil
}

func (p *parser) parse(r io.Reader) error {
	p.prefix = "\t"
	scanner := bufio.NewScanner(r)
	nextLine := 1
	for scanner.Scan() {
		p.line = nextLine
		line, count := logicalLine(scanner)
		nextLine += count
		if p.line == 1 {
			line = strings.TrimPrefix(line, "\uFEFF")
		}
		if err := p.parseLine(line); err != nil {
			return err
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("error reading Makefile: %w", err)
	}
	p.finishRule()
	return nil
}

type parser struct {
	inspection       *Inspection
	line             int
	declaration      Declaration
	keepDeclarations bool
	declared         int
	pendingSpecial   int
	targets          []Target
	current          []Target
	recipe           []string
	comment          commentInfo
	defineDepth      int
	conditionalDepth int
	prefix           string
	prefixOverride   bool
	fields           int
	inRule           bool // Also true for filtered rules and between recipe lines.
}

// Group continuations before looking for rules. A continued recipe line
// can contain a colon and does not have to repeat the recipe prefix.
func logicalLine(scanner *bufio.Scanner) (string, int) {
	line := scanner.Text()
	count := 1
	var buf strings.Builder
	for (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1 && scanner.Scan() {
		count++
		buf.WriteString(line)
		buf.WriteByte('\n')
		line = scanner.Text()
	}
	if buf.Len() == 0 {
		return line, count
	}
	buf.WriteString(line)
	return buf.String(), count
}

// Only special Make targets can be metadata. Names such as .stamp and
// .cache/output are ordinary file targets even when they have no recipe.
func specialTarget(name string) bool {
	switch name {
	case ".PHONY", ".SUFFIXES", ".DEFAULT", ".PRECIOUS", ".INTERMEDIATE",
		".NOTINTERMEDIATE", ".SECONDARY", ".SECONDEXPANSION", ".DELETE_ON_ERROR",
		".IGNORE", ".LOW_RESOLUTION_TIME", ".SILENT", ".EXPORT_ALL_VARIABLES",
		".NOTPARALLEL", ".ONESHELL", ".POSIX", ".WAIT":
		return true
	}
	return false
}

func (p *parser) finishRule() {
	if p.pendingSpecial != 0 {
		p.declaration.Names = slices.DeleteFunc(p.declaration.Names, specialTarget)
		p.pendingSpecial = 0
	}
	if len(p.declaration.Names) > 0 {
		p.inspection.Declarations = append(p.inspection.Declarations, p.declaration)
	}
	p.declaration = Declaration{}
	for i := range p.current {
		p.current[i].Recipe = p.recipe
	}
	p.current = nil
	p.recipe = nil
	p.inRule = false
	p.comment = commentInfo{}
}

func (p *parser) addRecipe(command string) error {
	p.comment = commentInfo{}
	if len(p.current) == 0 && len(p.declaration.Names) == 0 {
		return nil
	}
	if p.inspection == nil {
		lines := strings.Split(command, "\n")
		for i := 1; i < len(lines); i++ {
			lines[i] = strings.TrimPrefix(lines[i], p.prefix)
		}
		p.recipe = append(p.recipe, lines...)
		return nil
	}
	if strings.TrimSpace(command) == "" {
		return nil
	}
	if p.fields >= maxSourceFields {
		return errSourceFields
	}
	// A special target counts as an owner once it has an explicit recipe.
	if p.pendingSpecial != 0 {
		if err := p.reserveNames(p.pendingSpecial); err != nil {
			return err
		}
		p.pendingSpecial = 0
	}
	text := strings.ReplaceAll(command, "\n"+p.prefix, "\n")
	p.recipe = append(p.recipe, text)
	p.fields++
	if p.keepDeclarations {
		p.declaration.Commands = append(p.declaration.Commands, Command{Line: p.line, Text: text})
	}
	return nil
}

func (p *parser) parseLine(line string) error {
	command, prefixed := strings.CutPrefix(line, p.prefix)
	if prefixed && (p.inRule || p.defineDepth != 0) {
		return p.addRecipe(command)
	}

	// Fold directives separately. Inline recipes must retain the original
	// backslash-newline pair until safety matching.
	trimmed := strings.TrimSpace(foldLines(line))
	if handled, err := p.directive(trimmed); handled {
		return err
	}
	if prefixed && p.prefix == "\t" {
		// A prefixed command without a collected rule must not leak into list.
		p.comment = commentInfo{}
		return nil
	}

	if trimmed == "" {
		p.separatorLine()
		return nil
	}
	if text, kind, ok := parseCommentLine(trimmed); ok {
		p.separatorLine()
		p.comment = commentInfo{text: text, commentType: kind}
		return nil
	}
	if names, body, ok := splitRule(line); ok {
		if p.inspection != nil && strings.Contains(names, "$") {
			p.inspection.HasDynamicRules = true
		}
		return p.startRule(names, body)
	}
	p.noteExpression(trimmed)
	p.finishRule()
	return nil
}

// Make permits comments and blank lines between commands of the same
// recipe. Keep collecting them for inspection without changing TUI parsing.
func (p *parser) separatorLine() {
	if p.inspection == nil {
		inRule := p.inRule
		p.finishRule()
		p.inRule = inRule
	} else {
		p.comment = commentInfo{}
	}
}

// parseCommentLine checks if a line is a comment and extracts it
func parseCommentLine(trimmed string) (text string, commentType CommentType, found bool) {
	// Check for ## comment (takes priority)
	if comment, ok := strings.CutPrefix(trimmed, "##"); ok {
		return strings.TrimSpace(comment), CommentDouble, true
	}

	// Check for # comment
	if comment, ok := strings.CutPrefix(trimmed, "#"); ok {
		return strings.TrimSpace(comment), CommentSingle, true
	}

	return "", CommentNone, false
}

func (p *parser) startRule(names, body string) error {
	desc := p.comment
	p.finishRule()
	folded := foldLines(body)
	if isAssignment(folded) {
		p.noteExpression(folded)
		return nil
	}
	p.inRule = true

	var command string
	if i := separator(body, ";#"); i >= 0 {
		switch body[i] {
		case ';':
			command = strings.TrimLeft(body[i+1:], " \t")
		case '#':
			// A documentation comment takes priority over an earlier single #.
			comment := body[i:]
			if doc := strings.Index(comment, "##"); doc >= 0 {
				comment = comment[doc:]
			}
			if text, kind, _ := parseCommentLine(comment); text != "" {
				desc = commentInfo{text: foldLines(text), commentType: kind}
			}
		}
		body = body[:i]
	}
	body = foldLines(body)
	if p.inspection != nil && evalCall.MatchString(body) {
		p.inspection.HasDynamicRules = true
	}
	deps, err := p.parseDependencies(body)
	if err != nil {
		return err
	}
	p.fields += len(deps)
	if err := p.addNames(names, desc, deps); err != nil {
		return err
	}
	if command != "" {
		return p.addRecipe(command)
	}
	return nil
}

func (p *parser) reserveNames(n int) error {
	if p.declared+n > maxDeclarations {
		return fmt.Errorf("input exceeds the %d declaration limit", maxDeclarations)
	}
	p.declared += n
	return nil
}

func (p *parser) addNames(names string, desc commentInfo, deps []string) error {
	start := len(p.targets)
	seen := make(map[string]bool)
	for names != "" {
		var name string
		name, names = nextField(names, " \t")
		name = unescapeName(name)
		dot := strings.HasPrefix(name, ".")
		if name == "" || seen[name] || (dot && !p.keepDeclarations) {
			continue
		}
		if p.inspection != nil {
			if specialTarget(name) {
				p.pendingSpecial++
			} else if err := p.reserveNames(1); err != nil {
				return err
			}
		}
		if p.keepDeclarations {
			p.declaration.Names = append(p.declaration.Names, name)
		}
		seen[name] = true
		if dot {
			continue
		}
		p.targets = append(p.targets, Target{
			Name:          name,
			Description:   desc.text,
			CommentType:   desc.commentType,
			Dependencies:  deps,
			IsPatternRule: strings.Contains(name, "%"),
		})
	}
	p.current = p.targets[start:]
	return nil
}

// parseDependencies lists direct prerequisites that can be recognized
// statically. Keep expressions together so their arguments cannot turn
// into separate dependencies.
func (p *parser) parseDependencies(body string) ([]string, error) {
	inspect := p.inspection != nil
	var deps []string
	for {
		body = strings.TrimLeft(body, " \t")
		if body == "" || (!inspect && body[0] == '|') {
			return deps, nil
		}
		if body[0] == '|' {
			body = body[1:]
			continue
		}
		if inspect && p.fields+len(deps) >= maxSourceFields {
			if p.fields != 0 {
				return nil, errSourceFields
			}
			return nil, fmt.Errorf("input exceeds the %d prerequisite limit", maxSourceFields)
		}
		var field string
		field, body = nextField(body, " \t|")
		field = unescapeName(field)
		if !inspect && skipDependency(field) {
			continue
		}
		deps = append(deps, field)
	}
}

// Preserve the graph's existing file-path and expression heuristics.
func skipDependency(field string) bool {
	return strings.HasPrefix(field, "$") || strings.Contains(field, "%") ||
		strings.Count(field, "/") > 1 || (strings.Contains(field, "/") && strings.Contains(field, "."))
}
