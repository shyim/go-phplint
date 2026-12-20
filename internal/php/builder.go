package php

import (
	"bytes"
	"strings"

	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/posbuilder"
	"github.com/shyim/go-phplint/internal/position"
	"github.com/shyim/go-phplint/internal/token"
)

// Builder is responsible for creating nodes inside grammar rules.
// Creating nodes directly in grammar rules is inconvenient, since
// there is no autocompletion and you cannot put breakpoints inside.
type Builder struct {
	Pos    *posbuilder.Builder
	Parser *Parser
	arena  *Arena
}

// NewBuilder creates a new Builder.
func NewBuilder(pos *posbuilder.Builder, parser *Parser) *Builder {
	arena := &Arena{}
	arena.init()
	return &Builder{
		Pos:    pos,
		Parser: parser,
		arena:  arena,
	}
}

// namespace\Foo
func (b *Builder) parseNameRelativeToken(t *token.Token) *ast.NameRelative {
	n := b.arena.namesRel.get()
	n.Position = b.Pos.NewTokenPosition(t)
	s := t.Position.StartPos
	v := t.Value

	// namespace token

	p1 := b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + 9

	n.NsTkn = &token.Token{
		ID:           token.T_NAMESPACE,
		Value:        v[:9],
		Position:     p1,
		FreeFloating: t.FreeFloating,
	}

	s = s + 9
	v = v[9:]

	// ns separator token

	p1 = b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + 1

	n.NsSeparatorTkn = &token.Token{
		ID:       token.T_NS_SEPARATOR,
		Value:    v[:1],
		Position: p1,
	}

	s = s + 1
	v = v[1:]

	// parts

	for {
		i := bytes.IndexByte(v, '\\')
		if i < 0 {
			break
		}

		p1 = b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + i

		p2 := b.Parser.Lexer.positionPool.Get()
		*p2 = *p1

		n.Parts = append(n.Parts, &ast.NamePart{
			Position: p1,
			StringTkn: &token.Token{
				ID:       token.T_STRING,
				Value:    v[:i],
				Position: p2,
			},
			Value: v[:i],
		})
		t.FreeFloating = nil
		s = s + i
		v = v[i:]

		p1 = b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + 1

		n.SeparatorTkns = append(n.SeparatorTkns, &token.Token{
			ID:       token.T_NS_SEPARATOR,
			Value:    v[:1],
			Position: p1,
		})
		s = s + 1
		v = v[1:]
	}

	// last part

	p1 = b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + len(v)
	p2 := b.Parser.Lexer.positionPool.Get()
	*p2 = *p1

	n.Parts = append(n.Parts, &ast.NamePart{
		Position: p1,
		StringTkn: &token.Token{
			ID:       token.T_STRING,
			Value:    v,
			Position: p2,
		},
		Value: v,
	})

	return n
}

// \Foo\Boo
func (b *Builder) parseNameFullyQualifiedToken(t *token.Token) *ast.NameFullyQualified {
	n := b.arena.namesFQ.get()
	n.Position = b.Pos.NewTokenPosition(t)
	s := t.Position.StartPos
	v := t.Value

	// ns separator token

	p1 := b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + 1

	n.NsSeparatorTkn = &token.Token{
		ID:           token.T_NS_SEPARATOR,
		Value:        v[:1],
		Position:     p1,
		FreeFloating: t.FreeFloating,
	}

	s = s + 1
	v = v[1:]

	// parts

	for {
		i := bytes.IndexByte(v, '\\')
		if i < 0 {
			break
		}

		p1 = b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + i

		p2 := b.Parser.Lexer.positionPool.Get()
		*p2 = *p1

		n.Parts = append(n.Parts, &ast.NamePart{
			Position: p1,
			StringTkn: &token.Token{
				ID:       token.T_STRING,
				Value:    v[:i],
				Position: p2,
			},
			Value: v[:i],
		})
		t.FreeFloating = nil
		s = s + i
		v = v[i:]

		p1 = b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + 1

		n.SeparatorTkns = append(n.SeparatorTkns, &token.Token{
			ID:       token.T_NS_SEPARATOR,
			Value:    v[:1],
			Position: p1,
		})
		s = s + 1
		v = v[1:]
	}

	// last part

	p1 = b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + len(v)
	p2 := b.Parser.Lexer.positionPool.Get()
	*p2 = *p1

	n.Parts = append(n.Parts, &ast.NamePart{
		Position: p1,
		StringTkn: &token.Token{
			ID:       token.T_STRING,
			Value:    v,
			Position: p2,
		},
		Value: v,
	})

	return n
}

// Foo\Boo
func (b *Builder) parseNameToken(t *token.Token) *ast.NameRelative {
	n := b.arena.namesRel.get()
	n.Position = b.Pos.NewTokenPosition(t)
	s := t.Position.StartPos
	sc := t.Position.StartCol
	v := t.Value

	if len(v) >= 9 && equalFoldASCII(v[:9], "namespace") {
		p1 := b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + 9
		p1.StartCol = sc
		p1.EndCol = sc + 9

		n.NsTkn = &token.Token{
			ID:       token.T_NAMESPACE,
			Value:    v[:9],
			Position: p1,
		}

		s = s + 9
		sc = sc + 9
		v = v[9:]
	}

	if len(v) >= 1 && v[0] == '\\' {
		p1 := b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + 1
		p1.StartCol = sc
		p1.EndCol = sc + 1

		n.NsSeparatorTkn = &token.Token{
			ID:       token.T_NS_SEPARATOR,
			Value:    v[:1],
			Position: p1,
		}

		s = s + 1
		sc = sc + 1
		v = v[1:]
	}

	for {
		i := bytes.IndexByte(v, '\\')
		if i < 0 {
			break
		}

		p1 := b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + i
		p1.StartCol = sc
		p1.EndCol = sc + i

		p2 := b.Parser.Lexer.positionPool.Get()
		*p2 = *p1

		n.Parts = append(n.Parts, &ast.NamePart{
			Position: p1,
			StringTkn: &token.Token{
				ID:           token.T_STRING,
				Value:        v[:i],
				Position:     p2,
				FreeFloating: t.FreeFloating,
			},
			Value: v[:i],
		})
		t.FreeFloating = nil
		s = s + i
		sc = sc + i
		v = v[i:]

		p1 = b.Parser.Lexer.positionPool.Get()
		p1.StartLine = t.Position.StartLine
		p1.EndLine = t.Position.EndLine
		p1.StartPos = s
		p1.EndPos = s + 1
		p1.StartCol = sc
		p1.EndCol = sc + 1

		n.SeparatorTkns = append(n.SeparatorTkns, &token.Token{
			ID:       token.T_NS_SEPARATOR,
			Value:    v[:1],
			Position: p1,
		})
		s = s + 1
		sc = sc + 1
		v = v[1:]
	}

	p1 := b.Parser.Lexer.positionPool.Get()
	p1.StartLine = t.Position.StartLine
	p1.EndLine = t.Position.EndLine
	p1.StartPos = s
	p1.EndPos = s + len(v)
	p1.StartCol = sc
	p1.EndCol = sc + len(v)
	p2 := b.Parser.Lexer.positionPool.Get()
	*p2 = *p1

	n.Parts = append(n.Parts, &ast.NamePart{
		Position: p1,
		StringTkn: &token.Token{
			ID:           token.T_STRING,
			Value:        v,
			Position:     p2,
			FreeFloating: t.FreeFloating,
		},
		Value: v,
	})

	return n
}

