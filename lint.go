package phplint

import (
	"bytes"
	"fmt"
	"sort"
	"sync"

	"github.com/shyim/go-phplint/internal/conf"
	phperrors "github.com/shyim/go-phplint/internal/errors"
	phpparser "github.com/shyim/go-phplint/internal/parser"
	"github.com/shyim/go-phplint/internal/visitor/traverser"
)

// Options configures a lint operation.
type Options struct {
	PHPVersion Version
}

type lintSession struct {
	parser            *phpparser.Session
	filename          string
	parserDiagnostics []Diagnostic
	errHandler        func(*phperrors.Error)
	validator         compileValidator
	traverser         *traverser.Traverser
}

func (s *lintSession) handleParseError(parseError *phperrors.Error) {
	start, end := positionFromInternal(parseError.Pos)
	s.parserDiagnostics = append(s.parserDiagnostics, Diagnostic{
		Filename: s.filename,
		Message:  normalizeParserMessage(parseError.Msg),
		Phase:    PhaseParse,
		Start:    start,
		End:      end,
	})
}

var lintSessionPool = sync.Pool{
	New: func() any {
		s := &lintSession{
			parser: phpparser.NewSession(),
		}
		s.errHandler = s.handleParseError
		s.traverser = traverser.NewNodeTraverser(&s.validator, &s.validator)
		return s
	},
}

// Lint parses and compile-validates one PHP source file.
//
// Syntax and compile failures are returned as diagnostics. The error return is
// reserved for invalid options or an internal linter failure.
func Lint(filename string, source []byte, options Options) (diagnostics []Diagnostic, err error) {
	if !options.PHPVersion.valid() {
		return nil, fmt.Errorf("invalid PHP version %q", options.PHPVersion)
	}

	session := lintSessionPool.Get().(*lintSession)
	panicked := true
	defer func() {
		if recovered := recover(); recovered != nil {
			diagnostics = nil
			err = fmt.Errorf("internal parser failure: %v", recovered)
			return
		}
		if !panicked {
			session.filename = ""
			session.parserDiagnostics = nil
			session.parser.Reset()
			lintSessionPool.Put(session)
		}
	}()

	session.filename = filename
	session.parserDiagnostics = nil
	root, tokens, parseErr := session.parser.Parse(source, conf.Config{
		Version:          options.PHPVersion.internal(),
		ErrorHandlerFunc: session.errHandler,
	})
	if parseErr != nil {
		panicked = false
		return nil, fmt.Errorf("initialize PHP %s parser: %w", options.PHPVersion, parseErr)
	}

	diagnostics = prepareSource(source, tokens, options.PHPVersion, filename)
	if len(session.parserDiagnostics) > 0 {
		if len(diagnostics) == 0 {
			diagnostics = session.parserDiagnostics
		} else {
			diagnostics = append(diagnostics, session.parserDiagnostics...)
		}
		session.parserDiagnostics = nil
	} else if root != nil {
		if valDiags := session.validator.run(session.traverser, root, source, filename, options.PHPVersion); len(valDiags) > 0 {
			if len(diagnostics) == 0 {
				diagnostics = valDiags
			} else {
				diagnostics = append(diagnostics, valDiags...)
			}
		}
	}

	if len(diagnostics) > 1 {
		sortDiagnostics(diagnostics)
		diagnostics = deduplicateDiagnostics(diagnostics)
	}
	if len(diagnostics) > 0 {
		attachSourceLines(diagnostics, source)
	}

	panicked = false
	return diagnostics, nil
}

func attachSourceLines(diagnostics []Diagnostic, source []byte) {
	if len(diagnostics) == 0 {
		return
	}

	// Diagnostics are sorted by Start.Offset (hence non-decreasing Start.Line
	// in typical cases), so scan forward without splitting the whole source.
	curLine := 1
	curStart := 0
	for index := range diagnostics {
		target := diagnostics[index].Start.Line
		if target < 1 {
			continue
		}
		if target < curLine || curStart > len(source) {
			curLine = 1
			curStart = 0
		}
		for curLine < target {
			nl := bytes.IndexByte(source[curStart:], '\n')
			if nl < 0 {
				curStart = len(source) + 1
				break
			}
			curStart += nl + 1
			curLine++
		}
		if curStart > len(source) {
			continue
		}
		rest := source[curStart:]
		end := bytes.IndexByte(rest, '\n')
		var line []byte
		if end < 0 {
			line = rest
		} else {
			line = rest[:end]
		}
		if len(line) > 0 && line[len(line)-1] == '\r' {
			line = line[:len(line)-1]
		}
		diagnostics[index].SourceLine = string(line)
	}
}

func normalizeParserMessage(message string) string {
	if message == "" {
		return "syntax error"
	}
	return message
}

func sortDiagnostics(diagnostics []Diagnostic) {
	sort.SliceStable(diagnostics, func(i, j int) bool {
		left, right := diagnostics[i], diagnostics[j]
		if left.Start.Offset != right.Start.Offset {
			return left.Start.Offset < right.Start.Offset
		}
		if left.Phase != right.Phase {
			return left.Phase < right.Phase
		}
		return left.Message < right.Message
	})
}

func deduplicateDiagnostics(diagnostics []Diagnostic) []Diagnostic {
	if len(diagnostics) < 2 {
		return diagnostics
	}

	result := diagnostics[:0]
	var previous Diagnostic
	for index, diagnostic := range diagnostics {
		if index > 0 &&
			diagnostic.Phase == previous.Phase &&
			diagnostic.Start.Offset == previous.Start.Offset &&
			diagnostic.End.Offset == previous.End.Offset &&
			diagnostic.Message == previous.Message {
			continue
		}

		result = append(result, diagnostic)
		previous = diagnostic
	}

	return result
}
