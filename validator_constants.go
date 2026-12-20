package phplint

import (
	"github.com/shyim/go-phplint/internal/ast"
)

type constantContext uint8

const (
	constantContextGlobalConstant constantContext = iota + 1
	constantContextClassConstant
	constantContextProperty
	constantContextParameter
	constantContextStatic
)

func isConstantExpression(node ast.Vertex, version Version, context constantContext) bool {
	if node == nil {
		return true
	}

	switch current := node.(type) {
	case *ast.Identifier,
		*ast.Name,
		*ast.NameFullyQualified,
		*ast.NameRelative,
		*ast.NamePart,
		*ast.ScalarDnumber,
		*ast.ScalarEncapsedStringPart,
		*ast.ScalarLnumber,
		*ast.ScalarMagicConstant,
		*ast.ScalarString:
		return true

	case *ast.ExprClosure:
		return version >= PHP85 && current.StaticTkn != nil && len(current.Uses) == 0
	case *ast.ExprArrowFunction:
		return false
	case *ast.ExprFunctionCall:
		return constantCallableName(current.Function) && constantCallableArgs(current.EllipsisTkn != nil, current.Args, version, context)
	case *ast.ExprStaticCall:
		return !equalFoldASCIIBytes(nodeNameBytes(current.Class), "static") &&
			constantCallableName(current.Class) && constantCallableName(current.Call) &&
			constantCallableArgs(current.EllipsisTkn != nil, current.Args, version, context)
	case *ast.ExprExit:
		return constantCallableArgs(current.EllipsisTkn != nil, current.Args, version, context)
	case *ast.ExprClone:
		return constantCallableArgs(current.EllipsisTkn != nil, current.Args, version, context)
	case *ast.ExprNew:
		if version < PHP81 || !newAllowedInConstantContext(context) {
			return false
		}
		return isConstantExpression(current.Class, version, context) &&
			constantExpressionsAllowed(current.Args, version, context)
	case *ast.Argument:
		// Argument unpacking is not supported in constant expressions.
		if current.VariadicTkn != nil {
			return false
		}
		return isConstantExpression(current.Expr, version, context)
	case *ast.ExprPropertyFetch:
		if version < PHP82 {
			return false
		}
		if _, ok := current.Var.(*ast.ExprClassConstFetch); !ok {
			return false
		}
		return isConstantExpression(current.Var, version, context) &&
			isConstantExpression(current.Prop, version, context)
	case *ast.ExprNullsafePropertyFetch:
		return false

	case *ast.ScalarEncapsed:
		return constantExpressionsAllowed(current.Parts, version, context)
	case *ast.ScalarHeredoc:
		return constantExpressionsAllowed(current.Parts, version, context)
	case *ast.ExprArray:
		return constantExpressionsAllowed(current.Items, version, context)
	case *ast.ExprArrayDimFetch:
		return isConstantExpression(current.Var, version, context) &&
			isConstantExpression(current.Dim, version, context)
	case *ast.ExprArrayItem:
		return isConstantExpression(current.Key, version, context) &&
			isConstantExpression(current.Val, version, context)
	case *ast.ExprBitwiseNot:
		return isConstantExpression(current.Expr, version, context)
	case *ast.ExprBooleanNot:
		return isConstantExpression(current.Expr, version, context)
	case *ast.ExprBrackets:
		return isConstantExpression(current.Expr, version, context)
	case *ast.ExprClassConstFetch:
		return isConstantExpression(current.Class, version, context) &&
			isConstantExpression(current.Const, version, context)
	case *ast.ExprConstFetch:
		return isConstantExpression(current.Const, version, context)
	case *ast.ExprTernary:
		return isConstantExpression(current.Cond, version, context) &&
			isConstantExpression(current.IfTrue, version, context) &&
			isConstantExpression(current.IfFalse, version, context)
	case *ast.ExprUnaryMinus:
		return isConstantExpression(current.Expr, version, context)
	case *ast.ExprUnaryPlus:
		return isConstantExpression(current.Expr, version, context)

	case *ast.ExprBinaryBitwiseAnd:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryBitwiseOr:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryBitwiseXor:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryBooleanAnd:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryBooleanOr:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryCoalesce:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryConcat:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryDiv:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryEqual:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryGreater:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryGreaterOrEqual:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryIdentical:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryLogicalAnd:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryLogicalOr:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryLogicalXor:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryMinus:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryMod:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryMul:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryNotEqual:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryNotIdentical:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryPlus:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryPow:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryShiftLeft:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinaryShiftRight:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinarySmaller:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinarySmallerOrEqual:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)
	case *ast.ExprBinarySpaceship:
		return isConstantExpression(current.Left, version, context) && isConstantExpression(current.Right, version, context)

	case *ast.ExprCastArray:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastBool:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastDouble:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastInt:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastObject:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastString:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)
	case *ast.ExprCastUnset:
		return version >= PHP85 && isConstantExpression(current.Expr, version, context)

	default:
		return false
	}
}

func constantExpressionsAllowed(nodes []ast.Vertex, version Version, context constantContext) bool {
	for _, node := range nodes {
		if !isConstantExpression(node, version, context) {
			return false
		}
	}
	return true
}

func newAllowedInConstantContext(context constantContext) bool {
	switch context {
	case constantContextGlobalConstant, constantContextParameter, constantContextStatic:
		return true
	default:
		return false
	}
}

// PHP accepts ordinary names and literal string targets, including concatenated
// string literals. A variable or a constant fetch is a dynamic target.
func constantCallableName(node ast.Vertex) bool {
	switch n := node.(type) {
	case *ast.Name, *ast.NameRelative, *ast.NameFullyQualified, *ast.Identifier, *ast.ScalarString:
		return true
	case *ast.ExprBrackets:
		return constantCallableName(n.Expr)
	case *ast.ExprBinaryConcat:
		return literalConcatOperand(n.Left) && literalConcatOperand(n.Right)
	}
	return false
}

// Numeric literals in a concatenation are converted to strings by the parser.
func literalConcatOperand(node ast.Vertex) bool {
	switch n := node.(type) {
	case *ast.ScalarLnumber, *ast.ScalarDnumber:
		return true
	case *ast.ExprBrackets:
		return literalConcatOperand(n.Expr)
	default:
		return constantCallableName(node)
	}
}

func constantCallableArgs(ellipsis bool, args []ast.Vertex, version Version, context constantContext) bool {
	if ellipsis {
		return version >= PHP85
	}
	if version < PHP86 {
		return false
	}
	hasPlaceholder := false
	for _, argNode := range args {
		argument, ok := argNode.(*ast.Argument)
		if !ok {
			return false
		}
		if argument.PlaceholderTkn != nil {
			hasPlaceholder = true
			continue
		}
		if !isConstantExpression(argNode, version, context) {
			return false
		}
	}
	return hasPlaceholder
}