func (b *Builder) NewScalarMagicConstant(
	MagicConstantTkn *token.Token,
) *ast.ScalarMagicConstant {
	return &ast.ScalarMagicConstant{
		Position:      b.Pos.NewTokenPosition(MagicConstantTkn),
		MagicConstTkn: MagicConstantTkn,
		Value:         MagicConstantTkn.Value,
	}
}

func (b *Builder) NewBracket(
	OpenParenthesisTkn *token.Token,
	Expr ast.Vertex,
	CloseParenthesisTkn *token.Token,
) *ast.ExprBrackets {
	n := b.arena.brackets.get()
	n.Position = b.Pos.NewTokensPosition(OpenParenthesisTkn, CloseParenthesisTkn)
	n.OpenParenthesisTkn = OpenParenthesisTkn
	n.Expr = Expr
	n.CloseParenthesisTkn = CloseParenthesisTkn
	return n
}

func (b *Builder) NewExpressionStmt(
	Expr ast.Vertex,
	SemiColonTkn *token.Token,
) ast.Vertex {
	if throwExpr, ok := Expr.(*ast.ExprThrow); ok {
		// For backwards-compatibility reasons, convert throw in statement position into
		// StmtThrow rather than StmtExpression(ExprThrow).
		n := b.arena.stmtThrows.get()
		n.Position = b.Pos.NewTokensPosition(throwExpr.ThrowTkn, SemiColonTkn)
		n.ThrowTkn = throwExpr.ThrowTkn
		n.Expr = throwExpr.Expr
		n.SemiColonTkn = SemiColonTkn
		return n
	}

	n := b.arena.exprStmts.get()
	n.Position = b.Pos.NewNodeTokenPosition(Expr, SemiColonTkn)
	n.Expr = Expr
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) newIdent(tkn *token.Token) *ast.Identifier {
	id := b.arena.identifiers.get()
	id.Position = b.Pos.NewTokenPosition(tkn)
	id.IdentifierTkn = tkn
	id.Value = tkn.Value
	return id
}

func (b *Builder) NewIdentifier(
	IdentifierTkn *token.Token,
) ast.Vertex {
	if IdentifierTkn == nil {
		return nil
	}
	return b.newIdent(IdentifierTkn)
}

func (b *Builder) NewSimpleVariable(VarTkn *token.Token) *ast.ExprVariable {
	pos := b.Pos.NewTokenPosition(VarTkn)
	id := b.arena.identifiers.get()
	id.Position = pos
	id.IdentifierTkn = VarTkn
	id.Value = VarTkn.Value

	v := b.arena.variables.get()
	v.Position = pos
	v.Name = id
	return v
}

