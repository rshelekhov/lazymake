package makefile

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestParseSeparatesInlineRecipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Makefile")
	content := "## Publish\npublish: prep; @echo secret # private\n\t@echo done\ntest: ## Test; with coverage\n"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	targets, err := Parse(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 2 {
		t.Fatalf("got %d targets, want 2", len(targets))
	}
	if targets[0].Description != "Publish" || !slices.Equal(targets[0].Dependencies, []string{"prep"}) ||
		!slices.Equal(targets[0].Recipe, []string{"@echo secret # private", "@echo done"}) {
		t.Errorf("unexpected inline recipe or metadata: %+v", targets[0])
	}
	if targets[1].Description != "Test; with coverage" || len(targets[1].Recipe) != 0 {
		t.Errorf("semicolon in comment started a recipe: %+v", targets[1])
	}
}

func TestParse(t *testing.T) {
	// Create a temporary test Makefile
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `.PHONY: all build test clean

# Single hash comment
build:
	@echo "Building..."

## Double hash comment (industry standard)
test:
	@echo "Testing..."

clean: ## Inline double hash comment
	@echo "Cleaning..."

run: # Inline single hash comment
	@echo "Running..."

## Preceding double hash
format:
	@echo "Formatting..."

install: ## Inline override
	@echo "Installing..."

no-comment:
	@echo "No comment..."

all: build test ## Inline after deps
	@echo "All done!"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Test cases
	tests := []struct {
		name         string
		expectedDesc string
		expectedType CommentType
	}{
		{"build", "Single hash comment", CommentSingle},
		{"test", "Double hash comment (industry standard)", CommentDouble},
		{"clean", "Inline double hash comment", CommentDouble},
		{"run", "Inline single hash comment", CommentSingle},
		{"format", "Preceding double hash", CommentDouble},
		{"install", "Inline override", CommentDouble},
		{"no-comment", "", CommentNone},
		{"all", "Inline after deps", CommentDouble},
	}

	// Create a map for easier lookup
	targetMap := make(map[string]Target)
	for _, target := range targets {
		targetMap[target.Name] = target
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, found := targetMap[tt.name]
			if !found {
				t.Errorf("Target %s not found", tt.name)
				return
			}

			if target.Description != tt.expectedDesc {
				t.Errorf("Target %s: expected description %q, got %q",
					tt.name, tt.expectedDesc, target.Description)
			}

			if target.CommentType != tt.expectedType {
				t.Errorf("Target %s: expected comment type %v, got %v",
					tt.name, tt.expectedType, target.CommentType)
			}
		})
	}
}

func TestParseInlineCommentPriority(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Test that inline comments override preceding comments
	content := `## Preceding comment
target: ## Inline comment
	@echo "test"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(targets) != 1 {
		t.Fatalf("Expected 1 target, got %d", len(targets))
	}

	target := targets[0]
	if target.Description != "Inline comment" {
		t.Errorf("Expected inline comment to override, got %q", target.Description)
	}

	if target.CommentType != CommentDouble {
		t.Errorf("Expected CommentDouble, got %v", target.CommentType)
	}
}

func TestParseMultipleTargets(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Test multiple targets on one line
	content := `## Build and test
build test: ## Inline comment
	@echo "test"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(targets) != 2 {
		t.Fatalf("Expected 2 targets, got %d", len(targets))
	}

	// Both targets should have the inline comment
	for _, target := range targets {
		if target.Description != "Inline comment" {
			t.Errorf("Target %s: expected inline comment, got %q",
				target.Name, target.Description)
		}
		if target.CommentType != CommentDouble {
			t.Errorf("Target %s: expected CommentDouble, got %v",
				target.Name, target.CommentType)
		}
	}
}

func TestParseRecipeLinesWithColons(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Test that recipe lines containing colons are not parsed as targets
	// This was a bug where recipe lines like '@echo "foo: bar"' were parsed as targets
	content := `release: ## Create a release
	@echo "To create a release:"
	@echo "1. Create and push a tag: git tag -a v0.1.0"
	@echo "2. Push the tag: git push origin v0.1.0"

build: ## Build the app
	go build -o app
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 2 targets: release and build
	if len(targets) != 2 {
		t.Fatalf("Expected 2 targets, got %d", len(targets))
	}

	// Verify the target names are correct
	expectedTargets := map[string]bool{"release": false, "build": false}
	for _, target := range targets {
		if _, expected := expectedTargets[target.Name]; expected {
			expectedTargets[target.Name] = true
		} else {
			t.Errorf("Unexpected target found: %s", target.Name)
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %s not found", name)
		}
	}
}

