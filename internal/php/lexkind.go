package php

import "github.com/shyim/go-phplint/internal/token"

// literalFitsInt reports whether the integer literal digits fit in a Go int
// after underscores are ignored. Invalid digits fail the same way strconv.ParseInt does.
func literalFitsInt(src []byte, base int) bool {
	if base < 2 || base > 36 {
		return false
	}
	maxInt := uint64(^uint(0) >> 1)
	var n uint64
	digits := 0
	for _, c := range src {
		if c == '_' {
			continue
		}
		var d byte
		switch {
		case c >= '0' && c <= '9':
			d = c - '0'
		case c >= 'a' && c <= 'z':
			d = c - 'a' + 10
		case c >= 'A' && c <= 'Z':
			d = c - 'A' + 10
		default:
			return false
		}
		if int(d) >= base {
			return false
		}
		digits++
		if n > (maxInt-uint64(d))/uint64(base) {
			return false
		}
		n = n*uint64(base) + uint64(d)
	}
	return digits > 0
}

func (lex *Lexer) integerToken(prefix, base int) token.ID {
	if literalFitsInt(lex.data[lex.ts+prefix:lex.te], base) {
		return token.T_LNUMBER
	}
	return token.T_DNUMBER
}

type keyword struct {
	text         string
	id           token.ID
	gated        bool
	major, minor uint64
}

