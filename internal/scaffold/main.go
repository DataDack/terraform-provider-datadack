// Command scaffold makes the files of a new resource: the resource, its lookup,
// a test and examples. Run it from the repository's root:
//
//	go run ./internal/scaffold -service compute -name ssh_key -type SSHKey
package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"
)

//go:embed templates
var templates embed.FS

type resource struct{ Service, Name, Type, Var, Text string }

func main() {
	var r resource
	flag.StringVar(&r.Service, "service", "", "the folder under internal/service, such as compute")
	flag.StringVar(&r.Name, "name", "", "the name without datadack_, such as ssh_key")
	flag.StringVar(&r.Type, "type", "", "the library's type, such as SSHKey")
	flag.Parse()
	files, err := create(".", r)
	if err != nil {
		fmt.Fprintln(os.Stderr, "scaffold:", err)
		os.Exit(1)
	}
	fmt.Println("Made:")
	for _, f := range files {
		fmt.Println("  " + f)
	}
	fmt.Printf("\nNext: add %s.New%s and %s.New%sData to internal/provider/provider.go,\nfill in every TODO, then run make docs check.\n", r.Service, r.Type, r.Service, r.Type)
}

func create(root string, r resource) ([]string, error) {
	word := regexp.MustCompile(`^[a-z][a-z0-9]*(_[a-z0-9]+)*$`)
	if !word.MatchString(r.Service) || !word.MatchString(r.Name) || !regexp.MustCompile(`^[A-Z][A-Za-z0-9]*$`).MatchString(r.Type) {
		return nil, fmt.Errorf("give -service, -name (like ssh_key) and -type (like SSHKey)")
	}
	r.Text = strings.ReplaceAll(r.Name, "_", " ")
	parts := strings.Split(r.Name, "_")
	for i := 1; i < len(parts); i++ {
		parts[i] = strings.ToUpper(parts[i][:1]) + parts[i][1:]
	}
	r.Var = strings.Join(parts, "")
	service, name := "internal/service/"+r.Service+"/"+r.Name, "datadack_"+r.Name
	targets := map[string]string{
		"resource.go.tmpl":    service + "_resource.go",
		"data_source.go.tmpl": service + "_data_source.go",
		"test.go.tmpl":        service + "_test.go",
		"resource.tf.tmpl":    "examples/resources/" + name + "/resource.tf",
		"import.sh.tmpl":      "examples/resources/" + name + "/import.sh",
		"data-source.tf.tmpl": "examples/data-sources/" + name + "/data-source.tf",
	}
	for _, to := range targets {
		if _, err := os.Stat(filepath.Join(root, to)); err == nil {
			return nil, fmt.Errorf("%s exists already; nothing was made", to)
		}
	}
	var made []string
	err := fs.WalkDir(templates, "templates", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		to := targets[d.Name()]
		if to == "" {
			return fmt.Errorf("no target for the template %s", d.Name())
		}
		t, err := template.New(d.Name()).Delims("<<", ">>").ParseFS(templates, path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, to)), 0o755); err != nil {
			return err
		}
		f, err := os.Create(filepath.Join(root, to))
		if err != nil {
			return err
		}
		if err := t.Execute(f, r); err != nil {
			_ = f.Close()
			return err
		}
		made = append(made, to)
		return f.Close()
	})
	return made, err
}