// TestParseDependencies tests the new dependency extraction feature
func TestParseDependencies(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Create a Makefile with various dependency patterns
	content := `
# Simple dependencies
build: deps compile ## Build the project
	@go build

compile: ## Compile source
	@go build -o bin/app

deps: ## Install dependencies
	@go mod download

# Chained dependencies
test: build ## Run tests
	@go test ./...

# Multiple dependencies
all: deps build test ## Do everything
	@echo "Done!"

# No dependencies
clean: ## Clean build files
	@rm -rf bin/

# Pattern rule (should be ignored)
%.o: %.c ## Pattern rule
	@gcc -c $< -o $@

# Order-only prerequisites
order: normal-dep | order-only-dep ## Order-only test
	@echo "test"

# Variables (should be ignored)
var-test: $(DEPS) real-dep ## With variable
	@echo "test"

# File paths (should be filtered)
file-dep: src/main.go regular-target ## File and target mix
	@echo "test"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Create map for easier lookup
	targetMap := make(map[string]Target)
	for _, target := range targets {
		targetMap[target.Name] = target
	}

	// Test cases for dependency extraction
	tests := []struct {
		name         string
		expectedDeps []string
	}{
		{"build", []string{"deps", "compile"}},
		{"compile", nil}, // No dependencies
		{"deps", nil},
		{"test", []string{"build"}},
		{"all", []string{"deps", "build", "test"}},
		{"clean", nil},
		{"order", []string{"normal-dep"}},        // Order-only deps filtered out
		{"var-test", []string{"real-dep"}},       // Variables filtered out
		{"file-dep", []string{"regular-target"}}, // Complex file paths filtered
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, found := targetMap[tt.name]
			if !found {
				t.Errorf("Target %s not found", tt.name)
				return
			}

			// Check dependency count
			if len(target.Dependencies) != len(tt.expectedDeps) {
				t.Errorf("Target %s: expected %d dependencies, got %d: %v",
					tt.name, len(tt.expectedDeps), len(target.Dependencies), target.Dependencies)
				return
			}

			// Check each dependency
			for i, expectedDep := range tt.expectedDeps {
				if target.Dependencies[i] != expectedDep {
					t.Errorf("Target %s: expected dependency[%d]=%s, got %s",
						tt.name, i, expectedDep, target.Dependencies[i])
				}
			}
		})
	}
}

// TestParseDependenciesWithComments verifies dependencies are extracted correctly
// even when there are inline comments
func TestParseDependenciesWithComments(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// The tricky part is separating dependencies from comments
	// "build: dep1 dep2 ## Comment" -> deps are ["dep1", "dep2"], not including the comment
	content := `
target1: dep1 dep2 ## Inline comment after deps
	@echo "test"

target2: dep3 # Single hash comment
	@echo "test"

target3: dep4 dep5
	@echo "test"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	targetMap := make(map[string]Target)
	for _, target := range targets {
		targetMap[target.Name] = target
	}

	// Test that comments don't interfere with dependency extraction
	tests := []struct {
		name         string
		expectedDeps []string
	}{
		{"target1", []string{"dep1", "dep2"}},
		{"target2", []string{"dep3"}},
		{"target3", []string{"dep4", "dep5"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target := targetMap[tt.name]

			if len(target.Dependencies) != len(tt.expectedDeps) {
				t.Errorf("Expected %d deps, got %d: %v",
					len(tt.expectedDeps), len(target.Dependencies), target.Dependencies)
				return
			}

			for i, expected := range tt.expectedDeps {
				if target.Dependencies[i] != expected {
					t.Errorf("Dependency[%d]: expected %s, got %s",
						i, expected, target.Dependencies[i])
				}
			}
		})
	}
}

