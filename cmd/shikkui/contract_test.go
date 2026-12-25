package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func runWithArgs(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, func(string) string { return "" }, "", "")
	return code, stdout.String(), stderr.String()
}

func decodeHelpJSON(t *testing.T, out string) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("invalid help JSON: %v\n%s", err, out)
	}
	return doc
}

func TestHelpJSONSchemaAndFlagOrdering(t *testing.T) {
	cases := []struct {
		name string
		args []string
		path string
	}{
		{name: "root help json", args: []string{"--help", "--json"}, path: ""},
		{name: "root json help", args: []string{"--json", "--help"}, path: ""},
		{name: "root short help json", args: []string{"-h", "--json"}, path: ""},
		{name: "root help command json", args: []string{"help", "--json"}, path: ""},
		{name: "group help json", args: []string{"setup", "--help", "--json"}, path: "setup"},
		{name: "group json help", args: []string{"setup", "--json", "--help"}, path: "setup"},
		{name: "leaf help json", args: []string{"setup", "wm", "--help", "--json"}, path: "setup,wm"},
		{name: "leaf json help", args: []string{"setup", "wm", "--json", "--help"}, path: "setup,wm"},
		{name: "help path json", args: []string{"help", "setup", "wm", "--json"}, path: "setup,wm"},
		{name: "help json path", args: []string{"help", "--json", "setup", "wm"}, path: "setup,wm"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, stdout, stderr := runWithArgs(t, tc.args...)
			if code != 0 {
				t.Fatalf("exit code = %d, want 0\nstderr: %s", code, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
			doc := decodeHelpJSON(t, stdout)
			if doc["schema_version"] != float64(1) {
				t.Fatalf("schema_version = %#v, want 1", doc["schema_version"])
			}
			if doc["name"] != "shikkui" {
				t.Fatalf("name = %#v, want shikkui", doc["name"])
			}
			var path []string
			for _, part := range doc["path"].([]any) {
				path = append(path, part.(string))
			}
			if got := strings.Join(path, ","); got != tc.path {
				t.Fatalf("path = %q, want %q", got, tc.path)
			}
			flags, ok := doc["flags"].([]any)
			if !ok || len(flags) != 2 {
				t.Fatalf("flags = %#v, want 2 entries", doc["flags"])
			}
			helpFlag := flags[0].(map[string]any)
			jsonFlag := flags[1].(map[string]any)
			if helpFlag["name"] != "--help" || helpFlag["short"] != "-h" || helpFlag["type"] != "bool" {
				t.Fatalf("help flag = %#v", helpFlag)
			}
			if jsonFlag["name"] != "--json" || jsonFlag["short"] != "" || jsonFlag["type"] != "bool" {
				t.Fatalf("json flag = %#v", jsonFlag)
			}
			if doc["status"] != "planned" && tc.path != "" {
				t.Fatalf("status = %#v, want planned", doc["status"])
			}
		})
	}
}

func TestHelpJSONLeafAndGroupFields(t *testing.T) {
	t.Run("leaf setup wm", func(t *testing.T) {
		code, stdout, stderr := runWithArgs(t, "setup", "wm", "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d stderr = %q", code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["usage"] != "shikkui setup wm <name>" {
			t.Fatalf("usage = %#v", doc["usage"])
		}
		if doc["summary"] != "Configure or switch the active window manager adapter" {
			t.Fatalf("summary = %#v", doc["summary"])
		}
		if doc["status"] != "planned" || doc["milestone"] != "v0.1.0" {
			t.Fatalf("status/milestone = %#v/%#v", doc["status"], doc["milestone"])
		}
		if aliases, ok := doc["aliases"].([]any); !ok || len(aliases) != 0 {
			t.Fatalf("aliases = %#v, want []", doc["aliases"])
		}
		if subs, ok := doc["subcommands"].([]any); !ok || len(subs) != 0 {
			t.Fatalf("subcommands = %#v, want []", doc["subcommands"])
		}
	})

	t.Run("root subcommands", func(t *testing.T) {
		code, stdout, stderr := runWithArgs(t, "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d stderr = %q", code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if _, ok := doc["milestone"]; ok {
			t.Fatalf("root doc unexpectedly has milestone: %#v", doc["milestone"])
		}
		if path, ok := doc["path"].([]any); !ok || len(path) != 0 {
			t.Fatalf("root path = %#v, want []", doc["path"])
		}
		names := map[string]bool{}
		for _, raw := range doc["subcommands"].([]any) {
			entry := raw.(map[string]any)
			names[entry["name"].(string)] = true
		}
		for _, want := range []string{
			"help", "version", "install", "update", "rollback", "uninstall",
			"doctor", "refresh-config", "menu", "setup", "theme", "webapp",
		} {
			if !names[want] {
				t.Fatalf("root subcommands missing %q: %v", want, names)
			}
		}
	})

	t.Run("group setup subcommands", func(t *testing.T) {
		code, stdout, stderr := runWithArgs(t, "setup", "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d stderr = %q", code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["usage"] != "shikkui setup <command> [arguments]" {
			t.Fatalf("usage = %#v", doc["usage"])
		}
		if doc["status"] != "planned" || doc["milestone"] != "v0.1.0" {
			t.Fatalf("status/milestone = %#v/%#v", doc["status"], doc["milestone"])
		}
		var got []string
		for _, raw := range doc["subcommands"].([]any) {
			entry := raw.(map[string]any)
			got = append(got, entry["name"].(string))
			path := entry["path"].([]any)
			if len(path) != 2 || path[0] != "setup" || path[1] != entry["name"] {
				t.Fatalf("subcommand path = %#v", path)
			}
		}
		want := "wm,bar,launcher,keymap,permissions"
		if strings.Join(got, ",") != want {
			t.Fatalf("setup subcommands = %v, want %s", got, want)
		}
	})

	t.Run("theme and webapp groups", func(t *testing.T) {
		groups := map[string]string{
			"theme":  "list,set,current,install,remove",
			"webapp": "create,list,remove",
		}
		for group, want := range groups {
			code, stdout, stderr := runWithArgs(t, group, "--help", "--json")
			if code != 0 || stderr != "" {
				t.Fatalf("%s: code = %d stderr = %q", group, code, stderr)
			}
			doc := decodeHelpJSON(t, stdout)
			var got []string
			for _, raw := range doc["subcommands"].([]any) {
				got = append(got, raw.(map[string]any)["name"].(string))
			}
			if strings.Join(got, ",") != want {
				t.Fatalf("%s subcommands = %v, want %s", group, got, want)
			}
		}
	})

	t.Run("version is implemented with aliases", func(t *testing.T) {
		code, stdout, stderr := runWithArgs(t, "version", "--help", "--json")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d stderr = %q", code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["status"] != "implemented" {
			t.Fatalf("status = %#v, want implemented", doc["status"])
		}
		if _, ok := doc["milestone"]; ok {
			t.Fatalf("implemented doc has milestone: %#v", doc["milestone"])
		}
		aliases := doc["aliases"].([]any)
		if len(aliases) != 2 || aliases[0] != "--version" || aliases[1] != "-v" {
			t.Fatalf("aliases = %#v", aliases)
		}
	})
}

func TestNestedCommandsAndUnknowns(t *testing.T) {
	planned := [][]string{
		{"setup"},
		{"setup", "wm"},
		{"setup", "wm", "aerospace"},
		{"theme"},
		{"theme", "set", "tokyo-night"},
		{"webapp", "create", "mail", "https://mail.example"},
		{"refresh-config"},
		{"menu"},
	}
	for _, args := range planned {
		code, stdout, stderr := runWithArgs(t, args...)
		if code != 2 {
			t.Fatalf("run(%v) code = %d, want 2\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
		}
		if stdout != "" {
			t.Fatalf("run(%v) unexpected stdout: %q", args, stdout)
		}
		if !strings.Contains(stderr, milestonesURL) {
			t.Fatalf("run(%v) stderr = %q, want milestones URL", args, stderr)
		}
	}

	unknowns := [][]string{
		{"bogus"},
		{"bogus", "--help"},
		{"setup", "bogus"},
		{"setup", "bogus", "--help"},
	}
	for _, args := range unknowns {
		code, stdout, stderr := runWithArgs(t, args...)
		if code != 1 {
			t.Fatalf("run(%v) code = %d, want 1", args, code)
		}
		if stdout != "" {
			t.Fatalf("run(%v) stdout = %q, want empty", args, stdout)
		}
		if !strings.Contains(stderr, `unknown command "bogus"`) || !strings.Contains(stderr, "Usage:") {
			t.Fatalf("run(%v) stderr = %q, want unknown command and Usage", args, stderr)
		}
	}
}

func TestHelpPrecedenceOverPlanned(t *testing.T) {
	cases := [][]string{
		{"doctor", "--help"},
		{"setup", "--help"},
		{"setup", "wm", "--help"},
		{"theme", "--help"},
		{"theme", "set", "--help"},
		{"help", "setup"},
		{"help", "setup", "wm"},
	}
	for _, args := range cases {
		code, stdout, stderr := runWithArgs(t, args...)
		if code != 0 {
			t.Fatalf("run(%v) code = %d, want 0\nstderr: %s", args, code, stderr)
		}
		if stderr != "" {
			t.Fatalf("run(%v) stderr = %q, want empty", args, stderr)
		}
		if !strings.Contains(stdout, "Usage:") {
			t.Fatalf("run(%v) stdout = %q, want Usage", args, stdout)
		}
	}
}

func TestLeadingFlagsRoutingAndErrors(t *testing.T) {
	t.Run("leading unknown flags and bare json exit 1", func(t *testing.T) {
		cases := []struct {
			args    []string
			command string
		}{
			{args: []string{"--bogus"}, command: "--bogus"},
			{args: []string{"--versionn"}, command: "--versionn"},
			{args: []string{"--dry-run", "install"}, command: "--dry-run"},
			{args: []string{"--json"}, command: "--json"},
			{args: []string{"setup", "--bogus"}, command: "--bogus"},
		}
		for _, tc := range cases {
			code, stdout, stderr := runWithArgs(t, tc.args...)
			if code != 1 {
				t.Fatalf("run(%v) code = %d, want 1\nstdout: %s\nstderr: %s", tc.args, code, stdout, stderr)
			}
			if stdout != "" {
				t.Fatalf("run(%v) stdout = %q, want empty", tc.args, stdout)
			}
			if !strings.Contains(stderr, `unknown command "`+tc.command+`"`) || !strings.Contains(stderr, "Usage:") {
				t.Fatalf("run(%v) stderr = %q, want unknown command %q and Usage", tc.args, stderr, tc.command)
			}
		}
	})

	t.Run("leading json does not swallow planned command", func(t *testing.T) {
		for _, args := range [][]string{
			{"--json", "doctor"},
			{"--json", "setup", "wm"},
		} {
			code, stdout, stderr := runWithArgs(t, args...)
			if code != 2 {
				t.Fatalf("run(%v) code = %d, want 2\nstdout: %s\nstderr: %s", args, code, stdout, stderr)
			}
			if stdout != "" {
				t.Fatalf("run(%v) stdout = %q, want empty", args, stdout)
			}
			if !strings.Contains(stderr, milestonesURL) {
				t.Fatalf("run(%v) stderr = %q, want milestones URL", args, stderr)
			}
		}
	})

	t.Run("leading help and json flags route to command path", func(t *testing.T) {
		cases := []struct {
			args []string
			path string
		}{
			{args: []string{"--help", "setup", "--json"}, path: "setup"},
			{args: []string{"--json", "setup", "--help"}, path: "setup"},
			{args: []string{"--help", "setup", "wm", "--json"}, path: "setup,wm"},
			{args: []string{"--json", "--help", "setup", "wm"}, path: "setup,wm"},
			{args: []string{"--json", "version", "--help"}, path: "version"},
		}
		for _, tc := range cases {
			code, stdout, stderr := runWithArgs(t, tc.args...)
			if code != 0 || stderr != "" {
				t.Fatalf("run(%v) code = %d stderr = %q", tc.args, code, stderr)
			}
			doc := decodeHelpJSON(t, stdout)
			var path []string
			for _, part := range doc["path"].([]any) {
				path = append(path, part.(string))
			}
			if got := strings.Join(path, ","); got != tc.path {
				t.Fatalf("run(%v) path = %q, want %q", tc.args, got, tc.path)
			}
		}
	})

	t.Run("leading help renders text help for target group", func(t *testing.T) {
		code, stdout, stderr := runWithArgs(t, "--help", "setup")
		if code != 0 || stderr != "" {
			t.Fatalf("code = %d stderr = %q", code, stderr)
		}
		for _, want := range []string{"shikkui setup", "Usage:", "wm", "permissions"} {
			if !strings.Contains(stdout, want) {
				t.Fatalf("stdout missing %q:\n%s", want, stdout)
			}
		}
	})
}

func TestLeadingJSONHelpSubcommand(t *testing.T) {
	cases := []struct {
		args []string
		path string
	}{
		{args: []string{"--json", "help"}, path: ""},
		{args: []string{"--json", "help", "setup", "wm"}, path: "setup,wm"},
		{args: []string{"--json", "help", "--help", "setup", "wm"}, path: "setup,wm"},
	}
	for _, tc := range cases {
		code, stdout, stderr := runWithArgs(t, tc.args...)
		if code != 0 {
			t.Fatalf("run(%v) code = %d, want 0\nstderr: %s", tc.args, code, stderr)
		}
		if stderr != "" {
			t.Fatalf("run(%v) stderr = %q, want empty", tc.args, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		var path []string
		for _, part := range doc["path"].([]any) {
			path = append(path, part.(string))
		}
		if got := strings.Join(path, ","); got != tc.path {
			t.Fatalf("run(%v) path = %q, want %q", tc.args, got, tc.path)
		}
	}

	code, stdout, stderr := runWithArgs(t, "--json", "help", "bogus")
	if code != 1 {
		t.Fatalf("run(--json help bogus) code = %d, want 1", code)
	}
	if stdout != "" {
		t.Fatalf("run(--json help bogus) stdout = %q, want empty", stdout)
	}
	if !strings.Contains(stderr, `unknown command "bogus"`) || !strings.Contains(stderr, "Usage:") {
		t.Fatalf("run(--json help bogus) stderr = %q, want unknown command and Usage", stderr)
	}
}

func TestRouteMilestonesInHelpJSON(t *testing.T) {
	cases := []struct {
		args      []string
		milestone string
	}{
		{args: []string{"webapp", "--help", "--json"}, milestone: "v0.5.0"},
		{args: []string{"webapp", "create", "--help", "--json"}, milestone: "v0.5.0"},
		{args: []string{"webapp", "list", "--help", "--json"}, milestone: "v0.5.0"},
		{args: []string{"webapp", "remove", "--help", "--json"}, milestone: "v0.5.0"},
		{args: []string{"setup", "permissions", "--help", "--json"}, milestone: "v1.0.0"},
		{args: []string{"setup", "wm", "--help", "--json"}, milestone: "v0.1.0"},
		{args: []string{"theme", "set", "--help", "--json"}, milestone: "v0.1.0"},
	}
	for _, tc := range cases {
		code, stdout, stderr := runWithArgs(t, tc.args...)
		if code != 0 || stderr != "" {
			t.Fatalf("run(%v) code = %d stderr = %q", tc.args, code, stderr)
		}
		doc := decodeHelpJSON(t, stdout)
		if doc["milestone"] != tc.milestone {
			t.Fatalf("run(%v) milestone = %#v, want %s", tc.args, doc["milestone"], tc.milestone)
		}
		if subs, ok := doc["subcommands"].([]any); ok && len(subs) > 0 {
			for _, raw := range subs {
				entry := raw.(map[string]any)
				if entry["milestone"] != tc.milestone {
					t.Fatalf("run(%v) subcommand %v milestone = %#v, want %s", tc.args, entry["name"], entry["milestone"], tc.milestone)
				}
			}
		}
	}

	code, stdout, stderr := runWithArgs(t, "--help", "--json")
	if code != 0 || stderr != "" {
		t.Fatalf("root help code = %d stderr = %q", code, stderr)
	}
	root := decodeHelpJSON(t, stdout)
	for _, raw := range root["subcommands"].([]any) {
		entry := raw.(map[string]any)
		switch entry["name"] {
		case "webapp":
			if entry["milestone"] != "v0.5.0" {
				t.Fatalf("root webapp milestone = %#v, want v0.5.0", entry["milestone"])
			}
		case "setup":
			if entry["milestone"] != "v0.1.0" {
				t.Fatalf("root setup milestone = %#v, want v0.1.0", entry["milestone"])
			}
		}
	}
}
