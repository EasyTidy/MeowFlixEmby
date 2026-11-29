package config

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Save writes cfg to path. When path already holds a YAML document, the new
// values are merged into its node tree so the user's comments, key order and
// unknown keys survive; otherwise cfg is written fresh. The write goes through
// a temp file + rename so a crash never leaves a half-written config.
func Save(path string, cfg *Config) error {
	var fresh, defaults yaml.Node
	if err := fresh.Encode(cfg); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := defaults.Encode(Default()); err != nil {
		return fmt.Errorf("encode defaults: %w", err)
	}

	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{&fresh}}
	raw, err := os.ReadFile(path)
	switch {
	case err == nil:
		var existing yaml.Node
		if yerr := yaml.Unmarshal(raw, &existing); yerr == nil &&
			existing.Kind == yaml.DocumentNode && len(existing.Content) == 1 &&
			existing.Content[0].Kind == yaml.MappingNode {
			mergeNode(existing.Content[0], &fresh, &defaults)
			doc = &existing
		}
	case !errors.Is(err, fs.ErrNotExist):
		return fmt.Errorf("read config %q: %w", path, err)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	return writeFileAtomic(path, spaceSections(buf.Bytes()))
}

// spaceSections restores the blank line between top-level sections that
// yaml.v3 drops: a line starting at column 0 after an indented line starts a
// new section (or its head comment).
func spaceSections(b []byte) []byte {
	nl := []byte{'\n'}
	lines := bytes.Split(b, nl)
	out := make([][]byte, 0, len(lines)+16)
	for i, l := range lines {
		if i > 0 && len(l) > 0 && l[0] != ' ' && l[0] != '-' {
			prev := lines[i-1]
			if len(prev) > 0 && (prev[0] == ' ' || prev[0] == '-') {
				out = append(out, nil)
			}
		}
		out = append(out, l)
	}
	return bytes.Join(out, nl)
}

// mergeNode copies values from src into dst, keeping dst's comments and
// quoting style. Mapping keys are merged recursively; keys only in dst are
// kept; keys only in src are appended unless they hold the default value
// (def, the same path in Default(); may be nil), so saving does not spell out
// every default. Everything else (sequences, kind changes) takes src wholesale.
func mergeNode(dst, src, def *yaml.Node) {
	if dst.Kind == yaml.MappingNode && src.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(src.Content); i += 2 {
			key, val := src.Content[i], src.Content[i+1]
			dval := mappingValue(def, key.Value)
			if j := mappingIndex(dst, key.Value); j >= 0 {
				mergeNode(dst.Content[j+1], val, dval)
			} else if !nodeEqual(val, dval) {
				dst.Content = append(dst.Content, key, pruneDefaults(val, dval))
			}
		}
		return
	}
	head, line, foot := dst.HeadComment, dst.LineComment, dst.FootComment
	style, wasScalar, tag := dst.Style, dst.Kind == yaml.ScalarNode, dst.Tag
	*dst = *src
	dst.HeadComment, dst.LineComment, dst.FootComment = head, line, foot
	if dst.Kind == yaml.ScalarNode {
		if wasScalar && tag == dst.Tag && style&(yaml.DoubleQuotedStyle|yaml.SingleQuotedStyle) != 0 {
			dst.Style = style
		}
		if dst.Style == 0 && dst.Tag == "!!str" && dst.Value == "" {
			dst.Style = yaml.DoubleQuotedStyle // keep `key: ""` instead of a bare `key:`
		}
	}
}

// pruneDefaults drops mapping entries of n that equal their default in def,
// so a newly added section only spells out what differs.
func pruneDefaults(n, def *yaml.Node) *yaml.Node {
	if n.Kind != yaml.MappingNode || def == nil || def.Kind != yaml.MappingNode {
		return n
	}
	out := *n
	out.Content = nil
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i], n.Content[i+1]
		dval := mappingValue(def, key.Value)
		if !nodeEqual(val, dval) {
			out.Content = append(out.Content, key, pruneDefaults(val, dval))
		}
	}
	return &out
}

// mappingValue returns the value for key in mapping m, or nil.
func mappingValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	if i := mappingIndex(m, key); i >= 0 {
		return m.Content[i+1]
	}
	return nil
}

// nodeEqual reports whether two nodes encode to the same YAML. An empty
// sequence or mapping equals a missing (nil) default.
func nodeEqual(a, b *yaml.Node) bool {
	if b == nil {
		return (a.Kind == yaml.SequenceNode || a.Kind == yaml.MappingNode) && len(a.Content) == 0
	}
	ea, errA := yaml.Marshal(a)
	eb, errB := yaml.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(ea, eb)
}

// mappingIndex returns the index of key in mapping node m, or -1.
func mappingIndex(m *yaml.Node, key string) int {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i
		}
	}
	return -1
}

func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".meowflix-*.yaml.tmp")
	if err != nil {
		return fmt.Errorf("create temp config: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write temp config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp config: %w", err)
	}
	if fi, err := os.Stat(path); err == nil {
		_ = os.Chmod(tmpName, fi.Mode().Perm())
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("replace config: %w", err)
	}
	return nil
}

// WriteRaw atomically replaces the config file with data as-is (used by the
// settings page's YAML editor, after the caller has validated it).
func WriteRaw(path string, data []byte) error {
	return writeFileAtomic(path, data)
}
