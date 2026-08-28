package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// ValidationError describes a single syntax problem with line/column info
// when available. Line and Column are 1-based; zero means "unknown".
type ValidationError struct {
	Line    int    `json:"line,omitempty"`
	Column  int    `json:"column,omitempty"`
	Message string `json:"message"`
}

// ValidateContent checks syntax for known config types. Returns nil for
// extensions that aren't validated. The returned error's message includes a
// "YAML" / "JSON" prefix so callers and tests can identify which parser
// failed without inspecting the filename.
func ValidateContent(filename string, content []byte) error {
	errs := ValidateContentDetailed(filename, content)
	if len(errs) == 0 {
		return nil
	}
	prefix := "syntax"
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml":
		prefix = "YAML"
	case ".json":
		prefix = "JSON"
	case ".toml":
		prefix = "TOML"
	case ".ini", ".conf", ".cfg", ".env", ".properties":
		prefix = "INI"
	}
	parts := make([]string, len(errs))
	for i, e := range errs {
		if e.Line > 0 {
			parts[i] = fmt.Sprintf("line %d: %s", e.Line, e.Message)
		} else {
			parts[i] = e.Message
		}
	}
	return fmt.Errorf("%s: %s", prefix, strings.Join(parts, "; "))
}

// ValidateContentDetailed returns one or more typed errors with location
// metadata. Returns nil for extensions that aren't validated.
func ValidateContentDetailed(filename string, content []byte) []ValidationError {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml":
		return validateYAML(content)
	case ".json":
		return validateJSON(content)
	case ".toml":
		return validateTOML(content)
	case ".ini", ".conf", ".cfg", ".env", ".properties":
		return validateKeyValue(content)
	default:
		return nil
	}
}

// ValidatedExtension reports whether ValidateContent will actually parse the
// given filename.
func ValidatedExtension(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".yaml", ".yml", ".json", ".toml", ".ini", ".conf", ".cfg", ".env", ".properties":
		return true
	}
	return false
}

func validateYAML(content []byte) []ValidationError {
	var v interface{}
	err := yaml.Unmarshal(content, &v)
	if err == nil {
		return nil
	}
	// yaml.v3 can return *yaml.TypeError (a slice of errors) for type
	// mismatches during structured decode — but since we decode into
	// interface{}, plain syntax errors are far more common.
	if typeErr, ok := err.(*yaml.TypeError); ok && len(typeErr.Errors) > 0 {
		out := make([]ValidationError, 0, len(typeErr.Errors))
		for _, m := range typeErr.Errors {
			line, msg := splitYAMLLineError(m)
			out = append(out, ValidationError{Line: line, Message: msg})
		}
		return out
	}
	line, msg := splitYAMLLineError(err.Error())
	return []ValidationError{{Line: line, Message: msg}}
}

// splitYAMLLineError extracts a leading "line N:" reference from a yaml
// error message. Returns line=1 when no line is given.
func splitYAMLLineError(msg string) (int, string) {
	msg = strings.TrimSpace(msg)
	// Strip a leading "yaml: " package prefix.
	msg = strings.TrimPrefix(msg, "yaml: ")
	// Common shape: "line 7: did not find expected key"
	const prefix = "line "
	if strings.HasPrefix(msg, prefix) {
		rest := msg[len(prefix):]
		colon := strings.IndexByte(rest, ':')
		if colon > 0 {
			if n, err := strconv.Atoi(rest[:colon]); err == nil && n > 0 {
				return n, strings.TrimSpace(rest[colon+1:])
			}
		}
	}
	return 1, msg
}

func validateJSON(content []byte) []ValidationError {
	dec := json.NewDecoder(strings.NewReader(string(content)))
	var v interface{}
	if err := dec.Decode(&v); err != nil {
		if se, ok := err.(*json.SyntaxError); ok {
			line, col := lineColAt(content, se.Offset)
			return []ValidationError{{Line: line, Column: col, Message: se.Error()}}
		}
		return []ValidationError{{Line: 1, Message: err.Error()}}
	}
	if dec.More() {
		return []ValidationError{{Line: 1, Message: "unexpected trailing content after JSON value"}}
	}
	return nil
}

// lineColAt converts a byte offset into 1-based (line, column) for display.
func lineColAt(content []byte, offset int64) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if offset > int64(len(content)) {
		offset = int64(len(content))
	}
	line := 1
	col := 1
	for i := int64(0); i < offset; i++ {
		if content[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}

func validateTOML(content []byte) []ValidationError {
	var v map[string]interface{}
	md, err := toml.Decode(string(content), &v)
	if err != nil {
		line := 1
		if pe, ok := err.(toml.ParseError); ok {
			line = pe.Position.Line
			return []ValidationError{{Line: line, Column: pe.Position.Col, Message: pe.Error()}}
		}
		return []ValidationError{{Line: line, Message: err.Error()}}
	}
	_ = md
	return nil
}

// validateKeyValue checks INI-style and properties/env-style files: section
// headers, key=value pairs and comments. It is intentionally lenient about
// values (everything after the separator is taken as the value) — the goal is
// to catch structural mistakes like a missing "=" or a stray section header
// bracket, not to enforce a strict grammar.
func validateKeyValue(content []byte) []ValidationError {
	var errs []ValidationError
	lines := strings.Split(string(content), "\n")
	inMultiline := false
	for i, raw := range lines {
		lineNo := i + 1
		line := strings.TrimSpace(raw)
		if inMultiline {
			// Continuation of an indented multiline value (properties format).
			if raw == "" || (len(raw) > 0 && (raw[0] == ' ' || raw[0] == '\t')) {
				continue
			}
			inMultiline = false
		}
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		// Section header: [name] (INI).
		if line[0] == '[' {
			inner := ""
			if strings.HasSuffix(line, "]") {
				inner = line[1 : len(line)-1]
			}
			if inner == "" || strings.ContainsAny(inner, "[]") {
				errs = append(errs, ValidationError{Line: lineNo, Message: "malformed section header"})
			}
			continue
		}
		// Key-value: key = value / key: value (yaml-style conf) / key value.
		eq := strings.Index(line, "=")
		colon := strings.Index(line, ":")
		sep := eq
		if eq < 0 || (colon >= 0 && colon < eq) {
			sep = colon
		}
		if sep <= 0 {
			errs = append(errs, ValidationError{Line: lineNo, Message: "expected key=value (missing separator)"})
			continue
		}
		key := strings.TrimSpace(line[:sep])
		if key == "" || strings.ContainsAny(key, " \t") && !strings.HasPrefix(key, "\"") && !strings.HasPrefix(key, "'") {
			errs = append(errs, ValidationError{Line: lineNo, Message: "invalid key"})
		}
		value := strings.TrimSpace(line[sep+1:])
		if strings.HasPrefix(value, "\"") && !strings.HasSuffix(value, "\"") {
			errs = append(errs, ValidationError{Line: lineNo, Message: "unterminated quoted value"})
		}
	}
	return errs
}
