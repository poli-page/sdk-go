// Command apisymbols prints, one per line, the public symbols of a git ref that
// the working tree no longer has. The public symbols are the exported names of
// every package that is neither internal nor a command, with the methods and
// fields of its types. scripts/check-contract-version.sh runs it from the module
// root.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/importer"
	"go/token"
	"go/types"
	"io"
	"log"
	"os"
	"os/exec"
	"slices"
	"strings"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) != 2 {
		log.Fatal("usage: apisymbols <git ref>")
	}
	removed, err := removedSince(os.Args[1])
	if err != nil {
		log.Fatalf("apisymbols: %v", err)
	}
	for _, symbol := range removed {
		fmt.Println(symbol)
	}
}

func removedSince(ref string) ([]string, error) {
	archive, err := output(".", nil, "git", "archive", ref)
	if err != nil {
		return nil, err
	}
	released, err := os.MkdirTemp("", "apisymbols-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(released) }()
	if _, err := output(released, archive, "tar", "-xf", "-"); err != nil {
		return nil, err
	}
	before, err := publicSymbols(released)
	if err != nil {
		return nil, err
	}
	after, err := publicSymbols(".")
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(before, func(symbol string) bool {
		_, kept := slices.BinarySearch(after, symbol)
		return kept
	}), nil
}

// output runs a command in dir and returns what it printed.
func output(dir string, stdin []byte, name string, args ...string) ([]byte, error) {
	cmd := exec.Command(name, args...) //nolint:gosec // G204: git, tar and go, run by the release script
	cmd.Dir = dir
	cmd.Stdin = bytes.NewReader(stdin)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return out, nil
}

// publicSymbols lists, sorted, the public symbols of the module in dir. It
// type-checks them from the compiler's export data, so that an alias to an
// internal type lists that type's fields and methods.
func publicSymbols(dir string) ([]string, error) {
	out, err := output(dir, nil, "go", "list", "-export", "-deps", "-json=ImportPath,Name,Export,DepOnly", "./...")
	if err != nil {
		return nil, err
	}
	exports := map[string]string{}
	var public []string
	for decoder := json.NewDecoder(bytes.NewReader(out)); decoder.More(); {
		var p struct {
			ImportPath, Name, Export string
			DepOnly                  bool
		}
		if err := decoder.Decode(&p); err != nil {
			return nil, err
		}
		exports[p.ImportPath] = p.Export
		if !p.DepOnly && p.Name != "main" && !slices.Contains(strings.Split(p.ImportPath, "/"), "internal") {
			public = append(public, p.ImportPath)
		}
	}

	compiled := importer.ForCompiler(token.NewFileSet(), "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
	var symbols []string
	for _, path := range public {
		pkg, err := compiled.Import(path)
		if err != nil {
			return nil, err
		}
		for _, name := range pkg.Scope().Names() {
			object := pkg.Scope().Lookup(name)
			if !object.Exported() {
				continue
			}
			symbol := pkg.Name() + "." + name
			symbols = append(symbols, symbol)
			if typeName, ok := object.(*types.TypeName); ok {
				for _, member := range members(typeName.Type()) {
					symbols = append(symbols, symbol+"."+member)
				}
			}
		}
	}
	slices.Sort(symbols)
	return symbols, nil
}

// members are the exported methods, those of a pointer receiver included, and
// fields of a type.
func members(t types.Type) []string {
	t = types.Unalias(t)
	receiver := t
	if !types.IsInterface(t) {
		receiver = types.NewPointer(t)
	}
	var objects []types.Object
	methods := types.NewMethodSet(receiver)
	for i := range methods.Len() {
		objects = append(objects, methods.At(i).Obj())
	}
	if fields, ok := t.Underlying().(*types.Struct); ok {
		for i := range fields.NumFields() {
			objects = append(objects, fields.Field(i))
		}
	}
	var names []string
	for _, object := range objects {
		if object.Exported() {
			names = append(names, object.Name())
		}
	}
	return names
}
