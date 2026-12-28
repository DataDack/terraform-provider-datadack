package main

import (
	"go/format"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreate(t *testing.T) {
	root := t.TempDir()
	files, err := create(root, resource{Service: "compute", Name: "ssh_key", Type: "SSHKey"})
	if err != nil || len(files) != 6 {
		t.Fatalf("%v %v", files, err)
	}
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "<<") {
			t.Errorf("%s has an unfilled template mark", f)
		}
		if !strings.HasSuffix(f, ".go") {
			continue
		}
		if nice, err := format.Source(b); err != nil || string(nice) != string(b) {
			t.Errorf("%s is not formatted Go: %v", f, err)
		}
	}
	if _, err := create(root, resource{Service: "compute", Name: "ssh_key", Type: "SSHKey"}); err == nil {
		t.Error("existing files were overwritten")
	}
	if _, err := create(root, resource{Service: "../x", Name: "a", Type: "A"}); err == nil {
		t.Error("a path was accepted as a service")
	}
}
