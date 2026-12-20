package phplint

import (
	"fmt"

	"github.com/shyim/go-phplint/internal/ast"
)

type typeContext uint8

const (
	typeContextParameter typeContext = iota + 1
	typeContextProperty
	typeContextReturn
)

type unionTypeMask uint16

const (
	unionTypeMixed unionTypeMask = 1 << iota
	unionTypeVoid
	unionTypeNever
	unionTypeBool
	unionTypeFalse
	unionTypeTrue
	unionTypeNull
	unionTypeIterable
	unionTypeArray
	unionTypeTraversable
)

func (v *compileValidator) validateNullable(nullable *ast.Nullable) {
	b := simpleTypeNameBytes(nullable.Expr)
	switch len(b) {
	case 4:
		switch b[0] | 0x20 {
		case 'n':
			if equalFoldASCIIBytes(b, "null") && v.version >= PHP80 {
				v.report(nullable, "type null cannot be nullable")
			}
		case 'v':
			if equalFoldASCIIBytes(b, "void") {
				v.report(nullable, "type void cannot be nullable")
			}
		}
	case 5:
		switch b[0] | 0x20 {
		case 'm':
			if equalFoldASCIIBytes(b, "mixed") && v.version >= PHP80 {
				v.report(nullable, "type mixed cannot be nullable")
			}
		case 'n':
			if equalFoldASCIIBytes(b, "never") && v.version >= PHP81 {
				v.report(nullable, "type never cannot be nullable")
			}
		}
	}
}

func (v *compileValidator) validateUnion(union *ast.Union) {
	v.requireVersion(union, PHP80, "union types")

	var seen foldNameSet
	var mask unionTypeMask
	uniqueCount := 0
	hasIntersection := false
	onlyNullFalse := len(union.Types) > 0

	for _, member := range union.Types {
		if _, ok := member.(*ast.Intersection); ok {
			hasIntersection = true
		}
		b := simpleTypeNameBytes(member)
		memberBit := classifyUnionType(b)
		if memberBit&(unionTypeNull|unionTypeFalse) == 0 {
			onlyNullFalse = false
		}
		if len(b) == 0 {
			continue
		}
		mask |= memberBit
		if seen.add(b) {
			v.report(member, fmt.Sprintf("duplicate type %s is redundant", asciiLowerString(b)))
		} else {
			uniqueCount++
		}
	}

	if hasIntersection && v.version < PHP82 {
		v.report(union, "disjunctive normal form types require PHP 8.2")
	}
	// null and false are allowed as union members since PHP 8.0, but a union
	// made up of only null and false is still a standalone type before 8.2.
	if onlyNullFalse {
		if mask&unionTypeFalse != 0 {
			v.requireVersion(union, PHP82, "standalone false types")
		} else {
			v.requireVersion(union, PHP82, "standalone null types")
		}
	}
	if mask&unionTypeMixed != 0 && uniqueCount > 1 {
		v.report(union, "mixed cannot be part of a union type")
	}
	if mask&unionTypeVoid != 0 {
		v.report(union, "void cannot be part of a union type")
	}
	if mask&unionTypeNever != 0 {
		v.report(union, "never cannot be part of a union type")
	}
	if mask&unionTypeBool != 0 && mask&(unionTypeFalse|unionTypeTrue) != 0 {
		v.report(union, "bool makes true or false redundant in a union type")
	}
	if mask&unionTypeIterable != 0 && mask&(unionTypeArray|unionTypeTraversable) != 0 {
		v.report(union, "iterable makes array or Traversable redundant in a union type")
	}
}

func classifyUnionType(b []byte) unionTypeMask {
	switch len(b) {
	case 4:
		switch b[0] | 0x20 {
		case 'b':
			if equalFoldASCIIBytes(b, "bool") {
				return unionTypeBool
			}
		case 'n':
			if equalFoldASCIIBytes(b, "null") {
				return unionTypeNull
			}
		case 't':
			if equalFoldASCIIBytes(b, "true") {
				return unionTypeTrue
			}
		case 'v':
			if equalFoldASCIIBytes(b, "void") {
				return unionTypeVoid
			}
		}
	case 5:
		switch b[0] | 0x20 {
		case 'a':
			if equalFoldASCIIBytes(b, "array") {
				return unionTypeArray
			}
		case 'f':
			if equalFoldASCIIBytes(b, "false") {
				return unionTypeFalse
			}
		case 'm':
			if equalFoldASCIIBytes(b, "mixed") {
				return unionTypeMixed
			}
		case 'n':
			if equalFoldASCIIBytes(b, "never") {
				return unionTypeNever
			}
		}
	case 8:
		if equalFoldASCIIBytes(b, "iterable") {
			return unionTypeIterable
		}
	case 11:
		if equalFoldASCIIBytes(b, "traversable") {
			return unionTypeTraversable
		}
	}
	return 0
}