// TestParseRecipes tests recipe extraction functionality
func TestParseRecipes(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Use explicit tabs for recipe lines
	content := "## Build the app\n" +
		"build:\n" +
		"\tgo build -o app\n" +
		"\tchmod +x app\n" +
		"\n" +
		"## Run tests\n" +
		"test:\n" +
		"\tgo test ./...\n" +
		"\n" +
		"## Clean build artifacts\n" +
		"clean:\n" +
		"\trm -rf build/\n" +
		"\trm -f app\n" +
		"\n" +
		"## Single line recipe\n" +
		"single:\n" +
		"\techo \"one command\"\n" +
		"\n" +
		"## Meta-target with no recipe\n" +
		"all: build test\n" +
		"\n" +
		"## Recipe with special characters\n" +
		"special:\n" +
		"\t@echo \"Testing: special\"\n" +
		"\techo 'single quotes'\n" +
		"\techo \"double quotes\"\n"

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	targetMap := make(map[string]Target)
	for _, target := range targets {
		targetMap[target.Name] = target
	}

	tests := []struct {
		name           string
		expectedRecipe []string
	}{
		{
			name: "build",
			expectedRecipe: []string{
				"go build -o app",
				"chmod +x app",
			},
		},
		{
			name: "test",
			expectedRecipe: []string{
				"go test ./...",
			},
		},
		{
			name: "clean",
			expectedRecipe: []string{
				"rm -rf build/",
				"rm -f app",
			},
		},
		{
			name: "single",
			expectedRecipe: []string{
				`echo "one command"`,
			},
		},
		{
			name:           "all",
			expectedRecipe: nil, // Meta-target with no recipe
		},
		{
			name: "special",
			expectedRecipe: []string{
				`@echo "Testing: special"`,
				`echo 'single quotes'`,
				`echo "double quotes"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			target, found := targetMap[tt.name]
			if !found {
				t.Errorf("Target %s not found", tt.name)
				return
			}

			if len(target.Recipe) != len(tt.expectedRecipe) {
				t.Errorf("Target %s: expected %d recipe lines, got %d\nExpected: %v\nGot: %v",
					tt.name, len(tt.expectedRecipe), len(target.Recipe), tt.expectedRecipe, target.Recipe)
				return
			}

			for i, expected := range tt.expectedRecipe {
				if target.Recipe[i] != expected {
					t.Errorf("Target %s recipe[%d]: expected %q, got %q",
						tt.name, i, expected, target.Recipe[i])
				}
			}
		})
	}
}

// TestParseMultiTargetRecipe tests that multiple targets on one line share the same recipe
func TestParseMultiTargetRecipe(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Use explicit tabs (cannot rely on editor tab settings with backticks)
	content := "## Build and install\n" +
		"build install: ## Both targets share the recipe\n" +
		"\tgo build -o app\n" +
		"\tcp app /usr/local/bin\n" +
		"\n" +
		"## Separate targets\n" +
		"separate1:\n" +
		"\techo \"first\"\n" +
		"\n" +
		"separate2:\n" +
		"\techo \"second\"\n"

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	targetMap := make(map[string]Target)
	for _, target := range targets {
		targetMap[target.Name] = target
	}

	// Both build and install should have the same recipe
	buildTarget := targetMap["build"]
	installTarget := targetMap["install"]

	expectedRecipe := []string{
		"go build -o app",
		"cp app /usr/local/bin",
	}

	if len(buildTarget.Recipe) != len(expectedRecipe) {
		t.Errorf("build: expected %d recipe lines, got %d", len(expectedRecipe), len(buildTarget.Recipe))
	}

	if len(installTarget.Recipe) != len(expectedRecipe) {
		t.Errorf("install: expected %d recipe lines, got %d", len(expectedRecipe), len(installTarget.Recipe))
	}

	for i, expected := range expectedRecipe {
		if buildTarget.Recipe[i] != expected {
			t.Errorf("build recipe[%d]: expected %q, got %q", i, expected, buildTarget.Recipe[i])
		}
		if installTarget.Recipe[i] != expected {
			t.Errorf("install recipe[%d]: expected %q, got %q", i, expected, installTarget.Recipe[i])
		}
	}

	// separate1 and separate2 should have different recipes
	separate1 := targetMap["separate1"]
	separate2 := targetMap["separate2"]

	if len(separate1.Recipe) != 1 || separate1.Recipe[0] != `echo "first"` {
		t.Errorf("separate1 has wrong recipe: %v", separate1.Recipe)
	}

	if len(separate2.Recipe) != 1 || separate2.Recipe[0] != `echo "second"` {
		t.Errorf("separate2 has wrong recipe: %v", separate2.Recipe)
	}
}

// TestParseRecipeWithVariables tests recipes containing variables
func TestParseRecipeWithVariables(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := "VAR = value\n\n" +
		"target:\n" +
		"\techo $(VAR)\n" +
		"\techo ${VAR}\n" +
		"\techo $$VAR\n"

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(targets) != 1 {
		t.Fatalf("Expected 1 target, got %d", len(targets))
	}

	target := targets[0]
	expectedRecipe := []string{
		"echo $(VAR)",
		"echo ${VAR}",
		"echo $$VAR",
	}

	if len(target.Recipe) != len(expectedRecipe) {
		t.Errorf("Expected %d recipe lines, got %d", len(expectedRecipe), len(target.Recipe))
	}

	for i, expected := range expectedRecipe {
		if target.Recipe[i] != expected {
			t.Errorf("Recipe[%d]: expected %q, got %q", i, expected, target.Recipe[i])
		}
	}
}

// TestParseRecipeSeparation tests that recipes are correctly separated by empty lines and comments
func TestParseRecipeSeparation(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := "target1:\n" +
		"\techo \"first\"\n" +
		"\n" +
		"target2:\n" +
		"\techo \"second\"\n" +
		"\n" +
		"# Comment between targets\n" +
		"target3:\n" +
		"\techo \"third\"\n" +
		"\n" +
		"## Documentation comment\n" +
		"target4:\n" +
		"\techo \"fourth\"\n"

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	if len(targets) != 4 {
		t.Fatalf("Expected 4 targets, got %d", len(targets))
	}

	expected := map[string][]string{
		"target1": {`echo "first"`},
		"target2": {`echo "second"`},
		"target3": {`echo "third"`},
		"target4": {`echo "fourth"`},
	}

	for _, target := range targets {
		expectedRecipe := expected[target.Name]
		if len(target.Recipe) != len(expectedRecipe) {
			t.Errorf("Target %s: expected %d recipe lines, got %d: %v",
				target.Name, len(expectedRecipe), len(target.Recipe), target.Recipe)
			continue
		}

		for i, exp := range expectedRecipe {
			if target.Recipe[i] != exp {
				t.Errorf("Target %s recipe[%d]: expected %q, got %q",
					target.Name, i, exp, target.Recipe[i])
			}
		}
	}
}

// TestParseVariableAssignments tests that variable assignments are not parsed as targets
func TestParseVariableAssignments(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// Test all common variable assignment operators
	content := `# Variable assignments (should NOT be parsed as targets)
BINARY_NAME := lazymake
VERSION = 1.0.0
GOFLAGS ?= -v -race
LDFLAGS += -ldflags "-X main.version=$(VERSION)"
BUILD_DIR = ./bin

# Real targets (should be parsed)
build: ## Build the app
	go build -o $(BINARY_NAME)

test: ## Run tests
	go test ./...
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only parse "build" and "test" as targets
	// Variables should be ignored
	expectedTargets := map[string]bool{
		"build": false,
		"test":  false,
	}

	// Variables that should NOT be parsed as targets
	forbiddenTargets := []string{
		"BINARY_NAME",
		"VERSION",
		"GOFLAGS",
		"LDFLAGS",
		"BUILD_DIR",
	}

	for _, target := range targets {
		// Check if this is an expected target
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		} else {
			// Check if this is a forbidden variable name
			for _, forbidden := range forbiddenTargets {
				if target.Name == forbidden {
					t.Errorf("Variable assignment %q was incorrectly parsed as a target", forbidden)
				}
			}
		}
	}

	// Verify all expected targets were found
	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}

	// Verify we have exactly 2 targets
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d. Targets: %v", len(targets), getTargetNames(targets))
	}
}

