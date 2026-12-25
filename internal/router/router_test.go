package router

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func testTree() *Node {
	return &Node{
		Name:    "shikkui",
		Summary: "test root",
		Usage:   "shikkui <command> [arguments]",
		Status:  StatusImplemented,
		Children: []*Node{
			{Name: "version", Summary: "version", Status: StatusImplemented, Aliases: []string{"--version", "-v"}},
			{
				Name:      "setup",
				Summary:   "setup",
				Usage:     "shikkui setup <command> [arguments]",
				Status:    StatusPlanned,
				Milestone: "v0.1.0",
				Children: []*Node{
					{
						Name:      "wm",
						Summary:   "Configure or switch the active window manager adapter",
						Usage:     "shikkui setup wm <name>",
						Status:    StatusPlanned,
						Milestone: "v0.1.0",
					},
				},
			},
		},
	}
}

func TestResolveLongestPrefix(t *testing.T) {
	tree := testTree()

	res, err := Resolve(tree, []string{"setup", "wm", "aerospace"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	if res.Node.Name != "wm" {
		t.Fatalf("Node = %q, want wm", res.Node.Name)
	}
	if got := strings.Join(res.Path, ","); got != "setup,wm" {
		t.Fatalf("Path = %v", res.Path)
	}
	if len(res.Args) != 1 || res.Args[0] != "aerospace" {
		t.Fatalf("Args = %v, want [aerospace]", res.Args)
	}
	if res.Help {
		t.Fatalf("Help = true, want false")
	}

	group, err := Resolve(tree, []string{"setup"})
	if err != nil {
		t.Fatalf("Resolve(setup) error = %v", err)
	}
	if group.Node.Name != "setup" || len(group.Args) != 0 {
		t.Fatalf("group result = %+v", group)
	}

	alias, err := Resolve(tree, []string{"--version"})
	if err != nil {
		t.Fatalf("Resolve(--version) error = %v", err)
	}
	if alias.Node.Name != "version" || len(alias.Args) != 0 {
		t.Fatalf("alias result = %+v", alias)
	}
	shortAlias, err := Resolve(tree, []string{"-v"})
	if err != nil {
		t.Fatalf("Resolve(-v) error = %v", err)
	}
	if shortAlias.Node.Name != "version" {
		t.Fatalf("short alias node = %q", shortAlias.Node.Name)
	}
}

func TestResolveUnknownCommands(t *testing.T) {
	tree := testTree()

	for _, args := range [][]string{
		{"bogus"},
		{"bogus", "--help"},
		{"setup", "bogus"},
		{"setup", "bogus", "--help"},
		{"help", "bogus"},
	} {
		_, err := Resolve(tree, args)
		var unknown *UnknownCommandError
		if !errors.As(err, &unknown) {
			t.Fatalf("Resolve(%v) error = %v, want UnknownCommandError", args, err)
		}
		if unknown.Command != "bogus" {
			t.Fatalf("Resolve(%v) unknown command = %q", args, unknown.Command)
		}
		if unknown.Error() != `unknown command "bogus"` {
			t.Fatalf("Resolve(%v) message = %q", args, unknown.Error())
		}
	}

	_, err := Resolve(tree, []string{"setup", "bogus"})
	var unknown *UnknownCommandError
	if !errors.As(err, &unknown) || unknown.Node.Name != "setup" || strings.Join(unknown.Path, ",") != "setup" {
		t.Fatalf("nested unknown = %+v, want setup group", unknown)
	}
}

func TestResolveHelpFlagOrdering(t *testing.T) {
	tree := testTree()
	cases := []struct {
		args     []string
		path     string
		wantJSON bool
	}{
		{args: nil, path: "", wantJSON: false},
		{args: []string{"--help"}, path: "", wantJSON: false},
		{args: []string{"-h"}, path: "", wantJSON: false},
		{args: []string{"help"}, path: "", wantJSON: false},
		{args: []string{"--help", "--json"}, path: "", wantJSON: true},
		{args: []string{"--json", "--help"}, path: "", wantJSON: true},
		{args: []string{"-h", "--json"}, path: "", wantJSON: true},
		{args: []string{"help", "--json"}, path: "", wantJSON: true},
		{args: []string{"help", "setup", "wm", "--json"}, path: "setup,wm", wantJSON: true},
		{args: []string{"help", "--json", "setup", "wm"}, path: "setup,wm", wantJSON: true},
		{args: []string{"setup", "--help"}, path: "setup", wantJSON: false},
		{args: []string{"setup", "--json", "--help"}, path: "setup", wantJSON: true},
		{args: []string{"setup", "wm", "--help", "--json"}, path: "setup,wm", wantJSON: true},
		{args: []string{"setup", "wm", "--json", "-h"}, path: "setup,wm", wantJSON: true},
		{args: []string{"--help", "setup"}, path: "setup", wantJSON: false},
		{args: []string{"--help", "setup", "--json"}, path: "setup", wantJSON: true},
		{args: []string{"--json", "setup", "--help"}, path: "setup", wantJSON: true},
		{args: []string{"--help", "setup", "wm", "--json"}, path: "setup,wm", wantJSON: true},
		{args: []string{"--json", "--help", "setup", "wm"}, path: "setup,wm", wantJSON: true},
		{args: []string{"setup", "--json", "wm", "--help"}, path: "setup,wm", wantJSON: true},
		{args: []string{"--help", "--version"}, path: "version", wantJSON: false},
	}
	for _, tc := range cases {
		res, err := Resolve(tree, tc.args)
		if err != nil {
			t.Fatalf("Resolve(%v) error = %v", tc.args, err)
		}
		if !res.Help && len(tc.args) > 0 {
			t.Fatalf("Resolve(%v) Help = false, want true", tc.args)
		}
		if tc.args == nil && res.Help {
			t.Fatalf("Resolve(nil) Help = true, want false")
		}
		if got := strings.Join(res.Path, ","); got != tc.path {
			t.Fatalf("Resolve(%v) Path = %q, want %q", tc.args, got, tc.path)
		}
		if res.JSON != tc.wantJSON {
			t.Fatalf("Resolve(%v) JSON = %v, want %v", tc.args, res.JSON, tc.wantJSON)
		}
	}
}

func TestDocumentSchema(t *testing.T) {
	tree := testTree()

	rootRes, err := Resolve(tree, []string{"--help", "--json"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	rootDoc := rootRes.Document()
	if rootDoc.SchemaVersion != 1 || rootDoc.Name != "shikkui" {
		t.Fatalf("root doc header = %+v", rootDoc)
	}
	if rootDoc.Path == nil || len(rootDoc.Path) != 0 {
		t.Fatalf("root Path = %#v, want empty non-nil", rootDoc.Path)
	}
	if rootDoc.Milestone != "" {
		t.Fatalf("root Milestone = %q, want empty", rootDoc.Milestone)
	}
	if len(rootDoc.Subcommands) != 2 {
		t.Fatalf("root Subcommands = %+v, want version and setup", rootDoc.Subcommands)
	}
	if got := rootDoc.Subcommands[1].Path; len(got) != 1 || got[0] != "setup" {
		t.Fatalf("setup child Path = %v", got)
	}
	if len(rootDoc.Flags) != 2 {
		t.Fatalf("Flags = %+v, want 2", rootDoc.Flags)
	}
	if rootDoc.Flags[0].Name != "--help" || rootDoc.Flags[0].Short != "-h" ||
		rootDoc.Flags[1].Name != "--json" || rootDoc.Flags[1].Short != "" {
		t.Fatalf("Flags = %+v", rootDoc.Flags)
	}

	leafRes, err := Resolve(tree, []string{"setup", "wm", "--help", "--json"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	leafDoc := leafRes.Document()
	if leafDoc.Name != "shikkui" {
		t.Fatalf("leaf Name = %q, want shikkui", leafDoc.Name)
	}
	if strings.Join(leafDoc.Path, ",") != "setup,wm" {
		t.Fatalf("leaf Path = %v", leafDoc.Path)
	}
	if leafDoc.Usage != "shikkui setup wm <name>" {
		t.Fatalf("leaf Usage = %q", leafDoc.Usage)
	}
	if leafDoc.Status != StatusPlanned || leafDoc.Milestone != "v0.1.0" {
		t.Fatalf("leaf status/milestone = %q/%q", leafDoc.Status, leafDoc.Milestone)
	}
	if leafDoc.Aliases == nil || len(leafDoc.Aliases) != 0 {
		t.Fatalf("leaf Aliases = %#v, want empty non-nil", leafDoc.Aliases)
	}
	if leafDoc.Subcommands == nil || len(leafDoc.Subcommands) != 0 {
		t.Fatalf("leaf Subcommands = %#v, want empty non-nil", leafDoc.Subcommands)
	}

	var buf bytes.Buffer
	if err := WriteJSON(&buf, leafRes); err != nil {
		t.Fatalf("WriteJSON() error = %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(buf.Bytes(), &decoded); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, buf.String())
	}
	for _, key := range []string{
		"schema_version", "name", "path", "usage", "summary", "status",
		"milestone", "aliases", "flags", "subcommands",
	} {
		if _, ok := decoded[key]; !ok {
			t.Fatalf("JSON missing %q:\n%s", key, buf.String())
		}
	}
	if subs, ok := decoded["subcommands"].([]any); !ok || len(subs) != 0 {
		t.Fatalf("leaf JSON subcommands = %#v, want []", decoded["subcommands"])
	}

	rootJSON := bytes.Buffer{}
	if err := WriteJSON(&rootJSON, rootRes); err != nil {
		t.Fatalf("WriteJSON(root) error = %v", err)
	}
	var rootDecoded map[string]any
	if err := json.Unmarshal(rootJSON.Bytes(), &rootDecoded); err != nil {
		t.Fatalf("invalid root JSON: %v", err)
	}
	if _, ok := rootDecoded["milestone"]; ok {
		t.Fatalf("root JSON unexpectedly has milestone:\n%s", rootJSON.String())
	}
	if path, ok := rootDecoded["path"].([]any); !ok || len(path) != 0 {
		t.Fatalf("root JSON path = %#v, want []", rootDecoded["path"])
	}

	versionRes, err := Resolve(tree, []string{"version", "--help", "--json"})
	if err != nil {
		t.Fatalf("Resolve(version) error = %v", err)
	}
	versionDoc := versionRes.Document()
	if len(versionDoc.Aliases) != 2 || versionDoc.Aliases[0] != "--version" || versionDoc.Aliases[1] != "-v" {
		t.Fatalf("version aliases = %v", versionDoc.Aliases)
	}
	if versionDoc.Status != StatusImplemented || versionDoc.Milestone != "" {
		t.Fatalf("version status/milestone = %q/%q", versionDoc.Status, versionDoc.Milestone)
	}
}

func TestWriteHelp(t *testing.T) {
	tree := testTree()
	res, err := Resolve(tree, []string{"setup", "--help"})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	var buf bytes.Buffer
	WriteHelp(&buf, res)
	out := buf.String()
	for _, want := range []string{"shikkui setup", "Usage:", "wm", "Status: planned (v0.1.0)", MilestonesURL} {
		if !strings.Contains(out, want) {
			t.Fatalf("help output missing %q:\n%s", want, out)
		}
	}
}

func TestLeadingFlagsAndUnknownOptions(t *testing.T) {
	tree := testTree()

	t.Run("recognized help flags are skipped while routing", func(t *testing.T) {
		res, err := Resolve(tree, []string{"--json", "setup"})
		if err != nil {
			t.Fatalf("Resolve() error = %v", err)
		}
		if strings.Join(res.Path, ",") != "setup" || !res.JSON || res.Help {
			t.Fatalf("Resolve(--json setup) = %+v", res)
		}

		res, err = Resolve(tree, []string{"--json", "--version"})
		if err != nil {
			t.Fatalf("Resolve(--json --version) error = %v", err)
		}
		if strings.Join(res.Path, ",") != "version" || !res.JSON || res.Help {
			t.Fatalf("Resolve(--json --version) = %+v", res)
		}
	})

	t.Run("leading flags with help subcommand route to target path", func(t *testing.T) {
		cases := []struct {
			args     []string
			path     string
			wantJSON bool
		}{
			{args: []string{"--json", "help"}, path: "", wantJSON: true},
			{args: []string{"--json", "help", "setup", "wm"}, path: "setup,wm", wantJSON: true},
			{args: []string{"--help", "help", "setup"}, path: "setup", wantJSON: false},
			{args: []string{"--json", "help", "--help", "setup", "wm"}, path: "setup,wm", wantJSON: true},
		}
		for _, tc := range cases {
			res, err := Resolve(tree, tc.args)
			if err != nil {
				t.Fatalf("Resolve(%v) error = %v", tc.args, err)
			}
			if !res.Help {
				t.Fatalf("Resolve(%v) Help = false, want true", tc.args)
			}
			if res.JSON != tc.wantJSON {
				t.Fatalf("Resolve(%v) JSON = %v, want %v", tc.args, res.JSON, tc.wantJSON)
			}
			if got := strings.Join(res.Path, ","); got != tc.path {
				t.Fatalf("Resolve(%v) Path = %q, want %q", tc.args, got, tc.path)
			}
			if len(res.Args) != 0 {
				t.Fatalf("Resolve(%v) Args = %v, want empty", tc.args, res.Args)
			}
		}

		_, err := Resolve(tree, []string{"--json", "help", "bogus"})
		var unknown *UnknownCommandError
		if !errors.As(err, &unknown) || unknown.Command != "bogus" || unknown.Node.Name != "shikkui" {
			t.Fatalf("Resolve(--json help bogus) error = %v, want unknown bogus at root", err)
		}
	})

	t.Run("unknown leading and group flags error", func(t *testing.T) {
		cases := []struct {
			args    []string
			command string
			node    string
		}{
			{args: []string{"--bogus"}, command: "--bogus", node: "shikkui"},
			{args: []string{"--versionn"}, command: "--versionn", node: "shikkui"},
			{args: []string{"--dry-run", "install"}, command: "--dry-run", node: "shikkui"},
			{args: []string{"--json"}, command: "--json", node: "shikkui"},
			{args: []string{"setup", "--bogus"}, command: "--bogus", node: "setup"},
		}
		for _, tc := range cases {
			_, err := Resolve(tree, tc.args)
			var unknown *UnknownCommandError
			if !errors.As(err, &unknown) {
				t.Fatalf("Resolve(%v) error = %v, want UnknownCommandError", tc.args, err)
			}
			if unknown.Command != tc.command || unknown.Node.Name != tc.node {
				t.Fatalf("Resolve(%v) unknown = %+v, want command %q on %q", tc.args, unknown, tc.command, tc.node)
			}
		}
	})
}
