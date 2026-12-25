package source

import (
	"go/ast"
	"go/constant"
	"go/types"

	"golang.org/x/tools/go/packages"

	"github.com/concertalis/concertalis/internal/diag"
	"github.com/concertalis/container"
)

func unparen(expr ast.Expr) ast.Expr {
	for {
		paren, ok := expr.(*ast.ParenExpr)
		if !ok {
			return expr
		}
		expr = paren.X
	}
}

func parseDescriptor(pkg *packages.Package, mapper pathMapper, expr ast.Expr, descriptorType, keyType types.Type, importPath string) (Descriptor, []diag.Problem, bool) {
	location := mapper.location(pkg.Fset, expr.Pos())
	descriptor := Descriptor{Package: importPath, Location: location}
	var problems []diag.Problem
	fail := func(code string, pos ast.Node, detail string) bool {
		problems = append(problems, diag.Error(code, mapper.location(pkg.Fset, pos.Pos()), "", detail))
		return false
	}

	cl, ok := unparen(expr).(*ast.CompositeLit)
	if !ok {
		fail(diag.CodeInvalidLiteral, expr, "descriptor must be a container.Descriptor literal")
		fillSymbols(problems, descriptor, importPath)
		return descriptor, problems, false
	}
	typ := pkg.TypesInfo.TypeOf(cl)
	if typ == nil || !types.Identical(typ, descriptorType) {
		fail(diag.CodeInvalidLiteral, cl, "descriptor must be a container.Descriptor literal")
		fillSymbols(problems, descriptor, importPath)
		return descriptor, problems, false
	}
	for _, raw := range cl.Elts {
		if _, named := raw.(*ast.KeyValueExpr); !named {
			fail(diag.CodeUnnamedField, raw, "descriptor fields must be named")
			fillSymbols(problems, descriptor, importPath)
			return descriptor, problems, false
		}
	}

	okAll := true
	for _, raw := range cl.Elts {
		kv, named := raw.(*ast.KeyValueExpr)
		if !named {
			continue
		}
		ident, isIdent := kv.Key.(*ast.Ident)
		if !isIdent {
			continue
		}
		switch ident.Name {
		case "Provider":
			value, constantOK := evalString(pkg.TypesInfo, kv.Value)
			if !constantOK {
				okAll = false
				fail(diag.CodeNotConstant, kv.Value, "Provider: want a constant string")
				continue
			}
			descriptor.Provider = value
		case "Accessor":
			value, constantOK := evalString(pkg.TypesInfo, kv.Value)
			if !constantOK {
				okAll = false
				fail(diag.CodeNotConstant, kv.Value, "Accessor: want a constant string")
				continue
			}
			descriptor.Accessor = value
		case "Provides":
			key, keyProblems, keyOK := parseKey(pkg, mapper, kv.Value, keyType)
			problems = append(problems, keyProblems...)
			if !keyOK {
				okAll = false
				continue
			}
			descriptor.Provides = key
		case "Requires":
			keys, keyProblems, keysOK := parseKeySlice(pkg, mapper, kv.Value, keyType)
			problems = append(problems, keyProblems...)
			if !keysOK {
				okAll = false
				continue
			}
			descriptor.Requires = keys
		case "Lifetime":
			value, constantOK := evalLifetime(pkg.TypesInfo, kv.Value)
			if !constantOK {
				okAll = false
				fail(diag.CodeNotConstant, kv.Value, "Lifetime: want a constant container.Lifetime")
				continue
			}
			descriptor.Lifetime = value
		default:
			okAll = false
			fail(diag.CodeUnknownField, kv.Key, "this CLI version does not support Descriptor field \""+ident.Name+"\"")
		}
	}
	fillSymbols(problems, descriptor, importPath)
	return descriptor, problems, okAll
}

func fillSymbols(problems []diag.Problem, descriptor Descriptor, importPath string) {
	symbol := descriptorSymbol(descriptor, importPath)
	for i := range problems {
		if problems[i].Symbol == "" {
			problems[i].Symbol = symbol
		}
	}
}