func (v *compileValidator) validateIntersection(intersection *ast.Intersection) {
	v.requireVersion(intersection, PHP81, "intersection types")

	var seen foldNameSet
	for _, member := range intersection.Types {
		b := simpleTypeNameBytes(member)
		if len(b) == 0 {
			continue
		}
		if isBuiltinIntersectionTypeBytes(b) {
			v.report(member, fmt.Sprintf("type %s cannot be part of an intersection type", asciiLowerString(b)))
		}
		if seen.add(b) {
			v.report(member, fmt.Sprintf("duplicate type %s is redundant", asciiLowerString(b)))
		}
	}
}

func (v *compileValidator) validateType(node ast.Vertex, context typeContext) {
	v.validateTypeNode(node, context, false)
}

func (v *compileValidator) validateTypeNode(node ast.Vertex, context typeContext, inUnion bool) {
	if node == nil {
		return
	}

	switch current := node.(type) {
	case *ast.Nullable:
		v.validateNullable(current)
		v.validateTypeNode(current.Expr, context, inUnion)
	case *ast.Union:
		v.validateUnion(current)
		for _, member := range current.Types {
			v.validateTypeNode(member, context, true)
		}
	case *ast.Intersection:
		v.validateIntersection(current)
		for _, member := range current.Types {
			v.validateTypeNode(member, context, inUnion)
		}
	default:
		v.validateSimpleType(node, context, inUnion)
	}
}

func (v *compileValidator) validateSimpleType(node ast.Vertex, context typeContext, inUnion bool) {
	b := simpleTypeNameBytes(node)
	if len(b) > 0 && b[0] == '\\' {
		b = b[1:]
	}
	switch len(b) {
	case 4:
		switch b[0] | 0x20 {
		case 't':
			if equalFoldASCIIBytes(b, "true") {
				v.requireVersion(node, PHP82, "the true type")
			}
		case 'n':
			if !inUnion && equalFoldASCIIBytes(b, "null") {
				v.requireVersion(node, PHP82, "standalone null types")
			}
		case 'v':
			if context != typeContextReturn && equalFoldASCIIBytes(b, "void") {
				v.report(node, "void is only permitted as a return type")
			}
		}
	case 5:
		switch b[0] | 0x20 {
		case 'f':
			if !inUnion && equalFoldASCIIBytes(b, "false") {
				v.requireVersion(node, PHP82, "standalone false types")
			}
		case 'n':
			if equalFoldASCIIBytes(b, "never") {
				v.requireVersion(node, PHP81, "the never return type")
				if context != typeContextReturn {
					v.report(node, "never is only permitted as a return type")
				}
			}
		}
	case 6:
		if equalFoldASCIIBytes(b, "static") {
			v.requireVersion(node, PHP80, "the static return type")
			if context != typeContextReturn {
				v.report(node, "static is only permitted as a return type")
			}
		}
	case 8:
		if context == typeContextProperty && equalFoldASCIIBytes(b, "callable") {
			v.report(node, "properties cannot have type callable")
		}
	}
}

func simpleTypeNameBytes(node ast.Vertex) []byte {
	switch current := node.(type) {
	case nil:
		return nil
	case *ast.Identifier:
		return current.Value
	case *ast.NamePart:
		return current.Value
	case *ast.Name:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(joinNameParts(current.Parts))
	case *ast.NameFullyQualified:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(`\` + joinNameParts(current.Parts))
	case *ast.NameRelative:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(`namespace\` + joinNameParts(current.Parts))
	case *ast.Nullable:
		return simpleTypeNameBytes(current.Expr)
	default:
		return nil
	}
}

func isBuiltinIntersectionTypeBytes(b []byte) bool {
	if len(b) > 0 && b[0] == '\\' {
		b = b[1:]
	}
	switch len(b) {
	case 3:
		return equalFoldASCIIBytes(b, "int")
	case 4:
		switch b[0] | 0x20 {
		case 'b':
			return equalFoldASCIIBytes(b, "bool")
		case 'n':
			return equalFoldASCIIBytes(b, "null")
		case 't':
			return equalFoldASCIIBytes(b, "true")
		case 'v':
			return equalFoldASCIIBytes(b, "void")
		}
	case 5:
		switch b[0] | 0x20 {
		case 'a':
			return equalFoldASCIIBytes(b, "array")
		case 'f':
			return equalFoldASCIIBytes(b, "false") || equalFoldASCIIBytes(b, "float")
		case 'm':
			return equalFoldASCIIBytes(b, "mixed")
		case 'n':
			return equalFoldASCIIBytes(b, "never")
		}
	case 6:
		switch b[0] | 0x20 {
		case 'o':
			return equalFoldASCIIBytes(b, "object")
		case 's':
			return equalFoldASCIIBytes(b, "string")
		}
	case 8:
		switch b[0] | 0x20 {
		case 'c':
			return equalFoldASCIIBytes(b, "callable")
		case 'i':
			return equalFoldASCIIBytes(b, "iterable")
		}
	}
	return false
}