func (b *Builder) NewReturnStmt(ReturnTkn *token.Token, Expr ast.Vertex, SemiColonTkn *token.Token) *ast.StmtReturn {
	n := b.arena.returns.get()
	n.Position = b.Pos.NewTokensPosition(ReturnTkn, SemiColonTkn)
	n.ReturnTkn = ReturnTkn
	n.Expr = Expr
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewStmtList(Open *token.Token, Stmts []ast.Vertex, Close *token.Token) *ast.StmtStmtList {
	n := b.arena.stmtLists.get()
	n.Position = b.Pos.NewTokensPosition(Open, Close)
	n.OpenCurlyBracketTkn = Open
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = Close
	return n
}

func (b *Builder) NewAssign(Var ast.Vertex, EqualTkn *token.Token, Expr ast.Vertex) *ast.ExprAssign {
	n := b.arena.assigns.get()
	n.Position = b.Pos.NewNodesPosition(Var, Expr)
	n.Var = Var
	n.EqualTkn = EqualTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewScalarString(tkn *token.Token) *ast.ScalarString {
	n := b.arena.scalarStrings.get()
	n.Position = b.Pos.NewTokenPosition(tkn)
	n.StringTkn = tkn
	n.Value = tkn.Value
	return n
}

func (b *Builder) NewScalarLnumber(tkn *token.Token) *ast.ScalarLnumber {
	n := b.arena.scalarLnumbers.get()
	n.Position = b.Pos.NewTokenPosition(tkn)
	n.NumberTkn = tkn
	n.Value = tkn.Value
	return n
}

func (b *Builder) NewScalarDnumber(tkn *token.Token) *ast.ScalarDnumber {
	n := b.arena.scalarDnumbers.get()
	n.Position = b.Pos.NewTokenPosition(tkn)
	n.NumberTkn = tkn
	n.Value = tkn.Value
	return n
}

func (b *Builder) NewClassConstFetchIdent(Class ast.Vertex, DoubleColonTkn, IdentTkn *token.Token) *ast.ExprClassConstFetch {
	n := b.arena.classConstFetches.get()
	n.Position = b.Pos.NewNodeTokenPosition(Class, IdentTkn)
	n.Class = Class
	n.DoubleColonTkn = DoubleColonTkn
	n.Const = b.newIdent(IdentTkn)
	return n
}

func (b *Builder) NewArrayDimFetch(Var ast.Vertex, Open *token.Token, Dim ast.Vertex, Close *token.Token) *ast.ExprArrayDimFetch {
	n := b.arena.dimFetches.get()
	n.Position = b.Pos.NewNodeTokenPosition(Var, Close)
	n.Var = Var
	n.OpenBracketTkn = Open
	n.Dim = Dim
	n.CloseBracketTkn = Close
	return n
}

func (b *Builder) NewFunctionCall(Fn ast.Vertex, args *delimited) *ast.ExprFunctionCall {
	n := b.arena.funcCalls.get()
	n.Position = b.Pos.NewNodeTokenPosition(Fn, args.getClose())
	n.Function = Fn
	n.OpenParenthesisTkn = args.getOpen()
	n.Args = args.getItems()
	n.SeparatorTkns = args.getSeps()
	n.EllipsisTkn = args.getExtra()
	n.CloseParenthesisTkn = args.getClose()
	return n
}

func (b *Builder) NewStaticCall(Class ast.Vertex, DoubleColonTkn *token.Token, Call ast.Vertex, args *delimited) *ast.ExprStaticCall {
	n := b.arena.staticCalls.get()
	n.Position = b.Pos.NewNodeTokenPosition(Class, args.getClose())
	n.Class = Class
	n.DoubleColonTkn = DoubleColonTkn
	n.Call = Call
	n.OpenParenthesisTkn = args.getOpen()
	n.Args = args.getItems()
	n.SeparatorTkns = args.getSeps()
	n.EllipsisTkn = args.getExtra()
	n.CloseParenthesisTkn = args.getClose()
	if brackets, ok := Call.(*ParserBrackets); ok {
		n.OpenCurlyBracketTkn = brackets.OpenBracketTkn
		n.Call = brackets.Child
		n.CloseCurlyBracketTkn = brackets.CloseBracketTkn
	}
	return n
}

func (b *Builder) NewArray(ArrayTkn, Open *token.Token, list *delimited, Close *token.Token) *ast.ExprArray {
	n := b.arena.arrays.get()
	if ArrayTkn != nil {
		n.Position = b.Pos.NewTokensPosition(ArrayTkn, Close)
		n.ArrayTkn = ArrayTkn
	} else {
		n.Position = b.Pos.NewTokensPosition(Open, Close)
	}
	n.OpenBracketTkn = Open
	n.Items = list.getItems()
	n.SeparatorTkns = list.getSeps()
	n.CloseBracketTkn = Close
	return n
}

func (b *Builder) NewEmptyArrayItem() *ast.ExprArrayItem {
	return b.arena.arrayItems.get()
}

func (b *Builder) NewArrayItemVal(Val ast.Vertex) *ast.ExprArrayItem {
	n := b.arena.arrayItems.get()
	n.Position = b.Pos.NewNodePosition(Val)
	n.Val = Val
	return n
}

func (b *Builder) NewArrayItemKeyVal(Key ast.Vertex, Arrow *token.Token, Val ast.Vertex) *ast.ExprArrayItem {
	n := b.arena.arrayItems.get()
	n.Position = b.Pos.NewNodesPosition(Key, Val)
	n.Key = Key
	n.DoubleArrowTkn = Arrow
	n.Val = Val
	return n
}

func (b *Builder) NewNew(NewTkn *token.Token, Class ast.Vertex, args *delimited) *ast.ExprNew {
	n := b.arena.news.get()
	n.NewTkn = NewTkn
	n.Class = Class
	if args != nil && args.open != nil {
		n.Position = b.Pos.NewTokensPosition(NewTkn, args.close)
		n.OpenParenthesisTkn = args.open
		n.Args = args.items
		n.SeparatorTkns = args.seps
		n.EllipsisTkn = args.extra
		n.CloseParenthesisTkn = args.close
	} else {
		n.Position = b.Pos.NewTokenNodePosition(NewTkn, Class)
	}
	return n
}

func (b *Builder) NewProperty(VarTkn, EqualTkn *token.Token, Expr ast.Vertex) *ast.StmtProperty {
	n := b.arena.props.get()
	if Expr != nil {
		n.Position = b.Pos.NewTokenNodePosition(VarTkn, Expr)
	} else {
		n.Position = b.Pos.NewTokenPosition(VarTkn)
	}
	n.Var = b.NewSimpleVariable(VarTkn)
	n.EqualTkn = EqualTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewConstant(NameTkn, EqualTkn *token.Token, Expr ast.Vertex) *ast.StmtConstant {
	n := b.arena.constants.get()
	n.Position = b.Pos.NewTokenNodePosition(NameTkn, Expr)
	n.Name = b.newIdent(NameTkn)
	n.EqualTkn = EqualTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewBinaryIdentical(Left ast.Vertex, OpTkn *token.Token, Right ast.Vertex) *ast.ExprBinaryIdentical {
	n := b.arena.binIdenticals.get()
	n.Position = b.Pos.NewNodesPosition(Left, Right)
	n.Left = Left
	n.OpTkn = OpTkn
	n.Right = Right
	return n
}

func (b *Builder) NewBinaryConcat(Left ast.Vertex, OpTkn *token.Token, Right ast.Vertex) *ast.ExprBinaryConcat {
	n := b.arena.binConcats.get()
	n.Position = b.Pos.NewNodesPosition(Left, Right)
	n.Left = Left
	n.OpTkn = OpTkn
	n.Right = Right
	return n
}

func (b *Builder) NewName(
	NameTkn *token.Token,
) *ast.Name {
	n := b.arena.names.get()
	pos := b.Pos.NewTokenPosition(NameTkn)
	n.Position = pos
	if !b.Parser.fidelity {
		n.Value = NameTkn.Value
		return n
	}
	n.Parts = []ast.Vertex{
		&ast.NamePart{
			Position:  pos,
			StringTkn: NameTkn,
			Value:     NameTkn.Value,
		},
	}
	return n
}

func (b *Builder) NewNameQualified(
	NameTkn *token.Token,
) *ast.Name {
	n := b.arena.names.get()
	n.Position = b.Pos.NewTokenPosition(NameTkn)
	if !b.Parser.fidelity {
		n.Value = NameTkn.Value
		return n
	}
	name := b.parseNameToken(NameTkn)
	n.Parts = name.Parts
	n.SeparatorTkns = name.SeparatorTkns
	return n
}

func (b *Builder) NewNameFullyQualified(
	NameTkn *token.Token,
) *ast.NameFullyQualified {
	if !b.Parser.fidelity {
		n := b.arena.namesFQ.get()
		n.Position = b.Pos.NewTokenPosition(NameTkn)
		n.Value = NameTkn.Value
		return n
	}
	return b.parseNameFullyQualifiedToken(NameTkn)
}

func (b *Builder) NewNameRelative(
	NameTkn *token.Token,
) *ast.NameRelative {
	if !b.Parser.fidelity {
		n := b.arena.namesRel.get()
		n.Position = b.Pos.NewTokenPosition(NameTkn)
		n.Value = NameTkn.Value
		return n
	}
	return b.parseNameRelativeToken(NameTkn)
}

func (b *Builder) NewNamePart(
	NameTkn *token.Token,
) *ast.NamePart {
	return &ast.NamePart{
		Position:  b.Pos.NewTokenPosition(NameTkn),
		StringTkn: NameTkn,
		Value:     NameTkn.Value,
	}
}

func (b *Builder) NewConstFetch(
	Name ast.Vertex,
) *ast.ExprConstFetch {
	n := b.arena.constFetches.get()
	n.Position = b.Pos.NewNodePosition(Name)
	n.Const = Name
	return n
}

func (b *Builder) NewMethodCall(
	Expr ast.Vertex,
	ObjectOperatorTkn *token.Token,
	PropertyName ast.Vertex,
	args *delimited,
) *ast.ExprMethodCall {
	methodCall := b.arena.methodCalls.get()
	methodCall.Position = b.Pos.NewNodeTokenPosition(Expr, args.getClose())
	methodCall.Var = Expr
	methodCall.ObjectOperatorTkn = ObjectOperatorTkn
	methodCall.Method = PropertyName
	methodCall.OpenParenthesisTkn = args.getOpen()
	methodCall.Args = args.getItems()
	methodCall.SeparatorTkns = args.getSeps()
	methodCall.EllipsisTkn = args.getExtra()
	methodCall.CloseParenthesisTkn = args.getClose()

	if brackets, ok := PropertyName.(*ParserBrackets); ok {
		methodCall.OpenCurlyBracketTkn = brackets.OpenBracketTkn
		methodCall.Method = brackets.Child
		methodCall.CloseCurlyBracketTkn = brackets.CloseBracketTkn
	}

	return methodCall
}

func (b *Builder) NewNullsafeMethodCall(
	Expr ast.Vertex,
	ObjectOperatorTkn *token.Token,
	PropertyName ast.Vertex,
	args *delimited,
) *ast.ExprNullsafeMethodCall {
	methodCall := b.arena.nullsafeMethCalls.get()
	methodCall.Position = b.Pos.NewNodeTokenPosition(Expr, args.getClose())
	methodCall.Var = Expr
	methodCall.ObjectOperatorTkn = ObjectOperatorTkn
	methodCall.Method = PropertyName
	methodCall.OpenParenthesisTkn = args.getOpen()
	methodCall.Args = args.getItems()
	methodCall.SeparatorTkns = args.getSeps()
	methodCall.EllipsisTkn = args.getExtra()
	methodCall.CloseParenthesisTkn = args.getClose()

	if brackets, ok := PropertyName.(*ParserBrackets); ok {
		methodCall.OpenCurlyBracketTkn = brackets.OpenBracketTkn
		methodCall.Method = brackets.Child
		methodCall.CloseCurlyBracketTkn = brackets.CloseBracketTkn
	}

	return methodCall
}

func (b *Builder) NewPropertyFetch(
	Expr ast.Vertex,
	ObjectOperatorTkn *token.Token,
	PropertyName ast.Vertex,
) *ast.ExprPropertyFetch {
	propertyFetch := b.arena.propFetches.get()
	propertyFetch.Position = b.Pos.NewNodesPosition(Expr, PropertyName)
	propertyFetch.Var = Expr
	propertyFetch.ObjectOperatorTkn = ObjectOperatorTkn
	propertyFetch.Prop = PropertyName

	if brackets, ok := PropertyName.(*ParserBrackets); ok {
		propertyFetch.OpenCurlyBracketTkn = brackets.OpenBracketTkn
		propertyFetch.Prop = brackets.Child
		propertyFetch.CloseCurlyBracketTkn = brackets.CloseBracketTkn
	}

	return propertyFetch
}

func (b *Builder) NewPropertyFetchFromTokens(
	VariableTkn *token.Token,
	ObjectOperatorTkn *token.Token,
	StringTkn *token.Token,
) *ast.ExprPropertyFetch {
	propertyFetch := b.arena.propFetches.get()
	propertyFetch.Position = b.Pos.NewTokensPosition(VariableTkn, StringTkn)
	propertyFetch.Var = b.NewSimpleVariable(VariableTkn)
	propertyFetch.ObjectOperatorTkn = ObjectOperatorTkn
	propertyFetch.Prop = b.newIdent(StringTkn)
	return propertyFetch
}

func (b *Builder) NewNullsafePropertyFetch(
	Expr ast.Vertex,
	ObjectOperatorTkn *token.Token,
	PropertyName ast.Vertex,
) *ast.ExprNullsafePropertyFetch {
	propertyFetch := &ast.ExprNullsafePropertyFetch{
		Position:          b.Pos.NewNodesPosition(Expr, PropertyName),
		Var:               Expr,
		ObjectOperatorTkn: ObjectOperatorTkn,
		Prop:              PropertyName,
	}

	if brackets, ok := PropertyName.(*ParserBrackets); ok {
		propertyFetch.OpenCurlyBracketTkn = brackets.OpenBracketTkn
		propertyFetch.Prop = brackets.Child
		propertyFetch.CloseCurlyBracketTkn = brackets.CloseBracketTkn
	}

	return propertyFetch
}

func (b *Builder) NewNullsafePropertyFetchFromTokens(
	VariableTkn *token.Token,
	ObjectOperatorTkn *token.Token,
	StringTkn *token.Token,
) *ast.ExprNullsafePropertyFetch {
	return &ast.ExprNullsafePropertyFetch{
		Position:          b.Pos.NewTokensPosition(VariableTkn, StringTkn),
		Var:               b.NewSimpleVariable(VariableTkn),
		ObjectOperatorTkn: ObjectOperatorTkn,
		Prop:              b.newIdent(StringTkn),
	}
}

func (b *Builder) NewArgument(
	Expr ast.Vertex,
) *ast.Argument {
	n := b.arena.arguments.get()
	n.Position = b.Pos.NewNodePosition(Expr)
	n.Expr = Expr
	return n
}

func (b *Builder) NewVariadicArgument(
	VariadicTkn *token.Token,
	Expr ast.Vertex,
) *ast.Argument {
	n := b.arena.arguments.get()
	n.Position = b.Pos.NewTokenNodePosition(VariadicTkn, Expr)
	n.VariadicTkn = VariadicTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewNamedArgument(
	Name *token.Token,
	ColonTkn *token.Token,
	Expr ast.Vertex,
) *ast.Argument {
	n := b.arena.arguments.get()
	n.Position = b.Pos.NewTokenNodePosition(Name, Expr)
	n.Name = b.newIdent(Name)
	n.ColonTkn = ColonTkn
	n.Expr = Expr
	return n
}

// NewPlaceholderArgument builds a PHP 8.6 partial function application
// placeholder: '?' (one argument) or '...' (variadic).
func (b *Builder) NewPlaceholderArgument(
	PlaceholderTkn *token.Token,
) *ast.Argument {
	n := b.arena.arguments.get()
	n.Position = b.Pos.NewTokenPosition(PlaceholderTkn)
	n.PlaceholderTkn = PlaceholderTkn
	return n
}

// NewNamedPlaceholderArgument builds a named PHP 8.6 placeholder such as
// `attempt: ?`.
func (b *Builder) NewNamedPlaceholderArgument(
	Name *token.Token,
	ColonTkn *token.Token,
	PlaceholderTkn *token.Token,
) *ast.Argument {
	n := b.arena.arguments.get()
	n.Position = b.Pos.NewTokensPosition(Name, PlaceholderTkn)
	n.Name = b.newIdent(Name)
	n.ColonTkn = ColonTkn
	n.PlaceholderTkn = PlaceholderTkn
	return n
}

func (b *Builder) NewMatch(
	MatchTkn *token.Token,
	OpenParenthesisTkn *token.Token,
	Expr ast.Vertex,
	CloseParenthesisTkn *token.Token,
	OpenCurlyBracketTkn *token.Token,
	Cases *delimited,
	CloseCurlyBracketTkn *token.Token,
) *ast.ExprMatch {
	n := b.arena.matches.get()
	n.Position = b.Pos.NewTokensPosition(MatchTkn, CloseCurlyBracketTkn)
	n.MatchTkn = MatchTkn
	n.OpenParenthesisTkn = OpenParenthesisTkn
	n.Expr = Expr
	n.CloseParenthesisTkn = CloseParenthesisTkn
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Arms = Cases.getItems()
	n.SeparatorTkns = Cases.getSeps()
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	return n
}

func (b *Builder) NewMatchArm(
	DefaultTkn *token.Token,
	DefaultCommaTkn *token.Token,
	Exprs *delimited,
	DoubleArrowTkn *token.Token,
	ReturnExpr ast.Vertex,
) *ast.MatchArm {
	n := b.arena.matchArms.get()
	items := Exprs.getItems()
	// Default branch.
	if len(items) == 0 && DefaultTkn != nil {
		n.Position = b.Pos.NewTokenNodePosition(DefaultTkn, ReturnExpr)
		n.DefaultTkn = DefaultTkn
		n.DefaultCommaTkn = DefaultCommaTkn
		n.DoubleArrowTkn = DoubleArrowTkn
		n.ReturnExpr = ReturnExpr
		return n
	}
	n.Position = b.Pos.NewNodeListNodePosition(items, ReturnExpr)
	n.Exprs = items
	n.SeparatorTkns = Exprs.getSeps()
	n.DoubleArrowTkn = DoubleArrowTkn
	n.ReturnExpr = ReturnExpr
	return n
}

func (b *Builder) NewNameType(
	IdentifierTkn *token.Token,
) *ast.Identifier {
	return b.newIdent(IdentifierTkn)
}

func (b *Builder) NewNullableType(
	QuestionTkn *token.Token,
	Expr ast.Vertex,
) *ast.Nullable {
	n := b.arena.nullables.get()
	n.Position = b.Pos.NewTokenNodePosition(QuestionTkn, Expr)
	n.QuestionTkn = QuestionTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewUnionType(
	Types *delimited,
) *ast.Union {
	n := b.arena.unions.get()
	n.Position = b.Pos.NewNodeListPosition(Types.getItems())
	n.Types = Types.getItems()
	n.SeparatorTkns = Types.getSeps()
	return n
}

func (b *Builder) NewIntersectionType(
	Types *delimited,
) *ast.Intersection {
	return &ast.Intersection{
		Position:      b.Pos.NewNodeListPosition(Types.getItems()),
		Types:         Types.getItems(),
		SeparatorTkns: Types.getSeps(),
	}
}

func (b *Builder) NewTry(
	TryTkn *token.Token,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
	Catches *delimited,
	Finally ast.Vertex,
) *ast.StmtTry {
	var pos *position.Position
	catches := Catches.getItems()

	if Finally != nil {
		pos = b.Pos.NewTokenNodePosition(TryTkn, Finally)
	} else {
		pos = b.Pos.NewTokenNodeListPosition(TryTkn, catches)
	}

	return &ast.StmtTry{
		Position:             pos,
		TryTkn:               TryTkn,
		OpenCurlyBracketTkn:  OpenCurlyBracketTkn,
		Stmts:                Stmts,
		CloseCurlyBracketTkn: CloseCurlyBracketTkn,
		Catches:              catches,
		Finally:              Finally,
	}
}

func (b *Builder) NewCatch(
	CatchTkn *token.Token,
	OpenParenthesisTkn *token.Token,
	CatchNameList *delimited,
	Variable *token.Token,
	CloseParenthesisTkn *token.Token,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtCatch {
	var variable ast.Vertex
	if Variable != nil {
		variable = b.NewSimpleVariable(Variable)
	}

	return &ast.StmtCatch{
		Position:             b.Pos.NewTokensPosition(CatchTkn, CloseCurlyBracketTkn),
		CatchTkn:             CatchTkn,
		OpenParenthesisTkn:   OpenParenthesisTkn,
		Types:                CatchNameList.getItems(),
		SeparatorTkns:        CatchNameList.getSeps(),
		Var:                  variable,
		CloseParenthesisTkn:  CloseParenthesisTkn,
		OpenCurlyBracketTkn:  OpenCurlyBracketTkn,
		Stmts:                Stmts,
		CloseCurlyBracketTkn: CloseCurlyBracketTkn,
	}
}

func (b *Builder) NewThrowStmt(
	ThrowTkn *token.Token,
	Expr ast.Vertex,
) *ast.StmtThrow {
	n := b.arena.stmtThrows.get()
	n.Position = b.Pos.NewTokenNodePosition(ThrowTkn, Expr)
	n.ThrowTkn = ThrowTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewThrowExpr(
	ThrowTkn *token.Token,
	Expr ast.Vertex,
) *ast.ExprThrow {
	n := b.arena.exprThrows.get()
	n.Position = b.Pos.NewTokenNodePosition(ThrowTkn, Expr)
	n.ThrowTkn = ThrowTkn
	n.Expr = Expr
	return n
}

func (b *Builder) NewParameter(
	AttrGroups []ast.Vertex,
	Modifiers []ast.Vertex,
	Type ast.Vertex,
	AmpersandTkn *token.Token,
	VariadicTkn *token.Token,
	VarTkn *token.Token,
	EqualTkn *token.Token,
	DefaultValue ast.Vertex,
	WithDefault bool,
) *ast.Parameter {
	var pos *position.Position

	if WithDefault {
		if AttrGroups != nil {
			pos = b.Pos.NewNodeListNodePosition(AttrGroups, DefaultValue)
		} else if Modifiers != nil {
			pos = b.Pos.NewNodeListNodePosition(Modifiers, DefaultValue)
		} else if Type != nil {
			pos = b.Pos.NewNodesPosition(Type, DefaultValue)
		} else if AmpersandTkn != nil {
			pos = b.Pos.NewTokenNodePosition(AmpersandTkn, DefaultValue)
		} else if VariadicTkn != nil {
			pos = b.Pos.NewTokenNodePosition(VariadicTkn, DefaultValue)
		} else {
			pos = b.Pos.NewTokenNodePosition(VarTkn, DefaultValue)
		}
	} else {
		if AttrGroups != nil {
			pos = b.Pos.NewNodeListTokenPosition(AttrGroups, VarTkn)
		} else if Modifiers != nil {
			pos = b.Pos.NewNodeListTokenPosition(Modifiers, VarTkn)
		} else if Type != nil {
			pos = b.Pos.NewNodeTokenPosition(Type, VarTkn)
		} else if AmpersandTkn != nil {
			pos = b.Pos.NewTokensPosition(AmpersandTkn, VarTkn)
		} else if VariadicTkn != nil {
			pos = b.Pos.NewTokensPosition(VariadicTkn, VarTkn)
		} else {
			pos = b.Pos.NewTokenPosition(VarTkn)
		}
	}

	p := b.arena.parameters.get()
	p.Position = pos
	p.AttrGroups = AttrGroups
	p.Modifiers = Modifiers
	p.Type = Type
	p.AmpersandTkn = AmpersandTkn
	p.VariadicTkn = VariadicTkn
	p.Var = b.NewSimpleVariable(VarTkn)
	p.EqualTkn = EqualTkn
	p.DefaultValue = DefaultValue
	return p
}

func (b *Builder) NewAttribute(
	Name ast.Vertex,
	args *delimited,
) *ast.Attribute {
	n := b.arena.attributes.get()
	n.Name = Name
	if args == nil || args.open == nil {
		n.Position = b.Pos.NewNodePosition(Name)
		return n
	}

	n.Position = b.Pos.NewNodeTokenPosition(Name, args.close)
	n.OpenParenthesisTkn = args.open
	n.Args = args.items
	n.SeparatorTkns = args.seps
	n.EllipsisTkn = args.extra
	n.CloseParenthesisTkn = args.close
	return n
}

func (b *Builder) NewAttributeGroup(
	OpenAttributeTkn *token.Token,
	AttrsList *delimited,
	OptionalCommaTkn *token.Token,
	CloseAttributeTkn *token.Token,
) *ast.AttributeGroup {
	seps := AttrsList.getSeps()
	if OptionalCommaTkn != nil {
		seps = b.appendSep(seps, OptionalCommaTkn)
	}
	n := b.arena.attrGroups.get()
	n.Position = b.Pos.NewTokensPosition(OpenAttributeTkn, CloseAttributeTkn)
	n.OpenAttributeTkn = OpenAttributeTkn
	n.Attrs = AttrsList.getItems()
	n.SeparatorTkns = seps
	n.CloseAttributeTkn = CloseAttributeTkn
	return n
}

func (b *Builder) NewClass(
	AttrGroups []ast.Vertex,
	Modifiers []ast.Vertex,
	ClassTkn *token.Token,
	Name *token.Token,

	ExtendsFrom *tknNode,
	ImplementsList *delimited,

	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtClass {
	var pos *position.Position
	if AttrGroups != nil {
		pos = b.Pos.NewNodeListTokenPosition(AttrGroups, CloseCurlyBracketTkn)
	} else if Modifiers != nil {
		pos = b.Pos.NewNodeListTokenPosition(Modifiers, CloseCurlyBracketTkn)
	} else {
		pos = b.Pos.NewTokensPosition(ClassTkn, CloseCurlyBracketTkn)
	}

	var name ast.Vertex
	if Name != nil {
		name = b.newIdent(Name)
	}

	class := b.arena.classes.get()
	class.Position = pos
	class.AttrGroups = AttrGroups
	class.Modifiers = Modifiers
	class.ClassTkn = ClassTkn
	class.Name = name
	class.ExtendsTkn = ExtendsFrom.getTkn()
	class.Extends = ExtendsFrom.getNode()
	class.ImplementsTkn = ImplementsList.getOpen()
	class.Implements = ImplementsList.getItems()
	class.ImplementsSeparatorTkns = ImplementsList.getSeps()
	class.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	class.Stmts = Stmts
	class.CloseCurlyBracketTkn = CloseCurlyBracketTkn

	return class
}

func (b *Builder) NewAnonClass(
	AttrGroups []ast.Vertex,
	ClassTkn *token.Token,

	ArgList *delimited,

	ExtendsFrom *tknNode,
	ImplementsList *delimited,

	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtClass {
	class := b.NewClass(
		AttrGroups,
		nil, // Modifiers
		ClassTkn,
		nil, // Name
		ExtendsFrom,
		ImplementsList,
		OpenCurlyBracketTkn,
		Stmts,
		CloseCurlyBracketTkn,
	)

	if ArgList == nil || ArgList.open == nil {
		return class
	}

	class.OpenParenthesisTkn = ArgList.open
	class.Args = ArgList.items
	class.EllipsisTkn = ArgList.extra
	class.SeparatorTkns = ArgList.seps
	class.CloseParenthesisTkn = ArgList.close

	return class
}

func (b *Builder) NewTrait(
	AttrGroups []ast.Vertex,
	TraitTkn *token.Token,
	Name *token.Token,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtTrait {
	n := b.arena.traits.get()
	n.Position = b.Pos.NewOptionalListTokensPosition(AttrGroups, TraitTkn, CloseCurlyBracketTkn)
	n.AttrGroups = AttrGroups
	n.TraitTkn = TraitTkn
	n.Name = b.newIdent(Name)
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	return n
}

func (b *Builder) NewInterface(
	AttrGroups []ast.Vertex,
	InterfaceTkn *token.Token,
	Name *token.Token,
	ExtendsFrom *delimited,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtInterface {
	n := b.arena.interfaces.get()
	n.Position = b.Pos.NewOptionalListTokensPosition(AttrGroups, InterfaceTkn, CloseCurlyBracketTkn)
	n.AttrGroups = AttrGroups
	n.InterfaceTkn = InterfaceTkn
	n.Name = b.newIdent(Name)
	n.ExtendsTkn = ExtendsFrom.getOpen()
	n.Extends = ExtendsFrom.getItems()
	n.ExtendsSeparatorTkns = ExtendsFrom.getSeps()
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	return n
}

func (b *Builder) NewEnum(
	AttrGroups []ast.Vertex,
	EnumTkn *token.Token,
	Name *token.Token,

	EnumScalarType *tknNode,

	ImplementsList *delimited,

	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtEnum {
	var pos *position.Position
	if AttrGroups != nil {
		pos = b.Pos.NewNodeListTokenPosition(AttrGroups, CloseCurlyBracketTkn)
	} else {
		pos = b.Pos.NewTokensPosition(EnumTkn, CloseCurlyBracketTkn)
	}

	n := b.arena.enums.get()
	n.Position = pos
	n.AttrGroups = AttrGroups
	n.EnumTkn = EnumTkn
	n.Name = b.NewIdentifier(Name)
	n.ColonTkn = EnumScalarType.getTkn()
	n.Type = EnumScalarType.getNode()
	n.ImplementsTkn = ImplementsList.getOpen()
	n.Implements = ImplementsList.getItems()
	n.ImplementsSeparatorTkns = ImplementsList.getSeps()
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	return n
}

func (b *Builder) NewEnumCase(
	AttrGroups []ast.Vertex,
	CaseTkn *token.Token,
	Name *token.Token,
	Expr *tknNode,
	SemiColonTkn *token.Token,
) *ast.EnumCase {
	var pos *position.Position

	if AttrGroups != nil {
		pos = b.Pos.NewNodeListTokenPosition(AttrGroups, SemiColonTkn)
	} else {
		pos = b.Pos.NewTokensPosition(CaseTkn, SemiColonTkn)
	}

	n := b.arena.enumCases.get()
	n.Position = pos
	n.CaseTkn = CaseTkn
	n.AttrGroups = AttrGroups
	n.Name = b.NewIdentifier(Name)
	n.EqualTkn = Expr.getTkn()
	n.Expr = Expr.getNode()
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewFunction(
	AttrGroups []ast.Vertex,
	FunctionTkn *token.Token,
	AmpersandTkn *token.Token,
	Name *token.Token,
	OpenParenthesisTkn *token.Token,
	Params *delimited,
	CloseParenthesisTkn *token.Token,
	RetType *tknNode,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
) *ast.StmtFunction {
	n := b.arena.functions.get()
	n.Position = b.Pos.NewOptionalListTokensPosition(AttrGroups, FunctionTkn, CloseCurlyBracketTkn)
	n.AttrGroups = AttrGroups
	n.FunctionTkn = FunctionTkn
	n.AmpersandTkn = AmpersandTkn
	n.Name = b.newIdent(Name)
	n.OpenParenthesisTkn = OpenParenthesisTkn
	n.Params = Params.getItems()
	n.SeparatorTkns = Params.getSeps()
	n.CloseParenthesisTkn = CloseParenthesisTkn
	n.ColonTkn = RetType.getTkn()
	n.ReturnType = RetType.getNode()
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	return n
}

func (b *Builder) NewPropertyHook(final, byRef, name *token.Token, tail *ast.PropertyHook) *ast.PropertyHook {
	if name != nil {
		tail.Name = strings.ToLower(string(name.Value))
	}
	tail.Final = final != nil
	tail.ByRef = byRef != nil
	return tail
}

func (b *Builder) NewPropertyList(
	AttrGroups []ast.Vertex,
	Modifiers []ast.Vertex,
	Type ast.Vertex,
	PropsList *delimited,
	SemiColonTkn *token.Token,
) *ast.StmtPropertyList {
	var pos *position.Position

	if AttrGroups != nil {
		pos = b.Pos.NewNodeListTokenPosition(AttrGroups, SemiColonTkn)
	} else {
		pos = b.Pos.NewNodeListTokenPosition(Modifiers, SemiColonTkn)
	}

	n := b.arena.propLists.get()
	n.Position = pos
	n.AttrGroups = AttrGroups
	n.Modifiers = Modifiers
	n.Type = Type
	n.Props = PropsList.getItems()
	n.SeparatorTkns = PropsList.getSeps()
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewClassConstList(
	AttrGroups []ast.Vertex,
	Modifiers []ast.Vertex,
	ConstTkn *token.Token,
	ConstList *delimited,
	SemiColonTkn *token.Token,
) *ast.StmtClassConstList {
	var pos *position.Position

	if AttrGroups != nil {
		pos = b.Pos.NewNodeListTokenPosition(AttrGroups, SemiColonTkn)
	} else {
		pos = b.Pos.NewOptionalListTokensPosition(Modifiers, ConstTkn, SemiColonTkn)
	}

	n := b.arena.classConstLists.get()
	n.Position = pos
	n.AttrGroups = AttrGroups
	n.Modifiers = Modifiers
	n.ConstTkn = ConstTkn
	n.Consts = ConstList.getItems()
	n.SeparatorTkns = ConstList.getSeps()
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewClassMethod(
	AttrGroups []ast.Vertex,
	Modifiers []ast.Vertex,
	FunctionTkn *token.Token,
	AmpersandTkn *token.Token,
	Name *token.Token,

	OpenParenthesisTkn *token.Token,
	Params *delimited,
	CloseParenthesisTkn *token.Token,

	RetType *tknNode,

	Stmt ast.Vertex,
) *ast.StmtClassMethod {
	var pos *position.Position

	if AttrGroups != nil {
		pos = b.Pos.NewNodeListNodePosition(AttrGroups, Stmt)
	} else if Modifiers != nil {
		pos = b.Pos.NewNodeListNodePosition(Modifiers, Stmt)
	} else {
		pos = b.Pos.NewTokenNodePosition(FunctionTkn, Stmt)
	}

	n := b.arena.classMethods.get()
	n.Position = pos
	n.AttrGroups = AttrGroups
	n.Modifiers = Modifiers
	n.FunctionTkn = FunctionTkn
	n.AmpersandTkn = AmpersandTkn
	n.Name = b.newIdent(Name)
	n.OpenParenthesisTkn = OpenParenthesisTkn
	n.Params = Params.getItems()
	n.SeparatorTkns = Params.getSeps()
	n.CloseParenthesisTkn = CloseParenthesisTkn
	n.ColonTkn = RetType.getTkn()
	n.ReturnType = RetType.getNode()
	n.Stmt = Stmt
	return n
}

func (b *Builder) NewNamespace(
	NsTkn *token.Token,
	Name ast.Vertex,
	OpenCurlyBracketTkn *token.Token,
	Stmts []ast.Vertex,
	CloseCurlyBracketTkn *token.Token,
	SemiColonTkn *token.Token,
) *ast.StmtNamespace {
	var pos *position.Position

	if SemiColonTkn != nil {
		pos = b.Pos.NewTokensPosition(NsTkn, SemiColonTkn)
	} else {
		pos = b.Pos.NewTokensPosition(NsTkn, CloseCurlyBracketTkn)
	}

	n := b.arena.namespaces.get()
	n.Position = pos
	n.NsTkn = NsTkn
	n.Name = Name
	n.OpenCurlyBracketTkn = OpenCurlyBracketTkn
	n.Stmts = Stmts
	n.CloseCurlyBracketTkn = CloseCurlyBracketTkn
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewUseList(
	UseTkn *token.Token,
	Type *token.Token,
	UsesList *delimited,
	SemiColonTkn *token.Token,
) *ast.StmtUseList {
	n := b.arena.useLists.get()
	n.Position = b.Pos.NewTokensPosition(UseTkn, SemiColonTkn)
	n.UseTkn = UseTkn
	n.Type = b.NewIdentifier(Type)
	n.Uses = UsesList.getItems()
	n.SeparatorTkns = UsesList.getSeps()
	n.SemiColonTkn = SemiColonTkn
	return n
}

func (b *Builder) NewGroupUseList(
	UseTkn *token.Token,
	Type *token.Token,

	Prefix ast.Vertex,

	NsSeparatorTkn *token.Token,

	OpenCurlyBracketTkn *token.Token,

	UsesList *delimited,

	CloseCurlyBracketTkn *token.Token,
	SemiColonTkn *token.Token,
) *ast.StmtGroupUseList {
	groupUse := &ast.StmtGroupUseList{
		Position:             b.Pos.NewTokensPosition(UseTkn, SemiColonTkn),
		UseTkn:               UseTkn,
		Type:                 b.NewIdentifier(Type),
		Prefix:               Prefix,
		NsSeparatorTkn:       NsSeparatorTkn,
		OpenCurlyBracketTkn:  OpenCurlyBracketTkn,
		Uses:                 UsesList.getItems(),
		SeparatorTkns:        UsesList.getSeps(),
		CloseCurlyBracketTkn: CloseCurlyBracketTkn,
		SemiColonTkn:         SemiColonTkn,
	}

	if n, ok := Prefix.(*ast.NameFullyQualified); ok {
		groupUse.LeadingNsSeparatorTkn = n.NsSeparatorTkn

		pos := b.Pos.CopyPosition(n.Position)
		pos.StartPos++
		prefix := b.arena.names.get()
		prefix.Position = pos
		prefix.Parts = n.Parts
		prefix.SeparatorTkns = n.SeparatorTkns
		if len(n.Parts) == 0 && len(n.Value) > 0 {
			prefix.Value = bytes.TrimPrefix(n.Value, []byte{'\\'})
		}

		groupUse.Prefix = prefix
	}

	return groupUse
}

func (b *Builder) NewUse(
	Type ast.Vertex,

	UseName ast.Vertex,

	AsTkn *token.Token,
	Alias *token.Token,
) *ast.StmtUse {
	use := b.arena.uses.get()
	use.Type = Type
	use.Use = UseName
	use.AsTkn = AsTkn
	use.Alias = b.NewIdentifier(Alias)

	if Alias != nil {
		use.Position = b.Pos.NewNodeTokenPosition(UseName, Alias)
	} else {
		use.Position = b.Pos.NewNodePosition(UseName)
	}

	if n, ok := UseName.(*ast.NameFullyQualified); ok {
		use.NsSeparatorTkn = n.NsSeparatorTkn

		pos := b.Pos.CopyPosition(n.Position)
		pos.StartPos++
		name := b.arena.names.get()
		name.Position = pos
		name.Parts = n.Parts
		name.SeparatorTkns = n.SeparatorTkns
		if len(n.Parts) == 0 && len(n.Value) > 0 {
			name.Value = bytes.TrimPrefix(n.Value, []byte{'\\'})
		}

		use.Use = name
	}

	return use
}

// WithParameterHooks retains promoted property hooks and includes them in the parameter span.
func (b *Builder) WithParameterHooks(parameter *ast.Parameter, hooks *propertyHookList, close *token.Token) *ast.Parameter {
	if hooks != nil {
		parameter.Hooks = hooks.items
	}
	parameter.Position = b.Pos.NewNodeTokenPosition(parameter, close)
	return parameter
}
