package drift

import (
	"fmt"
	"strings"
)

type diffOp struct {
	kind byte
	text string
}

func splitLines(data []byte) []string {
	if len(data) == 0 {
		return nil
	}
	text := string(data)
	lines := strings.Split(text, "\n")
	if strings.HasSuffix(text, "\n") {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func computeOps(oldLines, newLines []string) []diffOp {
	n, m := len(oldLines), len(newLines)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldLines[i] == newLines[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else if dp[i+1][j] >= dp[i][j+1] {
				dp[i][j] = dp[i+1][j]
			} else {
				dp[i][j] = dp[i][j+1]
			}
		}
	}
	ops := make([]diffOp, 0, n+m)
	i, j := 0, 0
	for i < n && j < m {
		if oldLines[i] == newLines[j] {
			ops = append(ops, diffOp{' ', oldLines[i]})
			i++
			j++
			continue
		}
		if dp[i+1][j] >= dp[i][j+1] {
			ops = append(ops, diffOp{'-', oldLines[i]})
			i++
		} else {
			ops = append(ops, diffOp{'+', newLines[j]})
			j++
		}
	}
	for i < n {
		ops = append(ops, diffOp{'-', oldLines[i]})
		i++
	}
	for j < m {
		ops = append(ops, diffOp{'+', newLines[j]})
		j++
	}
	return ops
}

// UnifiedDiff renders a stdlib unified diff between disk and shipped content.
func UnifiedDiff(oldData, newData []byte, oldName, newName string) string {
	if string(oldData) == string(newData) {
		return ""
	}
	ops := computeOps(splitLines(oldData), splitLines(newData))
	var changes []int
	for i, op := range ops {
		if op.kind != ' ' {
			changes = append(changes, i)
		}
	}
	if len(changes) == 0 {
		return ""
	}
	const context = 3
	type hunk struct{ start, end int }
	var hunks []hunk
	for _, idx := range changes {
		start := idx - context
		if start < 0 {
			start = 0
		}
		end := idx + context + 1
		if end > len(ops) {
			end = len(ops)
		}
		if len(hunks) > 0 && start <= hunks[len(hunks)-1].end {
			if end > hunks[len(hunks)-1].end {
				hunks[len(hunks)-1].end = end
			}
			continue
		}
		hunks = append(hunks, hunk{start, end})
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- %s\n", oldName)
	fmt.Fprintf(&b, "+++ %s\n", newName)
	for _, h := range hunks {
		oldBefore, newBefore := 0, 0
		for _, op := range ops[:h.start] {
			if op.kind != '+' {
				oldBefore++
			}
			if op.kind != '-' {
				newBefore++
			}
		}
		oldCount, newCount := 0, 0
		for _, op := range ops[h.start:h.end] {
			if op.kind != '+' {
				oldCount++
			}
			if op.kind != '-' {
				newCount++
			}
		}
		fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", oldBefore+1, oldCount, newBefore+1, newCount)
		for _, op := range ops[h.start:h.end] {
			b.WriteByte(op.kind)
			b.WriteString(op.text)
			b.WriteByte('\n')
		}
	}
	return b.String()
}