func (lex *Lexer) identifierToken() token.ID {
	word := lex.data[lex.ts:lex.te]
	switch len(word) {
	case 2:
		switch word[0] | 0x20 {
		case 'a':
			if word[1]|0x20 == 's' {
				return token.T_AS
			}
		case 'd':
			if word[1]|0x20 == 'o' {
				return token.T_DO
			}
		case 'f':
			if word[1]|0x20 == 'n' {
				if lex.versionAtLeast(7, 4) {
					return token.T_FN
				}
				return token.T_STRING
			}
		case 'i':
			if word[1]|0x20 == 'f' {
				return token.T_IF
			}
		case 'o':
			if word[1]|0x20 == 'r' {
				return token.T_LOGICAL_OR
			}
		}
	case 3:
		switch word[0] | 0x20 {
		case 'a':
			if equalFoldASCII(word, "and") {
				return token.T_LOGICAL_AND
			}
		case 'd':
			if equalFoldASCII(word, "die") {
				return token.T_EXIT
			}
		case 'f':
			if equalFoldASCII(word, "for") {
				return token.T_FOR
			}
		case 'n':
			if equalFoldASCII(word, "new") {
				return token.T_NEW
			}
		case 't':
			if equalFoldASCII(word, "try") {
				return token.T_TRY
			}
		case 'u':
			if equalFoldASCII(word, "use") {
				return token.T_USE
			}
		case 'v':
			if equalFoldASCII(word, "var") {
				return token.T_VAR
			}
		case 'x':
			if equalFoldASCII(word, "xor") {
				return token.T_LOGICAL_XOR
			}
		}
	case 4:
		switch word[0] | 0x20 {
		case 'c':
			if equalFoldASCII(word, "case") {
				return token.T_CASE
			}
		case 'e':
			switch word[1] | 0x20 {
			case 'c':
				if equalFoldASCII(word, "echo") {
					return token.T_ECHO
				}
			case 'l':
				if equalFoldASCII(word, "else") {
					return token.T_ELSE
				}
			case 'n':
				if equalFoldASCII(word, "enum") {
					if lex.versionAtLeast(8, 0) {
						return token.T_ENUM
					}
					return token.T_STRING
				}
			case 'v':
				if equalFoldASCII(word, "eval") {
					return token.T_EVAL
				}
			case 'x':
				if equalFoldASCII(word, "exit") {
					return token.T_EXIT
				}
			}
		case 'g':
			if equalFoldASCII(word, "goto") {
				return token.T_GOTO
			}
		case 'l':
			if equalFoldASCII(word, "list") {
				return token.T_LIST
			}
		}
	case 5:
		switch word[0] | 0x20 {
		case 'a':
			if equalFoldASCII(word, "array") {
				return token.T_ARRAY
			}
		case 'b':
			if equalFoldASCII(word, "break") {
				return token.T_BREAK
			}
		case 'c':
			switch word[1] | 0x20 {
			case 'a':
				if equalFoldASCII(word, "catch") {
					return token.T_CATCH
				}
			case 'l':
				if equalFoldASCII(word, "class") {
					return token.T_CLASS
				}
				if equalFoldASCII(word, "clone") {
					return token.T_CLONE
				}
			case 'o':
				if equalFoldASCII(word, "const") {
					return token.T_CONST
				}
			}
		case 'e':
			if equalFoldASCII(word, "empty") {
				return token.T_EMPTY
			}
			if equalFoldASCII(word, "endif") {
				return token.T_ENDIF
			}
		case 'f':
			if equalFoldASCII(word, "final") {
				return token.T_FINAL
			}
		case 'i':
			if equalFoldASCII(word, "isset") {
				return token.T_ISSET
			}
		case 'm':
			if equalFoldASCII(word, "match") {
				if lex.versionAtLeast(8, 0) {
					return token.T_MATCH
				}
				return token.T_STRING
			}
		case 'p':
			if equalFoldASCII(word, "print") {
				return token.T_PRINT
			}
		case 't':
			if equalFoldASCII(word, "throw") {
				return token.T_THROW
			}
			if equalFoldASCII(word, "trait") {
				return token.T_TRAIT
			}
		case 'u':
			if equalFoldASCII(word, "unset") {
				return token.T_UNSET
			}
		case 'w':
			if equalFoldASCII(word, "while") {
				return token.T_WHILE
			}
		case 'y':
			if equalFoldASCII(word, "yield") {
				return token.T_YIELD
			}
		}
	case 6:
		switch word[0] | 0x20 {
		case 'e':
			if equalFoldASCII(word, "elseif") {
				return token.T_ELSEIF
			}
			if equalFoldASCII(word, "endfor") {
				return token.T_ENDFOR
			}
		case 'g':
			if equalFoldASCII(word, "global") {
				return token.T_GLOBAL
			}
		case 'p':
			if equalFoldASCII(word, "public") {
				if lex.consumeSetVisibility() {
					return token.T_PUBLIC_SET
				}
				return token.T_PUBLIC
			}
		case 'r':
			if equalFoldASCII(word, "return") {
				return token.T_RETURN
			}
		case 's':
			if equalFoldASCII(word, "static") {
				return token.T_STATIC
			}
			if equalFoldASCII(word, "switch") {
				return token.T_SWITCH
			}
		}
	case 7:
		if word[0] == '_' {
			if equalFoldASCII(word, "__dir__") {
				return token.T_DIR
			}
			return token.T_STRING
		}
		switch word[0] | 0x20 {
		case 'd':
			if equalFoldASCII(word, "declare") {
				return token.T_DECLARE
			}
			if equalFoldASCII(word, "default") {
				return token.T_DEFAULT
			}
		case 'e':
			if equalFoldASCII(word, "extends") {
				return token.T_EXTENDS
			}
		case 'f':
			if equalFoldASCII(word, "finally") {
				return token.T_FINALLY
			}
			if equalFoldASCII(word, "foreach") {
				return token.T_FOREACH
			}
		case 'i':
			if equalFoldASCII(word, "include") {
				return token.T_INCLUDE
			}
		case 'p':
			if equalFoldASCII(word, "private") {
				if lex.consumeSetVisibility() {
					return token.T_PRIVATE_SET
				}
				return token.T_PRIVATE
			}
		case 'r':
			if equalFoldASCII(word, "require") {
				return token.T_REQUIRE
			}
		}
	case 8:
		if word[0] == '_' {
			if equalFoldASCII(word, "__file__") {
				return token.T_FILE
			}
			if equalFoldASCII(word, "__line__") {
				return token.T_LINE
			}
			return token.T_STRING
		}
		switch word[0] | 0x20 {
		case 'a':
			if equalFoldASCII(word, "abstract") {
				return token.T_ABSTRACT
			}
		case 'c':
			if equalFoldASCII(word, "callable") {
				return token.T_CALLABLE
			}
			if equalFoldASCII(word, "continue") {
				return token.T_CONTINUE
			}
		case 'e':
			if equalFoldASCII(word, "endwhile") {
				return token.T_ENDWHILE
			}
		case 'f':
			if equalFoldASCII(word, "function") {
				return token.T_FUNCTION
			}
		case 'r':
			if equalFoldASCII(word, "readonly") {
				if lex.versionAtLeast(8, 0) {
					return token.T_READONLY
				}
				return token.T_STRING
			}
		}
	case 9:
		if word[0] == '_' {
			if equalFoldASCII(word, "__class__") {
				return token.T_CLASS_C
			}
			if equalFoldASCII(word, "__trait__") {
				return token.T_TRAIT_C
			}
			return token.T_STRING
		}
		switch word[0] | 0x20 {
		case 'c':
			if equalFoldASCII(word, "cfunction") {
				return token.T_FUNCTION
			}
		case 'e':
			if equalFoldASCII(word, "endswitch") {
				return token.T_ENDSWITCH
			}
		case 'i':
			if equalFoldASCII(word, "interface") {
				return token.T_INTERFACE
			}
			if equalFoldASCII(word, "insteadof") {
				return token.T_INSTEADOF
			}
		case 'n':
			if equalFoldASCII(word, "namespace") {
				return token.T_NAMESPACE
			}
		case 'p':
			if equalFoldASCII(word, "protected") {
				if lex.consumeSetVisibility() {
					return token.T_PROTECTED_SET
				}
				return token.T_PROTECTED
			}
		}
	case 10:
		if word[0] == '_' {
			if equalFoldASCII(word, "__method__") {
				return token.T_METHOD_C
			}
			return token.T_STRING
		}
		switch word[0] | 0x20 {
		case 'e':
			if equalFoldASCII(word, "enddeclare") {
				return token.T_ENDDECLARE
			}
			if equalFoldASCII(word, "endforeach") {
				return token.T_ENDFOREACH
			}
		case 'i':
			if equalFoldASCII(word, "instanceof") {
				return token.T_INSTANCEOF
			}
			if equalFoldASCII(word, "implements") {
				return token.T_IMPLEMENTS
			}
		}
	case 12:
		if word[0] == '_' {
			if equalFoldASCII(word, "__function__") {
				return token.T_FUNC_C
			}
			return token.T_STRING
		}
		switch word[0] | 0x20 {
		case 'i':
			if equalFoldASCII(word, "include_once") {
				return token.T_INCLUDE_ONCE
			}
		case 'r':
			if equalFoldASCII(word, "require_once") {
				return token.T_REQUIRE_ONCE
			}
		}
	case 13:
		if word[0] == '_' && equalFoldASCII(word, "__namespace__") {
			return token.T_NS_C
		}
	case 15:
		if word[0] == '_' && equalFoldASCII(word, "__halt_compiler") {
			return token.T_HALT_COMPILER
		}
	}
	return token.T_STRING
}

