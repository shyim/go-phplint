package posbuilder

import (
	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/position"
	"github.com/shyim/go-phplint/internal/token"
)

type Builder struct {
	pool *position.Pool
}

func NewBuilder() *Builder {
	return &Builder{
		pool: position.NewPool(position.DefaultBlockSize),
	}
}

// NewBuilderWithPool constructs a Builder sharing an existing position.Pool.
func NewBuilderWithPool(pool *position.Pool) *Builder {
	return &Builder{
		pool: pool,
	}
}

func (b *Builder) SetPool(pool *position.Pool) {
	b.pool = pool
}

// CopyPosition clones src into the pool so callers can safely mutate it.
func (b *Builder) CopyPosition(src *position.Position) *position.Position {
	pos := b.pool.Get()
	if src != nil {
		*pos = *src
	}
	return pos
}

func setStartFromNode(pos *position.Position, n ast.Vertex) {
	if n != nil {
		if p := n.GetPosition(); p != nil {
			pos.StartLine = p.StartLine
			pos.StartPos = p.StartPos
			pos.StartCol = p.StartCol
			return
		}
	}
	pos.StartLine = -1
	pos.StartPos = -1
	pos.StartCol = -1
}

func setEndFromNode(pos *position.Position, n ast.Vertex) {
	if n != nil {
		if p := n.GetPosition(); p != nil {
			pos.EndLine = p.EndLine
			pos.EndPos = p.EndPos
			pos.EndCol = p.EndCol
			return
		}
	}
	pos.EndLine = -1
	pos.EndPos = -1
	pos.EndCol = -1
}

func setStartFromList(pos *position.Position, list []ast.Vertex) {
	if len(list) == 0 {
		pos.StartLine = -1
		pos.StartPos = -1
		pos.StartCol = -1
		return
	}
	setStartFromNode(pos, list[0])
}

func setEndFromList(pos *position.Position, list []ast.Vertex) {
	if len(list) == 0 {
		pos.EndLine = -1
		pos.EndPos = -1
		pos.EndCol = -1
		return
	}
	setEndFromNode(pos, list[len(list)-1])
}

// NewNodeListPosition returns new Position
func (b *Builder) NewNodeListPosition(list []ast.Vertex) *position.Position {
	if len(list) == 1 && list[0] != nil {
		if p := list[0].GetPosition(); p != nil {
			return p
		}
	}
	pos := b.pool.Get()
	setStartFromList(pos, list)
	setEndFromList(pos, list)
	return pos
}

// NewNodePosition returns the node position. A wrapper node whose span is
// identical to its sole child shares the child's position instead of copying it.
func (b *Builder) NewNodePosition(n ast.Vertex) *position.Position {
	if n != nil {
		if p := n.GetPosition(); p != nil {
			return p
		}
	}
	pos := b.pool.Get()
	pos.StartLine = -1
	pos.EndLine = -1
	pos.StartPos = -1
	pos.EndPos = -1
	pos.StartCol = -1
	pos.EndCol = -1
	return pos
}

// NewTokenPosition returns the token position. A node whose span is exactly
// that token shares the token's position instead of copying it.
func (b *Builder) NewTokenPosition(t *token.Token) *position.Position {
	if t != nil && t.Position != nil {
		return t.Position
	}
	return b.pool.Get()
}

// NewTokensPosition returns new Position
func (b *Builder) NewTokensPosition(
	startToken *token.Token,
	endToken *token.Token,
) *position.Position {
	pos := b.pool.Get()
	sp := startToken.Position
	ep := endToken.Position
	pos.StartLine = sp.StartLine
	pos.EndLine = ep.EndLine
	pos.StartPos = sp.StartPos
	pos.EndPos = ep.EndPos
	pos.StartCol = sp.StartCol
	pos.EndCol = ep.EndCol
	return pos
}

// NewTokenNodePosition returns new Position
func (b *Builder) NewTokenNodePosition(t *token.Token, n ast.Vertex) *position.Position {
	pos := b.pool.Get()
	sp := t.Position
	pos.StartLine = sp.StartLine
	pos.StartPos = sp.StartPos
	pos.StartCol = sp.StartCol
	setEndFromNode(pos, n)
	return pos
}

// NewNodeTokenPosition returns new Position
func (b *Builder) NewNodeTokenPosition(n ast.Vertex, t *token.Token) *position.Position {
	pos := b.pool.Get()
	setStartFromNode(pos, n)
	ep := t.Position
	pos.EndLine = ep.EndLine
	pos.EndPos = ep.EndPos
	pos.EndCol = ep.EndCol
	return pos
}

// NewNodesPosition returns new Position
func (b *Builder) NewNodesPosition(startNode ast.Vertex, endNode ast.Vertex) *position.Position {
	pos := b.pool.Get()
	setStartFromNode(pos, startNode)
	setEndFromNode(pos, endNode)
	return pos
}

// NewNodeListTokenPosition returns new Position
func (b *Builder) NewNodeListTokenPosition(list []ast.Vertex, t *token.Token) *position.Position {
	pos := b.pool.Get()
	setStartFromList(pos, list)
	ep := t.Position
	pos.EndLine = ep.EndLine
	pos.EndPos = ep.EndPos
	pos.EndCol = ep.EndCol
	return pos
}

// NewTokenNodeListPosition returns new Position
func (b *Builder) NewTokenNodeListPosition(t *token.Token, list []ast.Vertex) *position.Position {
	pos := b.pool.Get()
	sp := t.Position
	pos.StartLine = sp.StartLine
	pos.StartPos = sp.StartPos
	pos.StartCol = sp.StartCol
	setEndFromList(pos, list)
	return pos
}

// NewNodeNodeListPosition returns new Position
func (b *Builder) NewNodeNodeListPosition(n ast.Vertex, list []ast.Vertex) *position.Position {
	pos := b.pool.Get()
	setStartFromNode(pos, n)
	setEndFromList(pos, list)
	return pos
}

// NewNodeListNodePosition returns new Position
func (b *Builder) NewNodeListNodePosition(list []ast.Vertex, n ast.Vertex) *position.Position {
	pos := b.pool.Get()
	setStartFromList(pos, list)
	setEndFromNode(pos, n)
	return pos
}

// NewOptionalListTokensPosition returns new Position
func (b *Builder) NewOptionalListTokensPosition(
	list []ast.Vertex,
	t *token.Token,
	endToken *token.Token,
) *position.Position {
	pos := b.pool.Get()
	ep := endToken.Position
	if list == nil {
		sp := t.Position
		pos.StartLine = sp.StartLine
		pos.StartPos = sp.StartPos
		pos.StartCol = sp.StartCol
	} else {
		setStartFromList(pos, list)
	}
	pos.EndLine = ep.EndLine
	pos.EndPos = ep.EndPos
	pos.EndCol = ep.EndCol
	return pos
}
