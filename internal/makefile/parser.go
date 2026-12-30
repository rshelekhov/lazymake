package makefile

import (
	"bufio"
	"fmt"
	"io"
	"os"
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
	p := parser{prefix: "\t"}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		if err := p.parseLine(logicalLine(scanner)); err != nil {
			return nil, err
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading Makefile: %w", err)
	}
	p.finishRule()
	return p.targets, nil
}

type parser struct {
	targets          []Target
	current          []Target
	recipe           []string
	comment          commentInfo
	defineDepth      int
	conditionalDepth int
	prefix           string
}

// Group continuations before looking for rules. A continued recipe line
// can contain a colon and does not have to repeat the recipe prefix.
func logicalLine(scanner *bufio.Scanner) string {
	line := scanner.Text()
	var buf strings.Builder
	for (len(line)-len(strings.TrimRight(line, "\\")))%2 == 1 && scanner.Scan() {
		buf.WriteString(line)
		buf.WriteByte('\n')
		line = scanner.Text()
	}
	if buf.Len() == 0 {
		return line
	}
	buf.WriteString(line)
	return buf.String()
}

func (p *parser) finishRule() {
	for i := range p.current {
		p.current[i].Recipe = p.recipe
	}
	p.current = nil
	p.recipe = nil
	p.comment = commentInfo{}
}

func (p *parser) addRecipe(command string) {
	if len(p.current) == 0 {
		return
	}
	lines := strings.Split(command, "\n")
	for i := 1; i < len(lines); i++ {
		lines[i] = strings.TrimPrefix(lines[i], p.prefix)
	}
	p.recipe = append(p.recipe, lines...)
}

func (p *parser) parseLine(line string) error {
	if command, ok := strings.CutPrefix(line, p.prefix); ok {
		p.addRecipe(command)
		return nil
	}

	trimmed := strings.TrimSpace(line)
	if handled, err := p.directive(trimmed); handled {
		return err
	}

	if trimmed == "" {
		p.finishRule()
		return nil
	}
	if text, kind, ok := parseCommentLine(trimmed); ok {
		p.finishRule()
		p.comment = commentInfo{text: foldLines(text), commentType: kind}
		return nil
	}
	if names, body, ok := splitRule(line); ok {
		p.startRule(names, body)
	}
	return nil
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

func (p *parser) startRule(names, body string) {
	desc := p.comment
	p.finishRule()
	if strings.HasPrefix(names, ".") {
		return
	}

	var command string
	if i := separator(body, ";#="); i >= 0 {
		switch body[i] {
		case '=':
			// A target-specific assignment is not a rule with prerequisites.
			return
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
	deps := parseDependencies(foldLines(body))
	start := len(p.targets)
	for name := range strings.FieldsSeq(foldLines(names)) {
		p.targets = append(p.targets, Target{
			Name:          unescapeName(name),
			Description:   desc.text,
			CommentType:   desc.commentType,
			Dependencies:  deps,
			IsPatternRule: strings.Contains(name, "%"),
		})
	}
	p.current = p.targets[start:]
	if command != "" {
		p.addRecipe(command)
	}
}

// parseDependencies lists direct prerequisites that can be recognized
// statically. Keep expressions together so their arguments cannot turn
// into separate dependencies.
func parseDependencies(body string) []string {
	var deps []string
	for {
		body = strings.TrimLeft(body, " \t")
		if body == "" || body[0] == '|' {
			return deps
		}
		i := separator(body, " \t|")
		if i < 0 {
			i = len(body)
		}
		field := body[:i]
		body = body[i:]
		if strings.HasPrefix(field, "$") || strings.Contains(field, "%") {
			continue
		}
		// Preserve the graph's existing file-path heuristic.
		if strings.Count(field, "/") > 1 || (strings.Contains(field, "/") && strings.Contains(field, ".")) {
			continue
		}
		deps = append(deps, unescapeName(field))
	}
}