// consumeSetVisibility folds a following "(set)" into this keyword on PHP 8.4
// and newer, where public(set), protected(set), and private(set) are one
// asymmetric-visibility token. Older profiles leave the parenthesis in the
// token stream, so A::public(set) stays a static call. PHP accepts no
// whitespace inside the modifier. Any other "(" stays in the token stream so
// the type grammar can see it. The caller has p at the last byte of the
// keyword and increments p once after return. The resulting token is not an
// identifier.
func (lex *Lexer) consumeSetVisibility() bool {
	if !lex.versionAtLeast(8, 4) {
		return false
	}
	end := lex.te
	if end+5 > lex.pe || lex.data[end] != '(' {
		return false
	}
	if !equalFoldASCII(lex.data[end+1:end+4], "set") || lex.data[end+4] != ')' {
		return false
	}
	lex.te = end + 5
	lex.p = lex.te - 1
	return true
}

// looksLikePropertyHookBlock reports whether the "{" just recognized opens a
// property hook block. Function and control-structure bodies that call get()
// or set() stay ordinary braces. te is one past the brace.
func (lex *Lexer) looksLikePropertyHookBlock() bool {
	i := lex.skipHookTrivia(lex.te)
	if i >= lex.pe {
		return false
	}
	// Quick reject: a hook block must begin with an attribute, "&", "final",
	// "get", or "set". Almost every ordinary block starts with "$", "public",
	// "private", "return", "if", etc.
	switch lex.data[i] {
	case '#', '&', 'f', 'F', 'g', 'G', 's', 'S':
	default:
		return false
	}
	for i < lex.pe && lex.data[i] == '#' {
		next := lex.skipHookAttribute(i)
		if next == i {
			break
		}
		i = lex.skipHookTrivia(next)
	}
	if start, end := lex.hookWordSpan(i); end-start == 5 && equalFoldASCII(lex.data[start:end], "final") {
		i = lex.skipHookTrivia(end)
	}
	if i < lex.pe && lex.data[i] == '&' {
		i = lex.skipHookTrivia(i + 1)
	}
	start, next := lex.hookWordSpan(i)
	if next-start != 3 {
		return false
	}
	word := lex.data[start:next]
	if !equalFoldASCII(word, "get") && !equalFoldASCII(word, "set") {
		return false
	}
	next = lex.skipHookTrivia(next)
	if next >= lex.pe || lex.data[next] != '(' {
		return true
	}
	after := lex.skipHookParens(next)
	if after < 0 {
		return false
	}
	after = lex.skipHookTrivia(after)
	return (after+1 < lex.pe && lex.data[after] == '=' && lex.data[after+1] == '>') ||
		(after < lex.pe && lex.data[after] == '{')
}

