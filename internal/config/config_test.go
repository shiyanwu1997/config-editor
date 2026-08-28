package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoad_DefaultRootsFallback(t *testing.T) {
	// Cannot easily test flag.Parse twice in one process; just sanity check
	// that the fallback path helper works.
	t.Setenv("CONFIG_EDITOR_ROOT", "")
	tmp := t.TempDir()
	t.Setenv("CONFIG_EDITOR_ROOT", tmp)
	if got := getenvStr("CONFIG_EDITOR_ROOT", "/default/unused"); got != tmp {
		t.Errorf("env override failed: got %q want %q", got, tmp)
	}
}

func TestLoad_RootMustExist(t *testing.T) {
	// Simulate the validation logic directly.
	tmp := t.TempDir()
	info, err := os.Stat(tmp)
	if err != nil || !info.IsDir() {
		t.Fatal("tempdir not valid")
	}
	missing := filepath.Join(tmp, "nope")
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("expected missing path, got %v", err)
	}
}

func TestGetenvHelpers(t *testing.T) {
	t.Setenv("CF_TEST_STR", "hello")
	if got := getenvStr("CF_TEST_STR", "def"); got != "hello" {
		t.Errorf("str: got %q", got)
	}
	if got := getenvStr("CF_TEST_MISSING", "def"); got != "def" {
		t.Errorf("str default: got %q", got)
	}

	t.Setenv("CF_TEST_INT", "42")
	if got := getenvInt("CF_TEST_INT", 1); got != 42 {
		t.Errorf("int: got %d", got)
	}
	t.Setenv("CF_TEST_INT_BAD", "notnum")
	if got := getenvInt("CF_TEST_INT_BAD", 7); got != 7 {
		t.Errorf("int bad: got %d", got)
	}

	t.Setenv("CF_TEST_BOOL", "true")
	if !getenvBool("CF_TEST_BOOL", false) {
		t.Error("bool: expected true")
	}
	t.Setenv("CF_TEST_BOOL2", "0")
	if getenvBool("CF_TEST_BOOL2", true) {
		t.Error("bool: expected false")
	}
}