func parseKeySlice(pkg *packages.Package, mapper pathMapper, expr ast.Expr, keyType types.Type) ([]container.Key, []diag.Problem, bool) {
	var problems []diag.Problem
	cl, ok := unparen(expr).(*ast.CompositeLit)
	if !ok {
		problems = append(problems, diag.Error(
			diag.CodeInvalidLiteral,
			mapper.location(pkg.Fset, expr.Pos()),
			"",
			"Requires: want a []container.Key literal",
		))
		return nil, problems, false
	}
	typ := pkg.TypesInfo.TypeOf(cl)
	if typ == nil || !types.Identical(typ, types.NewSlice(keyType)) {
		problems = append(problems, diag.Error(
			diag.CodeInvalidLiteral,
			mapper.location(pkg.Fset, cl.Pos()),
			"",
			"Requires: want a []container.Key literal",
		))
		return nil, problems, false
	}
	keys := make([]container.Key, 0, len(cl.Elts))
	okAll := true
	for _, raw := range cl.Elts {
		key, keyProblems, keyOK := parseKey(pkg, mapper, raw, keyType)
		problems = append(problems, keyProblems...)
		if !keyOK {
			okAll = false
			continue
		}
		keys = append(keys, key)
	}
	return keys, problems, okAll
}

func parseKey(pkg *packages.Package, mapper pathMapper, expr ast.Expr, keyType types.Type) (container.Key, []diag.Problem, bool) {
	var problems []diag.Problem
	cl, ok := unparen(expr).(*ast.CompositeLit)
	if !ok {
		problems = append(problems, diag.Error(
			diag.CodeInvalidLiteral,
			mapper.location(pkg.Fset, expr.Pos()),
			"",
			"want a container.Key literal",
		))
		return container.Key{}, problems, false
	}
	typ := pkg.TypesInfo.TypeOf(cl)
	if typ == nil || !types.Identical(typ, keyType) {
		problems = append(problems, diag.Error(
			diag.CodeInvalidLiteral,
			mapper.location(pkg.Fset, cl.Pos()),
			"",
			"want a container.Key literal",
		))
		return container.Key{}, problems, false
	}
	for _, raw := range cl.Elts {
		if _, named := raw.(*ast.KeyValueExpr); !named {
			problems = append(problems, diag.Error(
				diag.CodeUnnamedField,
				mapper.location(pkg.Fset, raw.Pos()),
				"",
				"container.Key fields must be named",
			))
			return container.Key{}, problems, false
		}
	}
	var key container.Key
	okAll := true
	for _, raw := range cl.Elts {
		kv, named := raw.(*ast.KeyValueExpr)
		if !named {
			continue
		}
		ident, isIdent := kv.Key.(*ast.Ident)
		if !isIdent {
			continue
		}
		switch ident.Name {
		case "Type":
			value, constantOK := evalString(pkg.TypesInfo, kv.Value)
			if !constantOK {
				okAll = false
				problems = append(problems, diag.Error(
					diag.CodeNotConstant,
					mapper.location(pkg.Fset, kv.Value.Pos()),
					"",
					"Key.Type: want a constant string",
				))
				continue
			}
			key.Type = value
		case "Qualifier":
			value, constantOK := evalString(pkg.TypesInfo, kv.Value)
			if !constantOK {
				okAll = false
				problems = append(problems, diag.Error(
					diag.CodeNotConstant,
					mapper.location(pkg.Fset, kv.Value.Pos()),
					"",
					"Key.Qualifier: want a constant string",
				))
				continue
			}
			key.Qualifier = value
		default:
			okAll = false
			problems = append(problems, diag.Error(
				diag.CodeUnknownField,
				mapper.location(pkg.Fset, kv.Key.Pos()),
				"",
				"this CLI version does not support Key field \""+ident.Name+"\"",
			))
		}
	}
	return key, problems, okAll
}

func constValue(info *types.Info, expr ast.Expr) constant.Value {
	if info == nil || expr == nil {
		return nil
	}
	if tv, ok := info.Types[expr]; ok && tv.Value != nil {
		return tv.Value
	}
	if inner := unparen(expr); inner != expr {
		if tv, ok := info.Types[inner]; ok {
			return tv.Value
		}
	}
	return nil
}

func evalString(info *types.Info, expr ast.Expr) (string, bool) {
	value := constValue(info, expr)
	if value == nil || value.Kind() != constant.String {
		return "", false
	}
	return constant.StringVal(value), true
}

func evalLifetime(info *types.Info, expr ast.Expr) (container.Lifetime, bool) {
	value := constValue(info, expr)
	if value == nil {
		return 0, false
	}
	integer := constant.ToInt(value)
	if integer.Kind() != constant.Int {
		return 0, false
	}
	unsigned, exact := constant.Uint64Val(integer)
	if !exact || unsigned > 255 {
		return 0, false
	}
	return container.Lifetime(uint8(unsigned)), true
}

func descriptorSymbol(descriptor Descriptor, importPath string) string {
	if descriptor.Provider != "" {
		return descriptor.Provider
	}
	if key := descriptor.Provides.String(); key != "" {
		return key
	}
	return importPath
}
