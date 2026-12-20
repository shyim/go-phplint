package parser

import (
	"errors"

	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/conf"
	php "github.com/shyim/go-phplint/internal/php"
	"github.com/shyim/go-phplint/internal/token"
	"github.com/shyim/go-phplint/internal/version"
)

// ErrVersionOutOfRange is returned if the version is not supported
var ErrVersionOutOfRange = errors.New("the version is out of supported range")

var defaultVersion = &version.Version{Major: 7, Minor: 4}

// Parser interface
type Parser interface {
	Parse() int
	GetRootNode() ast.Vertex
}

// Session wraps a reusable PHP parser session whose AST, tokens, and positions
// remain valid until the next Reset or Parse call.
type Session struct {
	inner *php.Session
}

func NewSession() *Session {
	return &Session{inner: php.NewSession()}
}

func (s *Session) Parse(src []byte, config conf.Config) (ast.Vertex, []*token.Token, error) {
	if config.Version == nil {
		config.Version = defaultVersion
	}
	if config.Version.InPhp7Range() || config.Version.InPhp8Range() {
		root, tokens := s.inner.Parse(src, config)
		return root, tokens, nil
	}
	return nil, nil, ErrVersionOutOfRange
}

func (s *Session) Reset() {
	s.inner.Reset()
}

func Parse(src []byte, config conf.Config) (ast.Vertex, error) {
	if config.Version == nil {
		config.Version = defaultVersion
	}

	// The unified parser accepts the full PHP 7/8 syntax superset for every
	// supported profile. Version-specific rejection happens in the lexer
	// (reserved words, removed casts, heredoc rules) and in validation.
	if config.Version.InPhp7Range() || config.Version.InPhp8Range() {
		lexer := php.NewLexer(src, config)
		p := php.NewParser(lexer, config)
		p.Parse()
		return p.GetRootNode(), nil
	}

	return nil, ErrVersionOutOfRange
}