// Helper function to get target names for debugging
func getTargetNames(targets []Target) []string {
	names := make([]string, len(targets))
	for i, t := range targets {
		names[i] = t.Name
	}
	return names
}

// TestParseDefineBlock tests that content inside define blocks is skipped
func TestParseDefineBlock(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `## Real target before define
build: ## Build the app
	go build

define FAKE_TEMPLATE
fake-target: fake-dep
	@echo "This is not a real target"
another-fake: dep1 dep2
	@echo "Neither is this"
endef

## Real target after define
test: ## Run tests
	go test ./...
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 2 real targets, not the fake ones inside define
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d: %v", len(targets), getTargetNames(targets))
	}

	expectedTargets := map[string]bool{"build": false, "test": false}
	forbiddenTargets := []string{"fake-target", "another-fake"}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		}
		for _, forbidden := range forbiddenTargets {
			if target.Name == forbidden {
				t.Errorf("Define block content %q was incorrectly parsed as a target", forbidden)
			}
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

// TestParseDefineWithOperator tests define blocks with various operators
func TestParseDefineWithOperator(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `real-target: ## Real target
	@echo "real"

define VAR =
fake1: dep
	@echo "fake"
endef

define VAR2 :=
fake2: dep
	@echo "fake"
endef

define VAR3 +=
fake3: dep
	@echo "fake"
endef

another-real: ## Another real target
	@echo "another"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 2 real targets
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d: %v", len(targets), getTargetNames(targets))
	}

	expectedTargets := map[string]bool{"real-target": false, "another-real": false}
	forbiddenTargets := []string{"fake1", "fake2", "fake3"}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		}
		for _, forbidden := range forbiddenTargets {
			if target.Name == forbidden {
				t.Errorf("Define block content %q was incorrectly parsed as a target", forbidden)
			}
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

// TestParseNestedDefineBlocks tests correct handling of nested define/endef pairs
func TestParseNestedDefineBlocks(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `real1: ## First real
	@echo "real1"

define OUTER
fake-outer: dep
	@echo "outer"

define INNER
fake-inner: dep
	@echo "inner"
endef

still-fake: ## Still inside outer
	@echo "fake"
endef

real2: ## Second real
	@echo "real2"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 2 real targets
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d: %v", len(targets), getTargetNames(targets))
	}

	expectedTargets := map[string]bool{"real1": false, "real2": false}
	forbiddenTargets := []string{"fake-outer", "fake-inner", "still-fake"}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		}
		for _, forbidden := range forbiddenTargets {
			if target.Name == forbidden {
				t.Errorf("Nested define block content %q was incorrectly parsed as a target", forbidden)
			}
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

// TestParseDefineWithDynamicTargets reproduces issue #21 scenario
func TestParseDefineWithDynamicTargets(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	// This reproduces the exact pattern from issue #21
	content := `## Project targets
all: build ## Build everything
	@echo "done"

build: ## Build the app
	@go build

# Dynamic target generation macro
define make-target
$(strip $1): $$(addprefix $$(dir $$@),$2)
	$$(call run-recipe,$3)
endef

# Another macro with colons
define check-var
$(if $1,,$(error $2: variable is required))
endef

test: ## Run tests
	@go test ./...
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 3 real targets: all, build, test
	expectedTargets := map[string]bool{"all": false, "build": false, "test": false}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		} else {
			t.Errorf("Unexpected target found: %q (likely from define block)", target.Name)
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}

	if len(targets) != 3 {
		t.Errorf("Expected 3 targets, got %d: %v", len(targets), getTargetNames(targets))
	}
}

