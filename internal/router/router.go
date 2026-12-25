// Package router implements longest-prefix command routing, help rendering,
// and the v1 --help --json schema for shikkui CLIs.
package router

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

// MilestonesURL points users to the public roadmap for unimplemented routes.
const MilestonesURL = "https://github.com/kovriyich/shikkui/milestones"

// Status describes whether a route is implemented or still planned.
type Status string

const (
	// StatusImplemented marks a route that can execute.
	StatusImplemented Status = "implemented"
	// StatusPlanned marks a route scheduled for a future milestone.
	StatusPlanned Status = "planned"
)

// Flag describes one CLI flag in the help JSON schema.
type Flag struct {
	Name        string `json:"name"`
	Short       string `json:"short"`
	Type        string `json:"type"`
	Description string `json:"description"`
}

// Node is one command, group, or the root in a route tree.
type Node struct {
	Name      string
	Summary   string
	Usage     string
	Status    Status
	Milestone string
	Aliases   []string
	Children  []*Node
}

// Result is the outcome of routing a token sequence.
type Result struct {
	Node *Node
	Path []string
	Args []string
	Help bool
	JSON bool

	root *Node
}

// UnknownCommandError reports an unmatched token below the root or a group.
type UnknownCommandError struct {
	Node    *Node
	Command string
	Path    []string
}

// Error returns the CLI-facing unknown command message.
func (e *UnknownCommandError) Error() string {
	return fmt.Sprintf("unknown command %q", e.Command)
}

// Subcommand is one child entry in a help document.
type Subcommand struct {
	Name      string   `json:"name"`
	Path      []string `json:"path"`
	Summary   string   `json:"summary"`
	Status    Status   `json:"status"`
	Milestone string   `json:"milestone,omitempty"`
}

// Document is the v1 --help --json schema.
type Document struct {
	SchemaVersion int          `json:"schema_version"`
	Name          string       `json:"name"`
	Path          []string     `json:"path"`
	Usage         string       `json:"usage"`
	Summary       string       `json:"summary"`
	Status        Status       `json:"status"`
	Milestone     string       `json:"milestone,omitempty"`
	Aliases       []string     `json:"aliases"`
	Flags         []Flag       `json:"flags"`
	Subcommands   []Subcommand `json:"subcommands"`
}

var helpFlags = []Flag{
	{Name: "--help", Short: "-h", Type: "bool", Description: "Show help"},
	{Name: "--json", Short: "", Type: "bool", Description: "Output help as JSON (with --help)"},
}

// Resolve matches args to the deepest registered node and collects remaining
// positional arguments for leaf commands. Recognized global help flags are
// skipped while traversing the route tree.
func Resolve(root *Node, args []string) (Result, error) {
	if root == nil {
		return Result{}, errors.New("router: nil root")
	}

	helpFlag := false
	jsonFlag := false
	for _, arg := range args {
		switch arg {
		case "--help", "-h":
			helpFlag = true
		case "--json":
			jsonFlag = true
		}
	}

	helpCommand := len(args) > 0 && args[0] == "help"
	i := 0
	if helpCommand {
		i = 1
		helpFlag = true
	}

	node := root
	path := []string{}
	for i < len(args) {
		tok := args[i]
		if isHelpFlag(tok) {
			i++
			continue
		}
		if node == root && !helpCommand && tok == "help" {
			helpCommand = true
			helpFlag = true
			i++
			continue
		}
		if strings.HasPrefix(tok, "-") {
			if len(node.Children) == 0 {
				break
			}
			if node == root {
				if child := findAlias(root, tok); child != nil {
					node = child
					path = append(path, child.Name)
					i++
					continue
				}
			}
			return Result{}, &UnknownCommandError{
				Node:    node,
				Command: tok,
				Path:    append([]string{}, path...),
			}
		}
		if len(node.Children) == 0 {
			break
		}
		child := findChild(node, tok)
		if child == nil {
			return Result{}, &UnknownCommandError{
				Node:    node,
				Command: tok,
				Path:    append([]string{}, path...),
			}
		}
		node = child
		path = append(path, child.Name)
		i++
	}

	if len(path) == 0 && node == root && len(args) > 0 && !helpFlag {
		return Result{}, &UnknownCommandError{
			Node:    root,
			Command: args[0],
			Path:    []string{},
		}
	}

	positional := make([]string, 0, len(args)-i)
	for _, tok := range args[i:] {
		if isHelpFlag(tok) {
			continue
		}
		positional = append(positional, tok)
	}

	return Result{
		Node: node,
		Path: path,
		Args: positional,
		Help: helpFlag,
		JSON: jsonFlag,
		root: root,
	}, nil
}

