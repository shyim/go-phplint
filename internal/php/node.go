package php

import (
	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/position"
	"github.com/shyim/go-phplint/internal/token"
)

type ParserBrackets struct {
	Position        *position.Position
	OpenBracketTkn  *token.Token
	Child           ast.Vertex
	CloseBracketTkn *token.Token
}

func (n *ParserBrackets) Accept(v ast.Visitor) {
	if n != nil && n.Child != nil {
		n.Child.Accept(v)
	}
}

func (n *ParserBrackets) GetPosition() *position.Position {
	return n.Position
}

func (n *ParserBrackets) GetType() ast.Type {
	return ast.TypeNone
}

// TraitAdaptationList node
type TraitAdaptationList struct {
	Position             *position.Position
	OpenCurlyBracketTkn  *token.Token
	Adaptations          []ast.Vertex
	CloseCurlyBracketTkn *token.Token
}

func (n *TraitAdaptationList) Accept(v ast.Visitor) {
	if n == nil {
		return
	}
	for _, item := range n.Adaptations {
		if item != nil {
			item.Accept(v)
		}
	}
}

func (n *TraitAdaptationList) GetPosition() *position.Position {
	return n.Position
}

func (n *TraitAdaptationList) GetType() ast.Type {
	return ast.TypeNone
}

// TraitMethodRef node
type TraitMethodRef struct {
	Position       *position.Position
	Trait          ast.Vertex
	DoubleColonTkn *token.Token
	Method         ast.Vertex
}

func (n *TraitMethodRef) Accept(v ast.Visitor) {
	if n == nil {
		return
	}
	if n.Trait != nil {
		n.Trait.Accept(v)
	}
	if n.Method != nil {
		n.Method.Accept(v)
	}
}

func (n *TraitMethodRef) GetPosition() *position.Position {
	return n.Position
}

func (n *TraitMethodRef) GetType() ast.Type {
	return ast.TypeNone
}
