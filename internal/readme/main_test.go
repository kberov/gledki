package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// speedText is internal/readme/speed.md in [newRoot]. It is a value in the
// stash, so its tag is not executed.
const speedText = "## Speed\n\nby hand ${not executed}\n"

// newRoot copies testdata/demo into a temporary directory and writes the
// template internal/readme/README.md in it.
func newRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("testdata/demo")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "internal", "readme")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpl := "${# Made into README.md by make readme.}\n# Demo\n\n${overview}${speed}\n${doc}\n## Examples\n\n${examples}\n"
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(tmpl), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "speed.md"), []byte(speedText), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestRender(t *testing.T) {
	out, err := render(newRoot(t))
	if err != nil {
		t.Fatal(err)
	}
	got := string(out)
	if !strings.HasPrefix(got, "# Demo\n\n") {
		t.Errorf("does not start with the heading:\n%s", got)
	}
	for _, want := range []string{"## Usage\n", "### Run (Quick)", "write `x` with ${x}."} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
	features, speed, details := strings.Index(got, "## Features\n"), strings.Index(got, "\n"+speedText+"\n"), strings.Index(got, "## Details\n")
	if features < 0 || speed < features || details < speed {
		t.Errorf("the Speed section is not between Features and Details:\n%s", got)
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("two empty lines in:\n%s", got)
	}
	if strings.Contains(got, "Made into README.md") {
		t.Errorf("the comment is in:\n%s", got)
	}
}

func TestRunCheck(t *testing.T) {
	root := newRoot(t)
	readme := filepath.Join(root, "README.md")
	var stderr bytes.Buffer
	if err := run(root, true, &stderr); err == nil || !strings.Contains(err.Error(), "make readme") {
		t.Fatalf("check without README.md: %v", err)
	}
	if err := run(root, false, &stderr); err != nil {
		t.Fatal(err)
	}
	want, err := render(root)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(readme)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("README.md:\n%s\nwant:\n%s", got, want)
	}
	if err := run(root, true, &stderr); err != nil {
		t.Fatalf("check after run: %v", err)
	}
	changed := append(bytes.Clone(got), "by hand\n"...)
	if err := os.WriteFile(readme, changed, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(root, true, &stderr); err == nil || !strings.Contains(err.Error(), "make readme") {
		t.Fatalf("check of a changed README.md: %v", err)
	}
	if got, _ := os.ReadFile(readme); !bytes.Equal(got, changed) {
		t.Fatal("the check changed README.md")
	}
}

func TestRenderNoSpeedFile(t *testing.T) {
	root := newRoot(t)
	if err := os.Remove(filepath.Join(root, "internal", "readme", "speed.md")); err != nil {
		t.Fatal(err)
	}
	if _, err := render(root); err == nil || !strings.Contains(err.Error(), "speed.md") {
		t.Fatalf("err = %v, want one with speed.md", err)
	}
}
