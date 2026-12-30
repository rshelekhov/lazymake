package cli

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rshelekhov/lazymake/internal/makefile"
)

func TestTextListEscapesTerminalControls(t *testing.T) {
	var out strings.Builder
	targets := []makefile.Target{{Name: "test", Description: "red\x1b[31m"}}
	if err := writeTextList(&out, targets); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), `"test  red\x1b[31m"`+"\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestListSchemaV1(t *testing.T) {
	tests := []struct {
		name    string
		targets []makefile.Target
		want    string
	}{
		{
			name: "empty",
			want: `{"schema_version":1,"makefile":"Makefile","targets":[]}`,
		},
		{
			name: "only public fields in declaration order",
			targets: []makefile.Target{
				{
					Name:         "test",
					Description:  "Run tests",
					CommentType:  makefile.CommentDouble,
					Dependencies: []string{"generate", "build"},
					Recipe:       []string{"secret"},
				},
				{Name: "build-%", IsPatternRule: true},
			},
			want: `{"schema_version":1,"makefile":"Makefile","targets":[` +
				`{"name":"test","description":"Run tests","dependencies":["generate","build"],"is_pattern_rule":false},` +
				`{"name":"build-%","description":"","dependencies":[],"is_pattern_rule":true}]}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := json.Marshal(newListOutput("Makefile", tt.targets))
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != tt.want {
				t.Fatalf("got %s\nwant %s", got, tt.want)
			}
		})
	}
}

func TestTerminalTextEscapesUntrustedBytes(t *testing.T) {
	for _, input := range []string{"a\x9b31m", "a\x1b[31m", "a\r\nb", "a\u202eb", "a\u2028b"} {
		var out strings.Builder
		if err := writeTextList(&out, []makefile.Target{{Name: input}}); err != nil {
			t.Fatal(err)
		}
		if got := out.String(); strings.Contains(got, input) || strings.Count(got, "\n") != 1 {
			t.Errorf("unsafe output %q", got)
		}
	}
}
