package source

import (
	"go/ast"
	"go/token"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/tools/go/packages"

	"github.com/concertalis/contracts"
)

const markerPrefix = "//concertalis:container"

type markerNameState uint8

const (
	markerNameOK markerNameState = iota + 1
	markerNameMissing
	markerNameInvalid
)

//nolint:govet // fieldalignment: marker fields are grouped by meaning
type marker struct {
	location contracts.Location
	state    markerNameState
	name     string
	rawName  string
	target   *ast.ValueSpec
}

func scanPackageMarkers(pkg *packages.Package, mapper pathMapper) []marker {
	if pkg == nil || pkg.Fset == nil {
		return nil
	}
	var markers []marker
	for _, file := range pkg.Syntax {
		markers = append(markers, scanFileMarkers(file, pkg.Fset, mapper)...)
	}
	sort.SliceStable(markers, func(i, j int) bool {
		a, b := markers[i].location, markers[j].location
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Column < b.Column
	})
	return markers
}

func scanFileMarkers(file *ast.File, fset *token.FileSet, mapper pathMapper) []marker {
	docs := make(map[*ast.CommentGroup]*ast.ValueSpec)
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.GenDecl:
			if d.Doc != nil {
				var target *ast.ValueSpec
				if d.Tok == token.VAR && len(d.Specs) == 1 {
					if spec, ok := d.Specs[0].(*ast.ValueSpec); ok {
						target = spec
					}
				}
				docs[d.Doc] = target
			}
			for _, raw := range d.Specs {
				switch spec := raw.(type) {
				case *ast.ValueSpec:
					if spec.Doc != nil {
						var target *ast.ValueSpec
						if d.Tok == token.VAR {
							target = spec
						}
						docs[spec.Doc] = target
					}
				case *ast.TypeSpec:
					if spec.Doc != nil {
						docs[spec.Doc] = nil
					}
				}
			}
		case *ast.FuncDecl:
			if d.Doc != nil {
				docs[d.Doc] = nil
			}
		}
	}

	var markers []marker
	for _, group := range file.Comments {
		target := docs[group]
		for _, comment := range group.List {
			if !strings.HasPrefix(comment.Text, "//") {
				continue
			}
			text := strings.TrimSuffix(strings.TrimSuffix(comment.Text, "\r"), "\n")
			if !strings.HasPrefix(text, markerPrefix) {
				continue
			}
			rest := text[len(markerPrefix):]
			if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
				continue
			}
			item := marker{
				location: mapper.location(fset, comment.Pos()),
				target:   target,
			}
			trimmed := strings.TrimSpace(rest)
			switch {
			case trimmed == "":
				item.state = markerNameMissing
			case strings.ContainsAny(trimmed, " \t") || !validTypeName(trimmed):
				item.state = markerNameInvalid
				item.rawName = trimmed
			default:
				item.state = markerNameOK
				item.name = trimmed
				item.rawName = trimmed
			}
			markers = append(markers, item)
		}
	}
	return markers
}

func validTypeName(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		if i == 0 {
			if !unicode.IsUpper(r) {
				return false
			}
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' {
			return false
		}
	}
	return true
}
