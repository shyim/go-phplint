package traverser

import (
	"github.com/shyim/go-phplint/internal/ast"
)

//go:generate go run traverser_gen.go

type CheckEntrance interface {
	EnterNode(ast.Vertex) bool
}

type NotifyLeave interface {
	LeaveNode(ast.Vertex)
}

type Traverser struct {
	v     ast.Visitor
	enter CheckEntrance
	leave NotifyLeave
}

func NewTraverser(v ast.Visitor) *Traverser {
	t := &Traverser{
		v: v,
	}
	if e, ok := v.(CheckEntrance); ok {
		t.enter = e
	}
	if l, ok := v.(NotifyLeave); ok {
		t.leave = l
	}
	return t
}

// NewNodeTraverser returns a Traverser that invokes enter/leave callbacks
// without calling per-node methods on an ast.Visitor.
func NewNodeTraverser(enter CheckEntrance, leave NotifyLeave) *Traverser {
	return &Traverser{
		enter: enter,
		leave: leave,
	}
}

func (t *Traverser) Traverse(n ast.Vertex) {
	if n != nil {
		n.Accept(t)
	}
}