// TestParseDefineWhitespaceVariations tests various whitespace around define
func TestParseDefineWhitespaceVariations(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `real1: ## Real target
	@echo "real"

define   SPACED_NAME
fake1: dep
	@echo "fake"
endef

define	TABBED
fake2: dep
	@echo "fake"
endef

  define INDENTED_DEFINE
fake3: dep
	@echo "fake"
endef

real2: ## Another real
	@echo "real"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	expectedTargets := map[string]bool{"real1": false, "real2": false}
	forbiddenTargets := []string{"fake1", "fake2", "fake3"}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		}
		for _, forbidden := range forbiddenTargets {
			if target.Name == forbidden {
				t.Errorf("Define block content %q was incorrectly parsed as a target", forbidden)
			}
		}
	}

	// real1 and real2 should exist
	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

// TestParseEmptyDefineBlock tests empty and whitespace-only define blocks
func TestParseEmptyDefineBlock(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `real1: ## Before empty define
	@echo "real1"

define EMPTY
endef

define WHITESPACE



endef

define COMMENTS_ONLY
# Just a comment
## Another comment
endef

real2: ## After empty defines
	@echo "real2"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should have exactly 2 targets
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d: %v", len(targets), getTargetNames(targets))
	}

	expectedTargets := map[string]bool{"real1": false, "real2": false}
	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

