package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
)

// program is the source of the module with its types.
type program struct {
	fset *token.FileSet
	root string // of the module, for the names of files in reports
	// pkgs are the packages of the module, each after the ones it imports.
	pkgs []*srcPkg
	// imports finds the package of an import path: the ones of the module
	// as in pkgs, others from their export data.
	imports types.ImporterFrom
}

// srcPkg is a package of the module, checked from its source.
type srcPkg struct {
	files []*ast.File
	src   [][]byte // of files
	types *types.Package
	info  *types.Info
}

// listed is a package as go list prints it.
type listed struct {
	ImportPath string
	Dir        string
	Export     string
	GoFiles    []string
	ImportMap  map[string]string
	Module     *struct {
		Main bool
		Dir  string
	}
	Error *struct{ Err string }
}

// load reads the packages of patterns and all they import. Those of the
// module are checked from their source and refer to each other, so that a
// field or function is the same object wherever it is used; the others
// (the standard library, Gio) come from the export data of the build.
//
// The packages are always those for Windows on amd64, so the result does
// not depend on the machine. Test files are left out.
func load(dir string, patterns ...string) (*program, error) {
	pkgs, err := goList(dir, patterns)
	if err != nil {
		return nil, err
	}
	p := &program{fset: token.NewFileSet()}
	imp := &moduleImporter{own: map[string]*types.Package{}, export: map[string]string{}}
	imp.other = importer.ForCompiler(p.fset, "gc", imp.open).(types.ImporterFrom)
	p.imports = imp
	for _, l := range pkgs {
		if l.Module == nil || !l.Module.Main {
			imp.export[l.ImportPath] = l.Export
		}
	}
	for _, l := range pkgs {
		if l.Module == nil || !l.Module.Main {
			continue
		}
		p.root = l.Module.Dir
		s, err := check(p.fset, l, imp)
		if err != nil {
			return nil, err
		}
		imp.own[l.ImportPath] = s.types
		p.pkgs = append(p.pkgs, s)
	}
	return p, nil
}

// goList runs go list in dir. Packages come after the ones they import.
func goList(dir string, patterns []string) ([]listed, error) {
	args := append([]string{"list", "-export", "-deps",
		"-json=ImportPath,Dir,Export,GoFiles,ImportMap,Module,Error"}, patterns...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0", "GOPROXY=off")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("go list: %w\n%s", err, stderr.Bytes())
	}
	var pkgs []listed
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var l listed
		if err := dec.Decode(&l); errors.Is(err, io.EOF) {
			return pkgs, nil
		} else if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		if l.Error != nil {
			return nil, fmt.Errorf("go list: %s: %s", l.ImportPath, l.Error.Err)
		}
		pkgs = append(pkgs, l)
	}
}

// check parses and type-checks a package of the module.
func check(fset *token.FileSet, l listed, imp *moduleImporter) (*srcPkg, error) {
	s := &srcPkg{info: &types.Info{
		Types:     map[ast.Expr]types.TypeAndValue{},
		Defs:      map[*ast.Ident]types.Object{},
		Uses:      map[*ast.Ident]types.Object{},
		Implicits: map[ast.Node]types.Object{},
	}}
	// go test repeats a cached result unless a file or folder it has read
	// changed. Reading the folder makes a new file count.
	if _, err := os.ReadDir(l.Dir); err != nil {
		return nil, err
	}
	for _, name := range l.GoFiles {
		name = filepath.Join(l.Dir, name)
		src, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		s.files = append(s.files, f)
		s.src = append(s.src, src)
	}
	conf := types.Config{Importer: mapped{imp, l.ImportMap}, Sizes: types.SizesFor("gc", "amd64")}
	var err error
	s.types, err = conf.Check(l.ImportPath, fset, s.files, s.info)
	return s, err
}

// moduleImporter finds the packages of the module in own and all others
// by their export data.
type moduleImporter struct {
	own    map[string]*types.Package
	export map[string]string // import path → file
	other  types.ImporterFrom
}

func (m *moduleImporter) open(path string) (io.ReadCloser, error) {
	name := m.export[path]
	if name == "" {
		return nil, fmt.Errorf("no export data for %s", path)
	}
	return os.Open(name)
}

func (m *moduleImporter) Import(path string) (*types.Package, error) {
	return m.ImportFrom(path, "", 0)
}

func (m *moduleImporter) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if p := m.own[path]; p != nil {
		return p, nil
	}
	return m.other.ImportFrom(path, dir, mode)
}

// mapped resolves the import paths of one package by its ImportMap
// (vendored packages) first.
type mapped struct {
	*moduleImporter
	paths map[string]string
}

func (m mapped) Import(path string) (*types.Package, error) { return m.ImportFrom(path, "", 0) }

func (m mapped) ImportFrom(path, dir string, mode types.ImportMode) (*types.Package, error) {
	if to := m.paths[path]; to != "" {
		path = to
	}
	return m.moduleImporter.ImportFrom(path, dir, mode)
}
