package php

import (
	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/token"
)

// tknNode pairs a leading token with a child node (such as a return type `: T`
// or enum case initializer `= expr`). Allocated from Arena so yySymType stores
// only a single pointer.
type tknNode struct {
	tkn  *token.Token
	node ast.Vertex
}

func (t *tknNode) getTkn() *token.Token {
	if t == nil {
		return nil
	}
	return t.tkn
}

func (t *tknNode) getNode() ast.Vertex {
	if t == nil {
		return nil
	}
	return t.node
}

// propertyHookList wraps []ast.PropertyHook so yySymType stores only a single
// pointer instead of a 24-byte slice header.
type propertyHookList struct {
	items []ast.PropertyHook
}

// delimited represents a comma-separated (or bar/ampersand-separated) list
// during parsing. Allocated from Arena so yySymType stores only a single
// pointer instead of a 72-byte struct.
type delimited struct {
	items []ast.Vertex
	seps  []*token.Token
	open  *token.Token
	close *token.Token
	extra *token.Token
}

func (d *delimited) getItems() []ast.Vertex {
	if d == nil {
		return nil
	}
	return d.items
}

func (d *delimited) getSeps() []*token.Token {
	if d == nil {
		return nil
	}
	return d.seps
}

func (d *delimited) getOpen() *token.Token {
	if d == nil {
		return nil
	}
	return d.open
}

func (d *delimited) getClose() *token.Token {
	if d == nil {
		return nil
	}
	return d.close
}

func (d *delimited) getExtra() *token.Token {
	if d == nil {
		return nil
	}
	return d.extra
}

// nonFidelitySeps provides zero-allocation backing storage for SeparatorTkns in
// non-fidelity mode, where callers only inspect len(SeparatorTkns). Slices are
// always formed with a 3-index expression so external appends cannot mutate it.
var nonFidelitySeps [64]*token.Token

func (b *Builder) newTknNode(tkn *token.Token, node ast.Vertex) *tknNode {
	tn := b.arena.tknNodes.get()
	tn.tkn = tkn
	tn.node = node
	return tn
}

func (b *Builder) newDelimited(open, extra, close *token.Token) *delimited {
	d := b.arena.delimited.get()
	d.open = open
	d.extra = extra
	d.close = close
	return d
}

func (b *Builder) withDelimitedOpen(open *token.Token, src *delimited) *delimited {
	if src == nil {
		d := b.arena.delimited.get()
		d.open = open
		return d
	}
	src.open = open
	return src
}

func (b *Builder) singleDelimited(node ast.Vertex) *delimited {
	if node == nil {
		return nil
	}
	d := b.arena.delimited.get()
	d.items = b.arena.vertices.singleVertex(node, 4)
	return d
}

func (b *Builder) twoDelimited(node1 ast.Vertex, sep *token.Token, node2 ast.Vertex) *delimited {
	d := b.arena.delimited.get()
	d.items = b.arena.vertices.twoVertices(node1, node2)
	if sep != nil {
		d.seps = b.appendSep(nil, sep)
	}
	return d
}

func (b *Builder) appendDelimited(list *delimited, sep *token.Token, node ast.Vertex) *delimited {
	if list == nil {
		if node == nil && sep == nil {
			return nil
		}
		list = b.arena.delimited.get()
	}
	if node != nil {
		list.items = b.arena.vertices.appendVertex(list.items, node)
	}
	if sep != nil {
		list.seps = b.appendSep(list.seps, sep)
	}
	return list
}

func (b *Builder) singleHookList(hook *ast.PropertyHook) *propertyHookList {
	hl := b.arena.hookLists.get()
	hl.items = []ast.PropertyHook{*hook}
	return hl
}

func (b *Builder) appendHookList(hl *propertyHookList, hook *ast.PropertyHook) *propertyHookList {
	hl.items = append(hl.items, *hook)
	return hl
}

func (b *Builder) appendSep(seps []*token.Token, sep *token.Token) []*token.Token {
	if b.Parser.fidelity {
		return append(seps, sep)
	}
	n := len(seps) + 1
	if n <= len(nonFidelitySeps) {
		return nonFidelitySeps[:n:n]
	}
	if n <= cap(seps) {
		return seps[:n]
	}
	return make([]*token.Token, n, n*2)
}

func (b *Builder) SingleVertex(node ast.Vertex) []ast.Vertex {
	if node == nil {
		return nil
	}
	return b.arena.vertices.singleVertex(node, 2)
}

func (b *Builder) AppendVertex(list []ast.Vertex, node ast.Vertex) []ast.Vertex {
	if node == nil {
		return list
	}
	return b.arena.vertices.appendVertex(list, node)
}
