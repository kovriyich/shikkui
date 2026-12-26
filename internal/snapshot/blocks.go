package snapshot

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func defaultMarkers(blockID string) (string, string) {
	return "# >>> shikkui:" + blockID + " >>>", "# <<< shikkui:" + blockID + " <<<"
}

func blockSpan(data []byte, startMarker, endMarker string) (int, int, bool) {
	text := string(data)
	start := strings.Index(text, startMarker)
	if start < 0 {
		return 0, 0, false
	}
	searchFrom := start + len(startMarker)
	relEnd := strings.Index(text[searchFrom:], endMarker)
	if relEnd < 0 {
		return 0, 0, false
	}
	end := searchFrom + relEnd + len(endMarker)
	if end < len(data) && data[end] == '\n' {
		end++
	}
	return start, end, true
}

func extractBlock(data []byte, startMarker, endMarker string) (string, bool) {
	start, end, ok := blockSpan(data, startMarker, endMarker)
	if !ok {
		return "", false
	}
	return string(data[start:end]), true
}

func stripBlock(data []byte, startMarker, endMarker string) ([]byte, bool) {
	start, end, ok := blockSpan(data, startMarker, endMarker)
	if !ok {
		return data, false
	}
	out := make([]byte, 0, len(data)-(end-start))
	out = append(out, data[:start]...)
	out = append(out, data[end:]...)
	return out, true
}

func markBlock(content, startMarker, endMarker string) string {
	if content == "" {
		return ""
	}
	if strings.Contains(content, startMarker) && strings.Contains(content, endMarker) {
		return content
	}
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return startMarker + "\n" + content + endMarker + "\n"
}

func replaceBlock(data []byte, startMarker, endMarker, content string) []byte {
	start, end, ok := blockSpan(data, startMarker, endMarker)
	if !ok {
		if content == "" {
			return data
		}
		marked := markBlock(content, startMarker, endMarker)
		out := append([]byte{}, data...)
		if len(out) > 0 && out[len(out)-1] != '\n' {
			out = append(out, '\n')
		}
		out = append(out, marked...)
		return out
	}
	if content == "" {
		out := make([]byte, 0, len(data)-(end-start))
		out = append(out, data[:start]...)
		out = append(out, data[end:]...)
		return out
	}
	marked := markBlock(content, startMarker, endMarker)
	if end < len(data) && !strings.HasSuffix(marked, "\n") {
		marked += "\n"
	}
	out := make([]byte, 0, len(data)-(end-start)+len(marked))
	out = append(out, data[:start]...)
	out = append(out, marked...)
	out = append(out, data[end:]...)
	return out
}

func writeFilePreservingMode(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return atomicWriteFile(path, data, mode)
}

func (m *Manager) stripManagedBlock(path, startMarker, endMarker string, existedBefore bool) error {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	newData, found := stripBlock(data, startMarker, endMarker)
	if found {
		if !existedBefore && len(bytes.TrimSpace(newData)) == 0 {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
			return nil
		}
		return writeFilePreservingMode(path, newData)
	}
	if !existedBefore && len(bytes.TrimSpace(data)) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (m *Manager) restoreBlockContent(path, startMarker, endMarker, content string, existedBefore bool) error {
	data, err := os.ReadFile(path)
	exists := true
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			exists = false
			data = nil
		} else {
			return err
		}
	}
	newData := replaceBlock(data, startMarker, endMarker, content)
	if !existedBefore && content == "" && len(bytes.TrimSpace(newData)) == 0 {
		if exists {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		return nil
	}
	if !exists && content == "" {
		return nil
	}
	return writeFilePreservingMode(path, newData)
}

// WriteManagedBlock injects or replaces a marker-delimited block in path,
// preserving all user content outside the markers.
func WriteManagedBlock(path, blockID, startMarker, endMarker, content string) error {
	if startMarker == "" || endMarker == "" {
		startMarker, endMarker = defaultMarkers(blockID)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			data = nil
		} else {
			return err
		}
	}
	if !strings.HasSuffix(content, "\n") && content != "" {
		content += "\n"
	}
	return writeFilePreservingMode(path, replaceBlock(data, startMarker, endMarker, content))
}

// StripManagedBlock removes a marker-delimited block from path, preserving user
// content outside the markers.
func StripManagedBlock(path, blockID, startMarker, endMarker string) (bool, error) {
	if startMarker == "" || endMarker == "" {
		startMarker, endMarker = defaultMarkers(blockID)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	newData, found := stripBlock(data, startMarker, endMarker)
	if !found {
		return false, nil
	}
	if err := writeFilePreservingMode(path, newData); err != nil {
		return false, fmt.Errorf("write %q: %w", path, err)
	}
	return true, nil
}