// TestParseDefineWithColons tests that colons in define content don't become targets
func TestParseDefineWithColons(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `real-target: ## Real target
	@echo "real"

define MESSAGE
Build status: complete
Error: none
Warning: 0
foo: bar: baz
endef

define RULE_TEMPLATE
$(1): $(2)
	@echo "Building $$@"
	@echo "Dependencies: $$^"
endef

another-real: ## Another real target
	@echo "another"
`

	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	// Should only have 2 real targets
	if len(targets) != 2 {
		t.Errorf("Expected 2 targets, got %d: %v", len(targets), getTargetNames(targets))
	}

	expectedTargets := map[string]bool{"real-target": false, "another-real": false}

	for _, target := range targets {
		if _, ok := expectedTargets[target.Name]; ok {
			expectedTargets[target.Name] = true
		} else {
			t.Errorf("Unexpected target found: %q (likely from define block)", target.Name)
		}
	}

	for name, found := range expectedTargets {
		if !found {
			t.Errorf("Expected target %q not found", name)
		}
	}
}

func TestParsePatternRules(t *testing.T) {
	tmpDir := t.TempDir()
	testFile := filepath.Join(tmpDir, "Makefile")

	content := `.PHONY: build

build: ## Build everything
	go build ./...

build-%: ## Build one module
	go build ./cmd/$*

%.o: %.c
	cc -c $< -o $@
`
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatalf("Failed to create test file: %v", err)
	}

	targets, err := Parse(testFile)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}

	want := map[string]bool{"build": false, "build-%": true, "%.o": true}
	if len(targets) != len(want) {
		t.Fatalf("expected %d targets, got %v", len(want), getTargetNames(targets))
	}
	for _, target := range targets {
		isPattern, ok := want[target.Name]
		if !ok {
			t.Errorf("unexpected target %q", target.Name)
			continue
		}
		if target.IsPatternRule != isPattern {
			t.Errorf("%s: IsPatternRule = %v, want %v", target.Name, target.IsPatternRule, isPattern)
		}
		if target.Name == "%.o" && len(target.Dependencies) != 0 {
			t.Errorf("%%.o: pattern prerequisites should not become graph dependencies, got %v", target.Dependencies)
		}
		if target.Name == "build-%" && len(target.Recipe) != 1 {
			t.Errorf("build-%%: expected 1 recipe line, got %v", target.Recipe)
		}
	}
}
