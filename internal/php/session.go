package php

import (
	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/conf"
	"github.com/shyim/go-phplint/internal/posbuilder"
	"github.com/shyim/go-phplint/internal/position"
	"github.com/shyim/go-phplint/internal/token"
)

const maxRetainedTokens = 32768

// Session holds reusable lexer, parser, slab pools, and token storage for
// callers (such as phplint.Lint) that consume the AST and tokens within one
// call and discard them before calling Reset.
type Session struct {
	lexer  Lexer
	parser Parser
	yy     yyParserImpl
	tokens []*token.Token
}

func NewSession() *Session {
	s := &Session{
		tokens: make([]*token.Token, 0, 1024),
	}
	s.lexer.tokenPool = token.NewPool(512)
	s.lexer.positionPool = position.NewPool(1024)
	s.lexer.stack = s.lexer.stackBuf[:0]
	s.lexer.newLines.Init()

	s.parser.Lexer = &s.lexer
	s.parser.arenaStore.init()
	s.parser.builderStore = Builder{
		Pos:    posbuilder.NewBuilderWithPool(s.lexer.positionPool),
		Parser: &s.parser,
		arena:  &s.parser.arenaStore,
	}
	s.parser.builder = &s.parser.builderStore
	return s
}

// Parse lexes and parses src using the session's reusable pools. The returned
// AST and token slice remain valid only until the next Reset or Parse call.
func (s *Session) Parse(src []byte, config conf.Config) (ast.Vertex, []*token.Token) {
	s.tokens = s.tokens[:0]
	s.lexer.reset(src, config)

	s.parser.currentToken = nil
	s.parser.rootNode = nil
	s.parser.errHandlerFunc = config.ErrorHandlerFunc
	s.parser.phpVersion = config.Version
	s.parser.fidelity = config.Fidelity
	s.parser.tokens = &s.tokens

	s.yy.Parse(&s.parser)
	return s.parser.rootNode, s.tokens
}

// Reset clears pointers inside all reusable slabs and buffers so neither the
// previous source slice nor any AST nodes stay reachable across calls.
func (s *Session) Reset() {
	clear(s.yy.stack[:])
	s.yy.lval = yySymType{}

	if len(s.tokens) > 0 {
		clear(s.tokens)
	}
	if cap(s.tokens) > maxRetainedTokens {
		s.tokens = make([]*token.Token, 0, 1024)
	} else {
		s.tokens = s.tokens[:0]
	}

	s.lexer.data = nil
	s.lexer.heredocLabel = nil
	s.lexer.errHandlerFunc = nil
	s.lexer.tokenPool.Reset()
	s.lexer.positionPool.Reset()

	s.parser.currentToken = nil
	s.parser.rootNode = nil
	s.parser.errHandlerFunc = nil
	s.parser.arenaStore.reset()
}