// Document builds the v1 help JSON document for this result.
func (r Result) Document() Document {
	name := "shikkui"
	if r.root != nil && r.root.Name != "" {
		name = r.root.Name
	} else if r.root == nil && r.Node != nil && len(r.Path) == 0 && r.Node.Name != "" {
		name = r.Node.Name
	}

	path := append([]string{}, r.Path...)
	aliases := append([]string{}, r.Node.Aliases...)
	flags := make([]Flag, len(helpFlags))
	copy(flags, helpFlags)

	subcommands := make([]Subcommand, 0, len(r.Node.Children))
	for _, child := range r.Node.Children {
		childPath := append(append([]string{}, path...), child.Name)
		subcommands = append(subcommands, Subcommand{
			Name:      child.Name,
			Path:      childPath,
			Summary:   child.Summary,
			Status:    child.Status,
			Milestone: child.Milestone,
		})
	}

	return Document{
		SchemaVersion: 1,
		Name:          name,
		Path:          path,
		Usage:         nodeUsage(name, r.Node, path),
		Summary:       r.Node.Summary,
		Status:        r.Node.Status,
		Milestone:     r.Node.Milestone,
		Aliases:       aliases,
		Flags:         flags,
		Subcommands:   subcommands,
	}
}

// WriteJSON encodes the help document as indented JSON.
func WriteJSON(w io.Writer, res Result) error {
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	return enc.Encode(res.Document())
}

// WriteHelp renders human-readable help for the resolved node.
func WriteHelp(w io.Writer, res Result) {
	doc := res.Document()
	fullName := doc.Name
	if len(doc.Path) > 0 {
		fullName += " " + strings.Join(doc.Path, " ")
	}

	if doc.Summary != "" {
		_, _ = fmt.Fprintf(w, "%s — %s\n\n", fullName, doc.Summary)
	} else {
		_, _ = fmt.Fprintf(w, "%s\n\n", fullName)
	}
	_, _ = fmt.Fprintf(w, "Usage:\n  %s\n", doc.Usage)

	if len(doc.Subcommands) > 0 {
		_, _ = fmt.Fprint(w, "\nCommands:\n")
		for _, sub := range doc.Subcommands {
			_, _ = fmt.Fprintf(w, "  %-15s %s\n", sub.Name, sub.Summary)
		}
	}

	if doc.Status == StatusPlanned {
		_, _ = fmt.Fprint(w, "\nStatus: planned")
		if doc.Milestone != "" {
			_, _ = fmt.Fprintf(w, " (%s)", doc.Milestone)
		}
		_, _ = fmt.Fprintln(w)
	}

	if len(doc.Path) == 0 || doc.Status == StatusPlanned {
		_, _ = fmt.Fprintf(w, "\nRoadmap:\n  %s\n", MilestonesURL)
	}
}

func isHelpFlag(tok string) bool {
	return tok == "--help" || tok == "-h" || tok == "--json"
}

func findChild(node *Node, name string) *Node {
	for _, child := range node.Children {
		if child.Name == name {
			return child
		}
	}
	return nil
}

func findAlias(node *Node, alias string) *Node {
	for _, child := range node.Children {
		for _, candidate := range child.Aliases {
			if candidate == alias {
				return child
			}
		}
	}
	return nil
}

func nodeUsage(name string, node *Node, path []string) string {
	if node.Usage != "" {
		return node.Usage
	}
	if len(path) == 0 {
		return name + " <command> [arguments]"
	}
	return name + " " + strings.Join(path, " ")
}
