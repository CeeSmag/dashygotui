package guard

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// refFindings applies A15 to an application: a row that a file names in a text with
// Context.RowRef or as {row:id}, or runs with Context.RunRow, is one that something has the ID of. The
// name is a string, so that no feature uses another (A2), and only this rule sees a typing
// mistake in it before the user does.
//
// An ID counts wherever it is given, in any file that uses the library: to an option, a
// setting, a job, a view, a page or a list of steps, as a literal or by a constant. When a
// row gets an ID that is worked out at run time, any name may be that one, and the rule says
// nothing: a finding must be right.
func refFindings(srcs []Source) []Finding {
	var used []Source
	for _, s := range srcs {
		if InAddons(s.Rel) || importsLibrary(s.File) {
			used = append(used, s)
		}
	}
	consts := stringConsts(srcs)
	ids := map[string]bool{}
	for _, s := range used {
		if !rowIDs(s, consts, ids) {
			return nil
		}
	}
	var out []Finding
	for _, s := range srcs {
		look := func(who, id string, at token.Pos) {
			// The rows of package stdaddons that take no ID have one of the library's own.
			if !ids[id] && !strings.HasPrefix(id, "stdaddons.") {
				out = append(out, Finding{Rule: "A15", File: s.Rel, Line: s.Line(at),
					Msg:  fmt.Sprintf("%s names the row %q, but nothing has that ID", who, id),
					Hint: fmt.Sprintf("write ID: %q in that row's option, setting, view or page, or correct the name", id)})
			}
		}
		calls := InAddons(s.Rel) || importsLibrary(s.File)
		ast.Inspect(s.File, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if calls && namesRow(n) {
					if id, known := stringOf(n.Args[0], s, consts); known {
						look(n.Fun.(*ast.SelectorExpr).Sel.Name, id, n.Pos())
					}
				}
			case *ast.BasicLit: // also in what has nothing to do with the library: it only writes a text
				words, _ := stringLit(n)
				for _, name := range rowInText.FindAllStringSubmatch(words, -1) {
					look("a text", name[1], n.Pos())
				}
			}
			return true
		})
	}
	return out
}

// rowInText is how a text names a row where there is no Context: see dashygotui.Context.RowRef.
var rowInText = regexp.MustCompile(`\{row:([^{}]+)\}`)

// namesRow reports whether call is Context.RowRef or Context.RunRow: a method with that
// name and one argument, called on a variable that can be a Context, which is a pointer.
func namesRow(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || len(call.Args) != 1 || !isOneOf(sel.Sel.Name, "RowRef", "RunRow") {
		return false
	}
	c, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	if c.Obj != nil {
		if param, ok := c.Obj.Decl.(*ast.Field); ok {
			_, ptr := param.Type.(*ast.StarExpr)
			return ptr
		}
	}
	return true
}

// rowIDs adds the IDs that s gives to ids. known is false when a row gets one that only
// running the program can tell.
func rowIDs(s Source, consts map[string]string, ids map[string]bool) (known bool) {
	known = true
	give := func(id ast.Expr, toRow bool) {
		if v, ok := stringOf(id, s, consts); ok {
			ids[v] = true
		} else if toRow {
			known = false
		}
	}
	addon := InAddons(s.Rel)
	ready := aliasOf(s.File, func(p string) bool { return isOneOf(p, libraryPath+"/stdaddons", libraryPath+"/steps") })
	ast.Inspect(s.File, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok && key.Name == "ID" {
						give(kv.Value, addon || isRowType(n.Type, ready))
					}
				}
			}
		case *ast.AssignStmt:
			for i, l := range n.Lhs {
				if sel, ok := l.(*ast.SelectorExpr); ok && sel.Sel.Name == "ID" && len(n.Lhs) == len(n.Rhs) {
					give(n.Rhs[i], addon)
				}
			}
		}
		return true
	})
	return known
}

// isRowType reports whether a composite literal of type t, outside an addons package, is a
// row or opens as one, as opposed to data of the application that has an ID as well. ready
// are the names of the packages of ready-made rows.
func isRowType(t ast.Expr, ready map[string]bool) bool {
	switch x := t.(type) {
	case *ast.IndexExpr: // stdaddons.Toggle[State]
		return isRowType(x.X, ready)
	case *ast.SelectorExpr:
		pkg, ok := x.X.(*ast.Ident)
		return ok && ready[pkg.Name] || isRowType(x.Sel, ready)
	case *ast.Ident:
		return isOneOf(x.Name, "Option", "View", "Page")
	}
	return false
}

// stringConsts are the package-level constants of srcs that are a string literal, by
// package and name, such as "dashboard.PageMain". A name that stands for more than one
// thing is left out.
func stringConsts(srcs []Source) map[string]string {
	out := map[string]string{}
	var unclear []string
	for _, s := range srcs {
		for _, d := range s.File.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.CONST {
				continue
			}
			for _, spec := range gd.Specs {
				for _, name := range spec.(*ast.ValueSpec).Names {
					key := s.File.Name.Name + "." + name.Name
					v, ok := constValue(spec.(*ast.ValueSpec), name.Name)
					if _, seen := out[key]; seen || !ok {
						unclear = append(unclear, key)
					}
					out[key] = v
				}
			}
		}
	}
	for _, key := range unclear {
		delete(out, key)
	}
	return out
}

// constValue is the value vs gives to the constant called name, when it is a string literal.
func constValue(vs *ast.ValueSpec, name string) (string, bool) {
	i := slices.IndexFunc(vs.Names, func(n *ast.Ident) bool { return n.Name == name })
	if i < 0 || i >= len(vs.Values) {
		return "", false
	}
	return stringLit(vs.Values[i])
}

// stringOf is the value of e, an expression in s, when it is a string literal or a constant
// that is one.
func stringOf(e ast.Expr, s Source, consts map[string]string) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		return stringLit(x)
	case *ast.Ident:
		if x.Obj == nil { // declared in another file of the package
			v, ok := consts[s.File.Name.Name+"."+x.Name]
			return v, ok
		}
		if vs, ok := x.Obj.Decl.(*ast.ValueSpec); ok && x.Obj.Kind == ast.Con {
			return constValue(vs, x.Name)
		}
	case *ast.SelectorExpr:
		if pkg, ok := x.X.(*ast.Ident); ok && pkg.Obj == nil {
			v, ok := consts[pkg.Name+"."+x.Sel.Name]
			return v, ok
		}
	}
	return "", false
}

// stringLit is the value of e when it is a string literal.
func stringLit(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	return v, err == nil
}
