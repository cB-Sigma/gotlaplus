package gosrc

import (
	"embed"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// The standard library packages gotlaplus understands by replacing them
// with small Go versions of its own, written in the subset it translates.
//
//go:embed all:_stubs
var stubs embed.FS

// unit is a package whose function bodies are translated.
type unit struct {
	pkg   *types.Package
	files []*ast.File
	inits []*types.Initializer
}

// loader type-checks the program and everything it imports. Packages from
// the user's module and the stand-ins in _stubs are kept in full; the rest
// of the standard library is only type-checked, without function bodies.
type loader struct {
	fset  *token.FileSet
	info  *types.Info
	lines map[string][]string
	pkgs  map[string]*types.Package
	units []*unit // in dependency order
	busy  map[string]bool
}

func newLoader() *loader {
	return &loader{fset: token.NewFileSet(), lines: map[string][]string{}, pkgs: map[string]*types.Package{}, busy: map[string]bool{},
		info: &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{},
			Uses: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
			Implicits: map[ast.Node]types.Object{}, Instances: map[*ast.Ident]types.Instance{}}}
}

func (ld *loader) Import(p string) (*types.Package, error) { return ld.ImportFrom(p, ".", 0) }

func (ld *loader) ImportFrom(p, dir string, _ types.ImportMode) (*types.Package, error) {
	if p == "unsafe" {
		return types.Unsafe, nil
	}
	if pkg, ok := ld.pkgs[p]; ok {
		return pkg, nil
	}
	if ld.busy[p] {
		return nil, fmt.Errorf("import cycle through %s", p)
	}
	ld.busy[p] = true
	defer delete(ld.busy, p)

	if entries, _ := fs.Glob(stubs, path.Join("_stubs", p, "*.go")); len(entries) > 0 {
		var files []*ast.File
		for _, name := range entries {
			e := path.Base(name)
			src, _ := stubs.ReadFile(name)
			shown := "gotlaplus/" + p + "/" + e
			f, err := parser.ParseFile(ld.fset, shown, src, parser.SkipObjectResolution|parser.ParseComments)
			if err != nil {
				return nil, err
			}
			ld.lines[shown] = strings.Split(string(src), "\n")
			files = append(files, f)
		}
		return ld.check(p, files, dir, true)
	}
	bctx := build.Default
	bctx.Dir = dir // where the go command resolves module paths
	bp, err := bctx.Import(p, dir, 0)
	if err != nil {
		return nil, err
	}
	var files []*ast.File
	for _, name := range bp.GoFiles {
		full := filepath.Join(bp.Dir, name)
		src, err := os.ReadFile(full)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(ld.fset, full, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		if !bp.Goroot {
			ld.lines[full] = strings.Split(string(src), "\n")
		}
		files = append(files, f)
	}
	return ld.check(p, files, bp.Dir, !bp.Goroot)
}

// check type-checks one package. With keep, its bodies are recorded so that
// they can be translated.
func (ld *loader) check(p string, files []*ast.File, dir string, keep bool) (*types.Package, error) {
	conf := types.Config{Importer: importerFrom{ld, dir}, FakeImportC: true, IgnoreFuncBodies: !keep}
	var info *types.Info
	if keep {
		info = ld.info
	} else {
		conf.Error = func(error) {} // the standard library is not ours to fix
	}
	name := path.Base(p)
	if len(files) > 0 {
		name = files[0].Name.Name
	}
	_ = name
	pkg, err := conf.Check(p, ld.fset, files, info)
	if err != nil && keep {
		return nil, err
	}
	ld.pkgs[p] = pkg
	if keep {
		ld.units = append(ld.units, &unit{pkg: pkg, files: files, inits: append([]*types.Initializer(nil), ld.info.InitOrder...)})
	}
	return pkg, nil
}

// importerFrom resolves imports relative to one package's directory.
type importerFrom struct {
	ld  *loader
	dir string
}

func (i importerFrom) Import(p string) (*types.Package, error) { return i.ld.ImportFrom(p, i.dir, 0) }
func (i importerFrom) ImportFrom(p, _ string, m types.ImportMode) (*types.Package, error) {
	return i.ld.ImportFrom(p, i.dir, m)
}

// load reads and type-checks the user's files as one package.
func (ld *loader) load(files []string) (*unit, error) {
	var parsed []*ast.File
	for _, name := range files {
		src, err := os.ReadFile(name)
		if err != nil {
			return nil, err
		}
		f, err := parser.ParseFile(ld.fset, name, src, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		ld.lines[name] = strings.Split(string(src), "\n")
		parsed = append(parsed, f)
	}
	dir, err := filepath.Abs(filepath.Dir(files[0]))
	if err != nil {
		return nil, err
	}
	if _, err := ld.check(parsed[0].Name.Name, parsed, dir, true); err != nil {
		return nil, fmt.Errorf("the Go code does not compile: %w\n(gotlaplus uses its own smaller versions of bytes, context, errors, slices, sort, strconv, strings, sync/atomic and time; a name one of them lacks shows up as undefined)", err)
	}
	return ld.units[len(ld.units)-1], nil
}
