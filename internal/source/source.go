// Package source finds the Go declarations behind an application's route
// handlers.
package source

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"

	"golang.org/x/tools/go/packages"
)

// Program is an application's parsed packages, keyed by import path.
type Program struct {
	pkgs map[string]*packages.Package
}

// Load parses every package of the module in appDir.
func Load(appDir string) (*Program, error) {
	cfg := &packages.Config{
		Dir: appDir,
		Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax |
			packages.NeedImports | packages.NeedTypes | packages.NeedTypesInfo,
	}
	list, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("source: load %s: %w", appDir, err)
	}
	p := &Program{pkgs: map[string]*packages.Package{}}
	var errs []string
	for _, pkg := range list {
		for _, e := range pkg.Errors {
			errs = append(errs, e.Error())
		}
		p.pkgs[pkg.PkgPath] = pkg
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("source: %s", strings.Join(errs, "; "))
	}

	return p, nil
}

// FuncIn is [Program.Func] plus the package that declares it.
func (p *Program) FuncIn(s Symbol) (*ast.FuncDecl, *packages.Package) {
	fd := p.Func(s)
	if fd == nil {
		return nil, nil
	}

	return fd, p.pkgs[s.Package]
}

// Decl returns the declaration of an application function or method, and its
// package, or nils for functions outside the application.
func (p *Program) Decl(fn *types.Func) (*ast.FuncDecl, *packages.Package) {
	if fn == nil || fn.Pkg() == nil {
		return nil, nil
	}
	pkg := p.pkgs[fn.Pkg().Path()]
	if pkg == nil {
		return nil, nil
	}
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			if fd, ok := decl.(*ast.FuncDecl); ok && pkg.TypesInfo.Defs[fd.Name] == fn.Origin() {
				return fd, pkg
			}
		}
	}

	return nil, nil
}

// Packages returns the loaded packages.
func (p *Program) Packages() []*packages.Package {
	out := make([]*packages.Package, 0, len(p.pkgs))
	for _, pkg := range p.pkgs {
		out = append(out, pkg)
	}

	return out
}

// Func returns the declaration a symbol names: the function, the method, or
// for a closure the function that encloses it. It returns nil when the symbol
// is outside the application or can't be found.
func (p *Program) Func(s Symbol) *ast.FuncDecl {
	pkg := p.pkgs[s.Package]
	if pkg == nil || s.Kind == Unknown {
		return nil
	}
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok || fd.Name.Name != s.Name {
				continue
			}
			if (s.Kind == Method) != (fd.Recv != nil) {
				continue
			}
			if s.Kind == Method && recvName(fd) != s.Recv {
				continue
			}

			return fd
		}
	}

	return nil
}

// Symbol parses a handler name, resolving its package against the loaded
// packages first.
func (p *Program) Symbol(raw string) Symbol {
	return ParseSymbolWith(raw, func(path string) bool { _, ok := p.pkgs[path]; return ok })
}

// PackageName returns the declared name of the package at path, or "".
func (p *Program) PackageName(path string) string {
	if pkg := p.pkgs[path]; pkg != nil {
		return pkg.Name
	}

	return ""
}

// PackageDoc returns the package's doc comment, or "".
func (p *Program) PackageDoc(path string) string {
	pkg := p.pkgs[path]
	if pkg == nil {
		return ""
	}
	for _, f := range pkg.Syntax {
		if f.Doc != nil {
			return f.Doc.Text()
		}
	}

	return ""
}

func recvName(fd *ast.FuncDecl) string {
	if fd.Recv == nil || len(fd.Recv.List) == 0 {
		return ""
	}
	t := fd.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	switch t := t.(type) {
	case *ast.Ident:
		return t.Name
	case *ast.IndexExpr: // generic receiver T[P]
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.IndexListExpr:
		if id, ok := t.X.(*ast.Ident); ok {
			return id.Name
		}
	}

	return ""
}

// TypeDocs returns a type's doc comment and its struct fields' doc comments
// (keyed by Go field name), or empty values for types outside the
// application.
func (p *Program) TypeDocs(tn *types.TypeName) (string, map[string]string) {
	if tn == nil || tn.Pkg() == nil {
		return "", nil
	}
	pkg := p.pkgs[tn.Pkg().Path()]
	if pkg == nil {
		return "", nil
	}
	for _, file := range pkg.Syntax {
		for _, decl := range file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gd.Specs {
				ts, ok := spec.(*ast.TypeSpec)
				if !ok || ts.Name.Pos() != tn.Pos() {
					continue
				}
				doc := ts.Doc
				if doc == nil && len(gd.Specs) == 1 {
					doc = gd.Doc
				}
				fields := map[string]string{}
				if st, ok := ts.Type.(*ast.StructType); ok {
					for _, f := range st.Fields.List {
						text := f.Doc.Text()
						if text == "" {
							text = f.Comment.Text()
						}
						for _, n := range f.Names {
							if text != "" {
								fields[n.Name] = strings.TrimSpace(text)
							}
						}
					}
				}

				return strings.TrimSpace(doc.Text()), fields
			}
		}
	}

	return "", nil
}
