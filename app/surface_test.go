package app_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestPublicSurface__matches_the_reviewed_inventory covers SDK-AC-3 and
// SDK-TC-3: every importable package exposes exactly the members reviewed in
// app/testdata/public-surface.txt. The inventory records exported functions,
// methods, types, constants, variables, struct fields and interface members,
// embedded ones included, so one new exported member — even with an innocuous
// name — makes this test fail.
func TestPublicSurface__matches_the_reviewed_inventory(t *testing.T) {
	root := moduleRoot(t)
	actual := publicSurface(t, root, modulePath(t, root))
	reviewed := reviewedInventory(t, root)

	missing, extra := inventoryDiff(reviewed, actual)
	if len(missing) > 0 {
		t.Fatalf("members in the reviewed inventory are gone:\n%s", strings.Join(missing, "\n"))
	}
	if len(extra) > 0 {
		t.Fatalf("the public surface carries members outside the reviewed inventory:\n%s", strings.Join(extra, "\n"))
	}
}

// TestPublicSurface__carries_no_console_session_reader covers SDK-AC-3 and
// SDK-TC-3: no member of the importable surface reads a console session — no
// console cookie, no kubeconfig, no session reader — and the app interface
// depends on the SDK's declaration types only.
func TestPublicSurface__carries_no_console_session_reader(t *testing.T) {
	root := moduleRoot(t)
	surface := publicSurface(t, root, modulePath(t, root))
	t.Logf("SDK public surface (%d members)", len(surface))

	// A console session is a console cookie or a kubeconfig (KOSD-C-75); no
	// exported member may be a reader of either.
	forbidden := []string{
		"consolesession", "consolecookie", "sessioncookie",
		"kubeconfig", "serviceaccount", "cookiejar",
	}
	for _, member := range surface {
		lower := strings.ToLower(member)
		for _, bad := range forbidden {
			if strings.Contains(lower, bad) {
				t.Errorf("%s reads a console session", member)
			}
		}
	}

	// Nothing in the module reaches a cluster client or a cookie jar, and the
	// app interface depends on the SDK's declaration types only.
	imports := packageImports(t, root)
	for pkg, paths := range imports {
		for _, path := range paths {
			if strings.HasPrefix(path, "k8s.io/") || path == "net/http/cookiejar" {
				t.Errorf("%s imports %s", pkg, path)
			}
		}
	}
	allowed := map[string]bool{
		"github.com/tsic404/kos-sdk/manifest": true,
		"github.com/tsic404/kos-sdk/validate": true,
	}
	for _, path := range imports["app"] {
		if allowed[path] {
			continue
		}
		if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") {
			t.Errorf("app imports %s; the app interface depends on the SDK's declaration types only", path)
		}
	}
}

// moduleRoot walks up from the test's working directory to the module root.
func moduleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatalf("working directory: %v", err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test directory")
		}
		dir = parent
	}
}

// modulePath reads the module path from go.mod.
func modulePath(t *testing.T, root string) string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}
	for _, line := range strings.Split(string(content), "\n") {
		if path, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.TrimSpace(path)
		}
	}
	t.Fatal("go.mod carries no module path")
	return ""
}

// packageSurface is one importable package's declarations: the exported free
// members, every type declaration and the exported methods declared on each
// type, keyed by the receiver's base name.
type packageSurface struct {
	funcs   []string
	values  []string
	types   map[string]*ast.TypeSpec
	methods map[string][]string
}