func (lex *Lexer) skipHookTrivia(i int) int {
	for i < lex.pe {
		switch lex.data[i] {
		case ' ', '\t', '\n', '\r', '\v', '\f':
			i++
		case '#':
			if i+1 < lex.pe && lex.data[i+1] == '[' {
				return i
			}
			i++
			for i < lex.pe && lex.data[i] != '\n' {
				i++
			}
		case '/':
			if i+1 >= lex.pe {
				return i
			}
			if lex.data[i+1] == '/' {
				i += 2
				for i < lex.pe && lex.data[i] != '\n' {
					i++
				}
				continue
			}
			if lex.data[i+1] == '*' {
				i += 2
				for i+1 < lex.pe && !(lex.data[i] == '*' && lex.data[i+1] == '/') {
					i++
				}
				if i+1 < lex.pe {
					i += 2
				}
				continue
			}
			return i
		default:
			return i
		}
	}
	return i
}

func (lex *Lexer) skipHookAttribute(i int) int {
	if i+1 >= lex.pe || lex.data[i] != '#' || lex.data[i+1] != '[' {
		return i
	}
	i += 2
	depth := 1
	for i < lex.pe && depth > 0 {
		switch lex.data[i] {
		case '\'', '"':
			i = lex.skipHookString(i)
		case '[':
			depth++
			i++
		case ']':
			depth--
			i++
		default:
			i++
		}
	}
	return i
}

func (lex *Lexer) skipHookString(i int) int {
	quote := lex.data[i]
	i++
	for i < lex.pe {
		if lex.data[i] == '\\' && i+1 < lex.pe {
			i += 2
			continue
		}
		if lex.data[i] == quote {
			return i + 1
		}
		i++
	}
	return i
}

func (lex *Lexer) skipHookParens(i int) int {
	if i >= lex.pe || lex.data[i] != '(' {
		return -1
	}
	i++
	depth := 1
	for i < lex.pe && depth > 0 {
		switch lex.data[i] {
		case '\'', '"':
			i = lex.skipHookString(i)
		case '(':
			depth++
			i++
		case ')':
			depth--
			i++
		default:
			i++
		}
	}
	if depth != 0 {
		return -1
	}
	return i
}

func (lex *Lexer) hookWordSpan(i int) (int, int) {
	if i >= lex.pe || !isHookIdentStart(lex.data[i]) {
		return i, i
	}
	start := i
	i++
	for i < lex.pe && isHookIdentPart(lex.data[i]) {
		i++
	}
	return start, i
}

func isHookIdentStart(c byte) bool {
	return c == '_' || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z')
}

func isHookIdentPart(c byte) bool {
	return isHookIdentStart(c) || (c >= '0' && c <= '9')
}

