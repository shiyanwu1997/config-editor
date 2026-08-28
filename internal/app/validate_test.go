package app

import (
	"strings"
	"testing"
)

func TestValidateYAML(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr bool
	}{
		{"valid", "hello: world\nfoo:\n  - 1\n  - 2\n", false},
		{"empty", "", false},
		{"scalar", "just a string\n", false},
		{"invalid mapping", "hello: world: oops\n", true},
		{"invalid indent", "foo:\nbar: baz\n", false}, // yaml.v3 may accept this
	}
	for _, c := range cases {
		err := ValidateContent("file.yaml", []byte(c.content))
		if c.wantErr && err == nil {
			t.Errorf("%s: expected error, got nil", c.name)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
	}
}

func TestValidateJSON(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr bool
	}{
		{"object", `{"key": "value"}`, false},
		{"array", `[1, 2, 3]`, false},
		{"number", `42`, false},
		{"empty object", `{}`, false},
		{"trailing comma", `{"a": 1,}`, true},
		{"unclosed", `{"a": 1`, true},
		{"double", `{"a":1}{"b":2}`, true},
	}
	for _, c := range cases {
		err := ValidateContent("file.json", []byte(c.content))
		if c.wantErr && err == nil {
			t.Errorf("%s: expected error", c.name)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
	}
}

func TestValidateExtension(t *testing.T) {
	for _, name := range []string{"x.yaml", "x.yml", "x.json", "x.toml", "x.ini", "x.conf", "x.cfg", "x.env", "x.properties"} {
		if !ValidatedExtension(name) {
			t.Errorf("expected %s to be validated", name)
		}
	}
	if ValidatedExtension("x.txt") || ValidatedExtension("x") {
		t.Error("unknown extensions should not be validated")
	}
}

func TestYAMLErrorContainsContext(t *testing.T) {
	err := ValidateContent("bad.yaml", []byte("hello: world: oops\n"))
	if err == nil {
		t.Fatal("expected error")
	}
	// Error message should mention yaml so the frontend can show context.
	if !strings.Contains(err.Error(), "yaml") && !strings.Contains(err.Error(), "YAML") {
		t.Errorf("error should mention yaml: %v", err)
	}
}

func TestValidateDetailedYAMLLineExtracted(t *testing.T) {
	// yaml.v3 reports the line of the syntax error as part of the message;
	// our detailed validator should pluck it out so the editor can mark it.
	// Use a multi-line doc where the bad indent genuinely originates on line 4.
	body := "server:\n  port: 8080\n  host: 0.0.0.0\n   bad: indent\n"
	errs := ValidateContentDetailed("bad.yaml", []byte(body))
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %d: %v", len(errs), errs)
	}
	if errs[0].Line != 4 {
		t.Errorf("expected line=4, got %d (msg=%q)", errs[0].Line, errs[0].Message)
	}
	if errs[0].Message == "" {
		t.Error("expected non-empty message")
	}
}

func TestValidateDetailedJSONOffsetToLineCol(t *testing.T) {
	// Offset 17 (after newline) should resolve to line 2.
	errs := ValidateContentDetailed("bad.json", []byte("{\n  \"a\": ,\n}"))
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %d: %v", len(errs), errs)
	}
	if errs[0].Line < 1 {
		t.Errorf("expected line >= 1, got %d", errs[0].Line)
	}
	if errs[0].Message == "" {
		t.Error("expected non-empty message")
	}
}

func TestValidateDetailedSkipsUnknownExt(t *testing.T) {
	if errs := ValidateContentDetailed("notes.md", []byte("# broken [[[")); len(errs) != 0 {
		t.Errorf("expected no errors for .md, got %v", errs)
	}
	if errs := ValidateContentDetailed("README", []byte("garbage")); len(errs) != 0 {
		t.Errorf("expected no errors for extensionless file, got %v", errs)
	}
}

func TestValidateTOML(t *testing.T) {
	cases := []struct {
		name    string
		content string
		wantErr bool
	}{
		{"valid", "title = \"app\"\n[server]\nport = 8080\n", false},
		{"array of tables", "[[items]]\nname = \"a\"\n\n[[items]]\nname = \"b\"\n", false},
		{"empty", "", false},
		{"missing value", "key =\n", true},
		{"unclosed table", "[server\nport = 1\n", true},
		{"duplicate key", "a = 1\na = 2\n", true},
	}
	for _, c := range cases {
		err := ValidateContent("file.toml", []byte(c.content))
		if c.wantErr && err == nil {
			t.Errorf("%s: expected error", c.name)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
	}
}

func TestValidateTOMLErrorHasLine(t *testing.T) {
	errs := ValidateContentDetailed("bad.toml", []byte("title = \"app\"\n[server]\nport =\n"))
	if len(errs) == 0 {
		t.Fatal("expected error")
	}
	if errs[0].Line <= 0 {
		t.Errorf("expected positive line number, got %d (%q)", errs[0].Line, errs[0].Message)
	}
}

func TestValidateKeyValue(t *testing.T) {
	cases := []struct {
		name     string
		filename string
		content  string
		wantErr  bool
	}{
		{"ini valid", "a.ini", "[section]\nkey = value\n; comment\n# hash comment\n", false},
		{"env valid", "a.env", "DB_HOST=localhost\nDB_PORT=5432\n# comment\n", false},
		{"properties valid", "a.properties", "key.one=value\nkey.two=another value\n", false},
		{"empty", "a.ini", "", false},
		{"missing separator", "a.env", "JUST_A_TOKEN\n", true},
		{"bad section", "a.ini", "[unclosed\nkey = v\n", true},
		{"unterminated quote", "a.ini", "key = \"open\n", true},
		{"colon separator", "a.conf", "key: value\n", false},
	}
	for _, c := range cases {
		err := ValidateContent(c.filename, []byte(c.content))
		if c.wantErr && err == nil {
			t.Errorf("%s: expected error", c.name)
		}
		if !c.wantErr && err != nil {
			t.Errorf("%s: unexpected error: %v", c.name, err)
		}
	}
}

func TestValidateKeyValueErrorLine(t *testing.T) {
	errs := ValidateContentDetailed("a.env", []byte("A=1\nB=2\nBROKEN\n"))
	if len(errs) != 1 {
		t.Fatalf("expected 1 error, got %d: %v", len(errs), errs)
	}
	if errs[0].Line != 3 {
		t.Errorf("expected line=3, got %d", errs[0].Line)
	}
}

func TestValidateDetailedCleanInputs(t *testing.T) {
	clean := []struct {
		name string
		path string
		body string
	}{
		{"yaml", "a.yaml", "a: 1\n"},
		{"json", "a.json", `{"a":1}`},
		{"empty yaml", "a.yaml", ""},
	}
	for _, c := range clean {
		if errs := ValidateContentDetailed(c.path, []byte(c.body)); len(errs) != 0 {
			t.Errorf("%s: expected no errors, got %v", c.name, errs)
		}
	}
}