// publicSurface lists every importable package's exported members as
// "<import path> <member>", sorted. Packages under internal/ are not importable
// by an author and are left out; every other package is compared, so a member it
// adds fails until the reviewed inventory lists it. An embedded unexported type
// adds no entry of its own, but Go promotes its exported fields and methods into
// the owner, so those members are listed under the owner's name.
func publicSurface(t *testing.T, root string, module string) []string {
	t.Helper()
	packages := map[string]*packageSurface{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if rel == "internal" || strings.HasPrefix(rel, "internal/") {
			return nil
		}
		importPath := module
		if rel != "." {
			importPath += "/" + rel
		}
		pkg := packages[importPath]
		if pkg == nil {
			pkg = &packageSurface{types: map[string]*ast.TypeSpec{}, methods: map[string][]string{}}
			packages[importPath] = pkg
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if !decl.Name.IsExported() {
					continue
				}
				if decl.Recv == nil {
					pkg.funcs = append(pkg.funcs, decl.Name.Name)
					continue
				}
				if len(decl.Recv.List) == 0 {
					continue
				}
				if receiver := receiverName(decl.Recv.List[0].Type); receiver != "" {
					pkg.methods[receiver] = append(pkg.methods[receiver], decl.Name.Name)
				}
			case *ast.GenDecl:
				for _, spec := range decl.Specs {
					switch spec := spec.(type) {
					case *ast.TypeSpec:
						pkg.types[spec.Name.Name] = spec
					case *ast.ValueSpec:
						for _, name := range spec.Names {
							if name.IsExported() {
								pkg.values = append(pkg.values, name.Name)
							}
						}
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk module: %v", err)
	}

	importPaths := make([]string, 0, len(packages))
	for importPath := range packages {
		importPaths = append(importPaths, importPath)
	}
	slices.Sort(importPaths)

	surface := make([]string, 0, len(packages))
	for _, importPath := range importPaths {
		pkg := packages[importPath]
		names := append(slices.Clone(pkg.funcs), pkg.values...)
		for _, typeName := range sortedKeys(pkg.types) {
			if !ast.IsExported(typeName) {
				continue
			}
			names = append(names, typeName)
			names = append(names, typeMembers(typeName, pkg.types[typeName], pkg, map[string]bool{typeName: true})...)
			for _, method := range pkg.methods[typeName] {
				names = append(names, typeName+"."+method)
			}
		}
		slices.Sort(names)
		for _, name := range slices.Compact(names) {
			surface = append(surface, importPath+" "+name)
		}
	}
	slices.Sort(surface)
	return surface
}

// typeMembers lists the exported members a type declaration adds to the
// surface: struct fields and interface methods, and embedded types. An embedded
// exported type is recorded under its own type name; an embedded unexported
// type cannot be named from outside the package, so the exported fields and
// methods Go promotes through it are recorded under the owner instead.
func typeMembers(owner string, spec *ast.TypeSpec, pkg *packageSurface, seen map[string]bool) []string {
	var members []string
	add := func(expr ast.Expr) {
		name := receiverName(expr)
		if name == "" {
			return
		}
		if ast.IsExported(name) {
			members = append(members, owner+"."+name)
			return
		}
		embedded, ok := pkg.types[name]
		if !ok || seen[name] {
			return
		}
		seen[name] = true
		members = append(members, typeMembers(owner, embedded, pkg, seen)...)
		for _, method := range pkg.methods[name] {
			members = append(members, owner+"."+method)
		}
		delete(seen, name)
	}
	switch kind := spec.Type.(type) {
	case *ast.StructType:
		for _, field := range kind.Fields.List {
			if len(field.Names) == 0 {
				add(field.Type)
				continue
			}
			for _, name := range field.Names {
				if name.IsExported() {
					members = append(members, owner+"."+name.Name)
				}
			}
		}
	case *ast.InterfaceType:
		for _, member := range kind.Methods.List {
			if len(member.Names) == 0 {
				add(member.Type)
				continue
			}
			for _, name := range member.Names {
				if name.IsExported() {
					members = append(members, owner+"."+name.Name)
				}
			}
		}
	}
	return members
}

// sortedKeys returns a map's keys in order, so the surface does not depend on
// map iteration.
func sortedKeys[V any](items map[string]V) []string {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// reviewedInventory reads the reviewed member list.
func reviewedInventory(t *testing.T, root string) []string {
	t.Helper()
	content, err := os.ReadFile(filepath.Join(root, "app", "testdata", "public-surface.txt"))
	if err != nil {
		t.Fatalf("read the reviewed inventory: %v", err)
	}
	reviewed := make([]string, 0)
	for _, line := range strings.Split(string(content), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			reviewed = append(reviewed, line)
		}
	}
	slices.Sort(reviewed)
	return reviewed
}

// inventoryDiff reports the reviewed entries the tree no longer carries and the
// tree entries the review does not list.
func inventoryDiff(reviewed, actual []string) (missing, extra []string) {
	for _, member := range reviewed {
		if !slices.Contains(actual, member) {
			missing = append(missing, member)
		}
	}
	for _, member := range actual {
		if !slices.Contains(reviewed, member) {
			extra = append(extra, member)
		}
	}
	return missing, extra
}

// packageImports maps each package of the module to its non-test imports.
func packageImports(t *testing.T, root string) map[string][]string {
	t.Helper()
	imports := map[string][]string{}
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			name := entry.Name()
			if path != root && (strings.HasPrefix(name, ".") || name == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, spec := range file.Imports {
			importPath, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			imports[file.Name.Name] = append(imports[file.Name.Name], importPath)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk module imports: %v", err)
	}
	for pkg, paths := range imports {
		slices.Sort(paths)
		imports[pkg] = slices.Compact(paths)
	}
	return imports
}

func receiverName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.Ident:
		return expr.Name
	case *ast.StarExpr:
		return receiverName(expr.X)
	case *ast.IndexExpr:
		return receiverName(expr.X)
	case *ast.IndexListExpr:
		return receiverName(expr.X)
	case *ast.SelectorExpr:
		return expr.Sel.Name
	default:
		return ""
	}
}