func equalFoldASCII(value []byte, word string) bool {
	if len(value) != len(word) {
		return false
	}
	for i := 0; i < len(value); i++ {
		c := value[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != word[i] {
			return false
		}
	}
	return true
}

var keywordsByLen = [16][]keyword{
	2: {
		{"as", token.T_AS, false, 0, 0},
		{"do", token.T_DO, false, 0, 0},
		{"fn", token.T_FN, true, 7, 4},
		{"if", token.T_IF, false, 0, 0},
		{"or", token.T_LOGICAL_OR, false, 0, 0},
	},
	3: {
		{"and", token.T_LOGICAL_AND, false, 0, 0},
		{"die", token.T_EXIT, false, 0, 0},
		{"for", token.T_FOR, false, 0, 0},
		{"new", token.T_NEW, false, 0, 0},
		{"try", token.T_TRY, false, 0, 0},
		{"use", token.T_USE, false, 0, 0},
		{"var", token.T_VAR, false, 0, 0},
		{"xor", token.T_LOGICAL_XOR, false, 0, 0},
	},
	4: {
		{"case", token.T_CASE, false, 0, 0},
		{"echo", token.T_ECHO, false, 0, 0},
		{"else", token.T_ELSE, false, 0, 0},
		{"enum", token.T_ENUM, true, 8, 0},
		{"exit", token.T_EXIT, false, 0, 0},
		{"eval", token.T_EVAL, false, 0, 0},
		{"goto", token.T_GOTO, false, 0, 0},
		{"list", token.T_LIST, false, 0, 0},
	},
	5: {
		{"array", token.T_ARRAY, false, 0, 0},
		{"break", token.T_BREAK, false, 0, 0},
		{"catch", token.T_CATCH, false, 0, 0},
		{"class", token.T_CLASS, false, 0, 0},
		{"clone", token.T_CLONE, false, 0, 0},
		{"const", token.T_CONST, false, 0, 0},
		{"empty", token.T_EMPTY, false, 0, 0},
		{"endif", token.T_ENDIF, false, 0, 0},
		{"final", token.T_FINAL, false, 0, 0},
		{"isset", token.T_ISSET, false, 0, 0},
		{"match", token.T_MATCH, true, 8, 0},
		{"print", token.T_PRINT, false, 0, 0},
		{"throw", token.T_THROW, false, 0, 0},
		{"trait", token.T_TRAIT, false, 0, 0},
		{"unset", token.T_UNSET, false, 0, 0},
		{"while", token.T_WHILE, false, 0, 0},
		{"yield", token.T_YIELD, false, 0, 0},
	},
	6: {
		{"elseif", token.T_ELSEIF, false, 0, 0},
		{"endfor", token.T_ENDFOR, false, 0, 0},
		{"public", token.T_PUBLIC, false, 0, 0},
		{"return", token.T_RETURN, false, 0, 0},
		{"static", token.T_STATIC, false, 0, 0},
		{"switch", token.T_SWITCH, false, 0, 0},
		{"global", token.T_GLOBAL, false, 0, 0},
	},
	7: {
		{"declare", token.T_DECLARE, false, 0, 0},
		{"default", token.T_DEFAULT, false, 0, 0},
		{"extends", token.T_EXTENDS, false, 0, 0},
		{"finally", token.T_FINALLY, false, 0, 0},
		{"foreach", token.T_FOREACH, false, 0, 0},
		{"include", token.T_INCLUDE, false, 0, 0},
		{"private", token.T_PRIVATE, false, 0, 0},
		{"require", token.T_REQUIRE, false, 0, 0},
		{"__dir__", token.T_DIR, false, 0, 0},
	},
	8: {
		{"abstract", token.T_ABSTRACT, false, 0, 0},
		{"callable", token.T_CALLABLE, false, 0, 0},
		{"continue", token.T_CONTINUE, false, 0, 0},
		{"endwhile", token.T_ENDWHILE, false, 0, 0},
		{"function", token.T_FUNCTION, false, 0, 0},
		{"readonly", token.T_READONLY, true, 8, 0},
		{"__file__", token.T_FILE, false, 0, 0},
		{"__line__", token.T_LINE, false, 0, 0},
	},
	9: {
		{"endswitch", token.T_ENDSWITCH, false, 0, 0},
		{"interface", token.T_INTERFACE, false, 0, 0},
		{"insteadof", token.T_INSTEADOF, false, 0, 0},
		{"namespace", token.T_NAMESPACE, false, 0, 0},
		{"protected", token.T_PROTECTED, false, 0, 0},
		{"cfunction", token.T_FUNCTION, false, 0, 0},
		{"__class__", token.T_CLASS_C, false, 0, 0},
		{"__trait__", token.T_TRAIT_C, false, 0, 0},
	},
	10: {
		{"enddeclare", token.T_ENDDECLARE, false, 0, 0},
		{"endforeach", token.T_ENDFOREACH, false, 0, 0},
		{"instanceof", token.T_INSTANCEOF, false, 0, 0},
		{"implements", token.T_IMPLEMENTS, false, 0, 0},
		{"__method__", token.T_METHOD_C, false, 0, 0},
	},
	12: {
		{"include_once", token.T_INCLUDE_ONCE, false, 0, 0},
		{"require_once", token.T_REQUIRE_ONCE, false, 0, 0},
		{"__function__", token.T_FUNC_C, false, 0, 0},
	},
	13: {
		{"__namespace__", token.T_NS_C, false, 0, 0},
	},
	15: {
		{"__halt_compiler", token.T_HALT_COMPILER, false, 0, 0},
	},
}
