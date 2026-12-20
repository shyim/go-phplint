package phplint

import (
	"bytes"
	"fmt"

	"github.com/shyim/go-phplint/internal/token"
)

type classScopeKind uint8

const (
	classScopeNone classScopeKind = iota
	classScopeClass
	classScopeTrait
	classScopeInterface
	classScopeEnum
)

type classFrame struct {
	depth int
	kind  classScopeKind
}

func prepareSource(source []byte, tokens []*token.Token, version Version, filename string) []Diagnostic {
	if len(tokens) == 0 {
		return nil
	}

	var diagnostics []Diagnostic

	braceDepth := 0
	var classesBuf [8]classFrame
	classes := classesBuf[:0]
	pendingClassKind := classScopeNone

	parenDepth := 0
	var paramDepthsBuf [8]int
	functionParamDepths := paramDepthsBuf[:0]
	pendingFunction := false

	// Skip markers preserve the exact per-pass skip semantics of the original
	// multi-pass checks without advancing the shared layout cursor.
	dynConstSkipUntil := -1
	hookSkipUntil := -1
	newDerefSkipUntil := -1
	pipeSkipUntil := -1
	voidCastSkipUntil := -1
	cloneSkipUntil := -1
	constAttrSkipUntil := -1

	checkNumSep := version < PHP74
	checkPHP83 := version < PHP83
	checkPHP84 := version < PHP84
	checkPHP85 := version < PHP85
	checkConstAttr := version >= PHP80 && version < PHP85

	n := len(tokens)
	for index := 0; index < n; index++ {
		current := tokens[index]
		id := current.ID

		switch id {
		case token.T_LNUMBER, token.T_DNUMBER:
			if checkNumSep && bytes.IndexByte(current.Value, '_') >= 0 {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					current,
					current,
					version,
					PHP74,
					"numeric literal separators",
				)
			}

		case token.T_CONST:
			if len(classes) > 0 && braceDepth == classes[len(classes)-1].depth {
				checkTypedClassConstant(tokens, index, version, filename, &diagnostics)
			}

		case token.T_NEW:
			if checkPHP83 && index+2 < n &&
				isReadonlyToken(tokens[index+1]) &&
				tokens[index+2].ID == token.T_CLASS {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					tokens[index+1],
					tokens[index+1],
					version,
					PHP83,
					"readonly anonymous classes",
				)
			}
			if checkPHP84 && index+3 < n && index > newDerefSkipUntil {
				if skip := checkUnparenthesizedNewDereference(tokens, index, version, filename, &diagnostics); skip >= 0 {
					newDerefSkipUntil = skip
				}
			}

		case token.T_PAAMAYIM_NEKUDOTAYIM:
			if checkPHP83 && index+2 < n && index > dynConstSkipUntil && tokens[index+1].ID == token.ID('{') {
				if closeIndex := matchingToken(tokens, index+1, token.ID('{'), token.ID('}')); closeIndex >= 0 {
					addFeatureDiagnostic(
						&diagnostics,
						filename,
						tokens[index+1],
						tokens[closeIndex],
						version,
						PHP83,
						"dynamic class constant fetch",
					)
					dynConstSkipUntil = closeIndex
				}
			}

		case token.T_PROPERTY_HOOKS:
			if index+1 < n && index > hookSkipUntil {
				inClassMember := len(classes) > 0 && braceDepth == classes[len(classes)-1].depth
				curClassKind := classScopeNone
				if inClassMember {
					curClassKind = classes[len(classes)-1].kind
				}
				inFunctionParam := len(functionParamDepths) > 0 && parenDepth >= functionParamDepths[len(functionParamDepths)-1]
				if skip := checkPropertyHook(tokens, index, inFunctionParam, inClassMember, curClassKind, version, filename, &diagnostics); skip >= 0 {
					hookSkipUntil = skip
				}
			}
			braceDepth++
			if pendingClassKind != classScopeNone {
				classes = append(classes, classFrame{depth: braceDepth, kind: pendingClassKind})
				pendingClassKind = classScopeNone
			}

		case token.T_PIPE:
			if checkPHP85 && index+1 < n && index > pipeSkipUntil {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					current,
					current,
					version,
					PHP85,
					"the pipe operator",
				)
			}

		case token.ID('|'):
			if checkPHP85 && index+1 < n && index > pipeSkipUntil &&
				tokens[index+1].ID == token.ID('>') &&
				tokenEnd(current) == tokenStart(tokens[index+1]) {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					current,
					tokens[index+1],
					version,
					PHP85,
					"the pipe operator",
				)
				pipeSkipUntil = index + 1
			}

		case token.T_VOID_CAST:
			if checkPHP85 && index > voidCastSkipUntil {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					current,
					current,
					version,
					PHP85,
					"void casts",
				)
			}

		case token.ID('('):
			if checkPHP85 && index > voidCastSkipUntil &&
				index+3 < n &&
				tokenIsWord(tokens[index+1], "void") &&
				tokens[index+2].ID == token.ID(')') &&
				canStartExpression(tokens[index+3]) {
				addFeatureDiagnostic(
					&diagnostics,
					filename,
					current,
					tokens[index+2],
					version,
					PHP85,
					"void casts",
				)
				voidCastSkipUntil = index + 2
			}
			parenDepth++
			if pendingFunction {
				functionParamDepths = append(functionParamDepths, parenDepth)
				pendingFunction = false
			}

		case token.ID(')'):
			if len(functionParamDepths) > 0 &&
				functionParamDepths[len(functionParamDepths)-1] == parenDepth {
				functionParamDepths = functionParamDepths[:len(functionParamDepths)-1]
			}
			if parenDepth > 0 {
				parenDepth--
			}

		case token.T_CLONE:
			if checkPHP85 && index+3 < n && index > cloneSkipUntil &&
				tokens[index+1].ID == token.ID('(') &&
				!isMethodNameUse(tokens, index) {
				if closeIndex := matchingToken(tokens, index+1, token.ID('('), token.ID(')')); closeIndex >= 0 &&
					hasTopLevelComma(tokens, index+2, closeIndex) {
					addFeatureDiagnostic(
						&diagnostics,
						filename,
						current,
						tokens[closeIndex],
						version,
						PHP85,
						"clone-with",
					)
					cloneSkipUntil = closeIndex
				}
			}

		case token.T_ATTRIBUTE:
			if checkConstAttr && index > constAttrSkipUntil {
				closeIndex := matchingAttributeEnd(tokens, index)
				if closeIndex >= 0 && closeIndex+1 < n &&
					tokens[closeIndex+1].ID == token.T_CONST &&
					!classMemberAfterSpan(tokens, index, closeIndex+1, braceDepth, classes, pendingClassKind) {
					addFeatureDiagnostic(
						&diagnostics,
						filename,
						current,
						tokens[closeIndex],
						version,
						PHP85,
						"attributes on constants",
					)
					constAttrSkipUntil = closeIndex
				}
			}

		case token.T_FINAL:
			if checkPHP85 && len(functionParamDepths) > 0 && parenDepth >= functionParamDepths[len(functionParamDepths)-1] {
				checkFinalPromotedProperty(tokens, index, version, filename, &diagnostics)
			}

		case token.T_CLASS:
			if index == 0 || tokens[index-1].ID != token.T_PAAMAYIM_NEKUDOTAYIM {
				pendingClassKind = classScopeClass
			}

		case token.T_TRAIT:
			pendingClassKind = classScopeTrait

		case token.T_INTERFACE:
			pendingClassKind = classScopeInterface

		case token.T_ENUM:
			pendingClassKind = classScopeEnum

		case token.T_FUNCTION, token.T_FN:
			pendingFunction = true

		case token.ID('{'):
			braceDepth++
			if pendingClassKind != classScopeNone {
				classes = append(classes, classFrame{depth: braceDepth, kind: pendingClassKind})
				pendingClassKind = classScopeNone
			}

		case token.ID('}'):
			if len(classes) > 0 && classes[len(classes)-1].depth == braceDepth {
				classes = classes[:len(classes)-1]
			}
			if braceDepth > 0 {
				braceDepth--
			}
		}
	}

	return diagnostics
}

func classMemberAfterSpan(
	tokens []*token.Token,
	start, target int,
	braceDepth int,
	classes []classFrame,
	pendingClassKind classScopeKind,
) bool {
	// Fast path: attributes rarely contain braces or class keywords.
	hasScopeToken := false
	for i := start; i < target; i++ {
		switch tokens[i].ID {
		case token.ID('{'), token.T_PROPERTY_HOOKS, token.ID('}'),
			token.T_CLASS, token.T_TRAIT, token.T_INTERFACE, token.T_ENUM:
			hasScopeToken = true
		}
		if hasScopeToken {
			break
		}
	}
	if !hasScopeToken {
		return len(classes) > 0 && braceDepth == classes[len(classes)-1].depth
	}

	var localBuf [8]classFrame
	localClasses := append(localBuf[:0], classes...)
	for i := start; i < target; i++ {
		switch tokens[i].ID {
		case token.T_CLASS:
			if i == 0 || tokens[i-1].ID != token.T_PAAMAYIM_NEKUDOTAYIM {
				pendingClassKind = classScopeClass
			}
		case token.T_TRAIT:
			pendingClassKind = classScopeTrait
		case token.T_INTERFACE:
			pendingClassKind = classScopeInterface
		case token.T_ENUM:
			pendingClassKind = classScopeEnum
		case token.ID('{'), token.T_PROPERTY_HOOKS:
			braceDepth++
			if pendingClassKind != classScopeNone {
				localClasses = append(localClasses, classFrame{depth: braceDepth, kind: pendingClassKind})
				pendingClassKind = classScopeNone
			}
		case token.ID('}'):
			if len(localClasses) > 0 && localClasses[len(localClasses)-1].depth == braceDepth {
				localClasses = localClasses[:len(localClasses)-1]
			}
			if braceDepth > 0 {
				braceDepth--
			}
		}
	}
	return len(localClasses) > 0 && braceDepth == localClasses[len(localClasses)-1].depth
}

func checkTypedClassConstant(
	tokens []*token.Token,
	index int,
	version Version,
	filename string,
	diagnostics *[]Diagnostic,
) {
	equal := findBefore3(tokens, index+1, token.ID('='), token.ID(';'), token.ID('{'), token.ID('}'))
	if equal < index+2 {
		return
	}

	name := equal - 1
	if !isIdentifierToken(tokens[name]) {
		return
	}

	typeStart := index + 1
	if typeStart == name {
		return
	}

	if version >= PHP83 {
		validateTypedClassConstantDeclaration(
			tokens,
			typeStart,
			name,
			equal,
			filename,
			diagnostics,
		)
	}
	addFeatureDiagnostic(
		diagnostics,
		filename,
		tokens[typeStart],
		tokens[name-1],
		version,
		PHP83,
		"typed class constants",
	)
}

type constTypeMask uint16

const (
	constTypeMixed constTypeMask = 1 << iota
	constTypeInt
	constTypeFloat
	constTypeString
	constTypeTrue
	constTypeFalse
	constTypeBool
	constTypeNull
	constTypeArray
	constTypeIterable
)

func validateTypedClassConstantDeclaration(
	tokens []*token.Token,
	typeStart, name, firstEqual int,
	filename string,
	diagnostics *[]Diagnostic,
) {
	var mask constTypeMask
	nullable := false
	for index := typeStart; index < name; index++ {
		val := tokens[index].Value
		if len(val) == 1 {
			if val[0] == '?' {
				nullable = true
			}
			continue
		}
		switch len(val) {
		case 3:
			if equalFoldASCIIBytes(val, "int") {
				mask |= constTypeInt
			}
		case 4:
			switch val[0] | 0x20 {
			case 'b':
				if equalFoldASCIIBytes(val, "bool") {
					mask |= constTypeBool
				}
			case 'n':
				if equalFoldASCIIBytes(val, "null") {
					mask |= constTypeNull
				}
			case 't':
				if equalFoldASCIIBytes(val, "true") {
					mask |= constTypeTrue
				}
			case 'v':
				if equalFoldASCIIBytes(val, "void") {
					addSourceDiagnostic(
						diagnostics,
						filename,
						tokens[index],
						tokens[index],
						"class constants cannot have type void",
					)
				}
			}
		case 5:
			switch val[0] | 0x20 {
			case 'a':
				if equalFoldASCIIBytes(val, "array") {
					mask |= constTypeArray
				}
			case 'f':
				if equalFoldASCIIBytes(val, "float") {
					mask |= constTypeFloat
				} else if equalFoldASCIIBytes(val, "false") {
					mask |= constTypeFalse
				}
			case 'm':
				if equalFoldASCIIBytes(val, "mixed") {
					mask |= constTypeMixed
				}
			case 'n':
				if equalFoldASCIIBytes(val, "never") {
					addSourceDiagnostic(
						diagnostics,
						filename,
						tokens[index],
						tokens[index],
						"class constants cannot have type never",
					)
				}
			}
		case 6:
			if equalFoldASCIIBytes(val, "string") {
				mask |= constTypeString
			}
		case 8:
			if equalFoldASCIIBytes(val, "iterable") {
				mask |= constTypeIterable
			} else if equalFoldASCIIBytes(val, "callable") {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[index],
					"class constants cannot have type callable",
				)
			}
		}
	}
	if nullable {
		mask |= constTypeNull
	}

	equal := firstEqual
	for equal >= 0 && equal < len(tokens) {
		end, separator := constantValueEnd(tokens, equal+1)
		if end > equal+1 {
			kind, known := constantLiteralKind(tokens, equal+1, end)
			if known && !constantLiteralMatchesType(kind, mask) {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[equal+1],
					tokens[end-1],
					fmt.Sprintf("value of type %s is not compatible with the class constant type", kind),
				)
			}
		}
		if separator < 0 || tokens[separator].ID == token.ID(';') {
			return
		}

		equal = findTopLevelToken(tokens, separator+1, token.ID('='), token.ID(';'))
	}
}

func constantValueEnd(tokens []*token.Token, start int) (int, int) {
	paren, square, curly := 0, 0, 0
	for index := start; index < len(tokens); index++ {
		switch tokens[index].ID {
		case token.ID('('):
			paren++
		case token.ID(')'):
			if paren > 0 {
				paren--
			}
		case token.ID('['):
			square++
		case token.ID(']'):
			if square > 0 {
				square--
			}
		case token.ID('{'):
			curly++
		case token.ID('}'):
			if curly == 0 {
				return index, index
			}
			curly--
		case token.ID(','), token.ID(';'):
			if paren == 0 && square == 0 && curly == 0 {
				return index, index
			}
		}
	}
	return len(tokens), -1
}

func findTopLevelToken(tokens []*token.Token, start int, wanted, stop token.ID) int {
	paren, square, curly := 0, 0, 0
	for index := start; index < len(tokens); index++ {
		switch tokens[index].ID {
		case token.ID('('):
			paren++
		case token.ID(')'):
			if paren > 0 {
				paren--
			}
		case token.ID('['):
			square++
		case token.ID(']'):
			if square > 0 {
				square--
			}
		case token.ID('{'):
			curly++
		case token.ID('}'):
			if curly > 0 {
				curly--
			}
		default:
			if paren == 0 && square == 0 && curly == 0 {
				if tokens[index].ID == wanted {
					return index
				}
				if tokens[index].ID == stop {
					return -1
				}
			}
		}
	}
	return -1
}

func constantLiteralKind(tokens []*token.Token, start, end int) (string, bool) {
	for start < end && (tokens[start].ID == token.ID('+') || tokens[start].ID == token.ID('-')) {
		start++
	}
	if start >= end {
		return "", false
	}

	switch tokens[start].ID {
	case token.T_LNUMBER:
		return "int", true
	case token.T_DNUMBER:
		return "float", true
	case token.T_CONSTANT_ENCAPSED_STRING:
		return "string", true
	case token.T_ARRAY, token.ID('['):
		return "array", true
	}

	val := tokens[start].Value
	switch len(val) {
	case 4:
		if equalFoldASCIIBytes(val, "true") {
			return "true", true
		}
		if equalFoldASCIIBytes(val, "null") {
			return "null", true
		}
	case 5:
		if equalFoldASCIIBytes(val, "false") {
			return "false", true
		}
	}
	return "", false
}

func constantLiteralMatchesType(kind string, mask constTypeMask) bool {
	if mask&constTypeMixed != 0 {
		return true
	}
	switch kind {
	case "int":
		return mask&(constTypeInt|constTypeFloat) != 0
	case "float":
		return mask&constTypeFloat != 0
	case "string":
		return mask&constTypeString != 0
	case "true":
		return mask&(constTypeTrue|constTypeBool) != 0
	case "false":
		return mask&(constTypeFalse|constTypeBool) != 0
	case "null":
		return mask&constTypeNull != 0
	case "array":
		return mask&(constTypeArray|constTypeIterable) != 0
	default:
		return true
	}
}

func checkPropertyHook(
	tokens []*token.Token,
	index int,
	inFunctionParam, inClassMember bool,
	curClassKind classScopeKind,
	version Version,
	filename string,
	diagnostics *[]Diagnostic,
) int {
	if propertyHookNameIndex(tokens, index+1, len(tokens)) < 0 {
		return -1
	}
	var declarationStart int
	switch {
	case inFunctionParam:
		declarationStart = parameterStart(tokens, index)
	case inClassMember:
		if !looksLikePropertyDeclaration(tokens, index) {
			return -1
		}
		declarationStart = classMemberStart(tokens, index)
	default:
		return -1
	}

	closeIndex := matchingHookBlock(tokens, index)
	if closeIndex < 0 {
		return -1
	}

	if version >= PHP84 {
		validatePropertyHookBlock(
			tokens,
			curClassKind == classScopeInterface,
			declarationStart,
			index,
			closeIndex,
			filename,
			diagnostics,
		)
	}
	addFeatureDiagnostic(
		diagnostics,
		filename,
		tokens[index],
		tokens[closeIndex],
		version,
		PHP84,
		"property hooks",
	)
	return closeIndex
}

func validatePropertyHookBlock(
	tokens []*token.Token,
	isInterface bool,
	declarationStart, openIndex, closeIndex int,
	filename string,
	diagnostics *[]Diagnostic,
) {
	hasAbstract := false
	nesting := 0
	for index := declarationStart; index < openIndex; index++ {
		switch tokens[index].ID {
		case token.T_ATTRIBUTE, token.ID('('), token.ID('['):
			nesting++
			continue
		case token.ID(')'), token.ID(']'):
			nesting--
			continue
		}
		if nesting > 0 {
			continue
		}
		switch tokens[index].ID {
		case token.T_STATIC:
			addSourceDiagnostic(
				diagnostics,
				filename,
				tokens[index],
				tokens[index],
				"hooked properties cannot be static",
			)
		case token.T_READONLY:
			addSourceDiagnostic(
				diagnostics,
				filename,
				tokens[index],
				tokens[index],
				"hooked properties cannot be readonly",
			)
		case token.T_ABSTRACT:
			hasAbstract = true
		case token.ID(','):
			addSourceDiagnostic(
				diagnostics,
				filename,
				tokens[index],
				tokens[index],
				"hooked properties cannot be declared in a property list",
			)
		}
	}

	sawAbstractHook := false
	defer func() {
		if hasAbstract && !sawAbstractHook {
			addSourceDiagnostic(
				diagnostics,
				filename,
				tokens[openIndex],
				tokens[openIndex],
				"abstract property must specify at least one abstract hook",
			)
		}
	}()

	seenGet, seenSet := false, false
	for index := openIndex + 1; index < closeIndex; {
		for index < closeIndex && tokens[index].ID == token.T_ATTRIBUTE {
			attributeEnd := matchingAttributeEnd(tokens, index)
			if attributeEnd < 0 || attributeEnd >= closeIndex {
				return
			}
			index = attributeEnd + 1
		}
		hookFinal := false
		if index < closeIndex && tokens[index].ID == token.T_FINAL {
			hookFinal = true
			index++
		}
		if index < closeIndex && isAmpersand(tokens[index].ID) {
			index++
		}
		if index >= closeIndex {
			return
		}

		nameToken := tokens[index]
		isGet := equalFoldASCIIBytes(nameToken.Value, "get")
		isSet := !isGet && equalFoldASCIIBytes(nameToken.Value, "set")
		if !isGet && !isSet {
			addSourceDiagnostic(
				diagnostics,
				filename,
				nameToken,
				nameToken,
				fmt.Sprintf("unknown property hook %q; expected get or set", asciiLowerString(nameToken.Value)),
			)
			index = skipHook(tokens, index+1, closeIndex)
			continue
		}

		if isGet {
			if seenGet {
				addSourceDiagnostic(
					diagnostics,
					filename,
					nameToken,
					nameToken,
					`cannot redeclare property hook "get"`,
				)
			}
			seenGet = true
		} else {
			if seenSet {
				addSourceDiagnostic(
					diagnostics,
					filename,
					nameToken,
					nameToken,
					`cannot redeclare property hook "set"`,
				)
			}
			seenSet = true
		}
		index++

		if index < closeIndex && tokens[index].ID == token.ID('(') {
			parameterEnd := matchingToken(tokens, index, token.ID('('), token.ID(')'))
			if parameterEnd < 0 || parameterEnd >= closeIndex {
				return
			}
			if isGet {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[parameterEnd],
					"get hooks must not have a parameter list",
				)
			} else if !validSetHookParameter(tokens, index+1, parameterEnd) {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[parameterEnd],
					"set hooks must declare exactly one non-reference, non-variadic parameter without a default",
				)
			}
			index = parameterEnd + 1
		}
		if index >= closeIndex {
			return
		}

		switch tokens[index].ID {
		case token.T_DOUBLE_ARROW:
			if isInterface {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[index],
					"abstract property hook cannot have a body",
				)
			}
			semicolon := findHookTerminator(tokens, index+1, closeIndex)
			if semicolon < 0 {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[index],
					"expression property hooks must end with a semicolon",
				)
				return
			}
			index = semicolon + 1
		case token.ID('{'):
			if isInterface {
				addSourceDiagnostic(
					diagnostics,
					filename,
					tokens[index],
					tokens[index],
					"abstract property hook cannot have a body",
				)
			}
			bodyEnd := matchingToken(tokens, index, token.ID('{'), token.ID('}'))
			if bodyEnd < 0 || bodyEnd > closeIndex {
				return
			}
			index = bodyEnd + 1
		case token.ID(';'):
			if hookFinal && (hasAbstract || isInterface) {
				addSourceDiagnostic(
					diagnostics,
					filename,
					nameToken,
					tokens[index],
					"property hook cannot be both abstract and final",
				)
			} else {
				sawAbstractHook = true
				if !hasAbstract && !isInterface {
					addSourceDiagnostic(
						diagnostics,
						filename,
						nameToken,
						tokens[index],
						"non-abstract property hooks must have a body",
					)
				}
			}
			index++
		default:
			addSourceDiagnostic(
				diagnostics,
				filename,
				tokens[index],
				tokens[index],
				"property hook must have a block, expression body, or semicolon",
			)
			index = skipHook(tokens, index+1, closeIndex)
		}
	}
}

func propertyHookNameIndex(tokens []*token.Token, start, end int) int {
	index := start
	for index < end && tokens[index].ID == token.T_ATTRIBUTE {
		attributeEnd := matchingAttributeEnd(tokens, index)
		if attributeEnd < 0 {
			return -1
		}
		index = attributeEnd + 1
	}
	if index < end && tokens[index].ID == token.T_FINAL {
		index++
	}
	if index < end && isAmpersand(tokens[index].ID) {
		index++
	}
	if index < end && (tokenIsWord(tokens[index], "get") || tokenIsWord(tokens[index], "set")) {
		return index
	}
	return -1
}

func looksLikePropertyDeclaration(tokens []*token.Token, openIndex int) bool {
	start := classMemberStart(tokens, openIndex)
	hasVariable := false
	for index := start; index < openIndex; index++ {
		switch tokens[index].ID {
		case token.T_FUNCTION, token.T_CONST:
			return false
		case token.T_VARIABLE:
			hasVariable = true
		}
	}
	return hasVariable
}

func validSetHookParameter(tokens []*token.Token, start, end int) bool {
	if start >= end {
		return false
	}
	variables := 0
	for index := start; index < end; index++ {
		switch tokens[index].ID {
		case token.T_VARIABLE:
			variables++
		case token.T_ELLIPSIS, token.ID('='):
			return false
		}
		if isAmpersand(tokens[index].ID) && index+1 < end && tokens[index+1].ID == token.T_VARIABLE {
			return false
		}
	}
	return variables == 1
}

// isMethodNameUse reports whether the keyword token at index is used as a
// method name rather than as an operator. Keywords such as "new" and "clone"
// are only semi-reserved: after "function" or "::" they name a method. After
// "->" and "?->" the lexer already emits them as plain identifiers.
func isMethodNameUse(tokens []*token.Token, index int) bool {
	return index > 0 && (tokens[index-1].ID == token.T_FUNCTION ||
		tokens[index-1].ID == token.T_PAAMAYIM_NEKUDOTAYIM)
}

func isAmpersand(id token.ID) bool {
	return id == token.ID('&') ||
		id == token.T_AMPERSAND_FOLLOWED_BY_VAR_OR_VARARG ||
		id == token.T_AMPERSAND_NOT_FOLLOWED_BY_VAR_OR_VARARG
}

func classMemberStart(tokens []*token.Token, index int) int {
	for cursor := index - 1; cursor >= 0; cursor-- {
		switch tokens[cursor].ID {
		case token.ID(';'), token.ID('{'), token.ID('}'):
			return cursor + 1
		}
	}
	return 0
}

// parameterStart returns the index of the first token of the parameter that
// contains index: the token after the enclosing "(" or the preceding
// top-level ",".
func parameterStart(tokens []*token.Token, index int) int {
	depth := 0
	for cursor := index - 1; cursor >= 0; cursor-- {
		switch tokens[cursor].ID {
		case token.ID(')'), token.ID(']'):
			depth++
		case token.ID('['), token.T_ATTRIBUTE:
			depth--
		case token.ID('('):
			if depth == 0 {
				return cursor + 1
			}
			depth--
		case token.ID(','):
			if depth == 0 {
				return cursor + 1
			}
		}
	}
	return 0
}

func skipHook(tokens []*token.Token, start, end int) int {
	for index := start; index < end; index++ {
		switch tokens[index].ID {
		case token.ID(';'):
			return index + 1
		case token.ID('{'):
			closeIndex := matchingToken(tokens, index, token.ID('{'), token.ID('}'))
			if closeIndex >= 0 {
				return closeIndex + 1
			}
		}
	}
	return end
}

func findHookTerminator(tokens []*token.Token, start, end int) int {
	paren, square, curly := 0, 0, 0
	for index := start; index < end; index++ {
		switch tokens[index].ID {
		case token.ID('('):
			paren++
		case token.ID(')'):
			paren--
		case token.ID('['):
			square++
		case token.ID(']'):
			square--
		case token.ID('{'), token.T_CURLY_OPEN, token.T_DOLLAR_OPEN_CURLY_BRACES:
			curly++
		case token.ID('}'):
			curly--
		case token.ID(';'):
			if paren == 0 && square == 0 && curly == 0 {
				return index
			}
		}
	}
	return -1
}

func addSourceDiagnostic(
	diagnostics *[]Diagnostic,
	filename string,
	startToken, endToken *token.Token,
	message string,
) {
	start, _ := positionFromInternal(startToken.Position)
	_, end := positionFromInternal(endToken.Position)
	*diagnostics = append(*diagnostics, Diagnostic{
		Filename: filename,
		Message:  message,
		Phase:    PhaseCompile,
		Start:    start,
		End:      end,
	})
}

func checkUnparenthesizedNewDereference(
	tokens []*token.Token,
	index int,
	version Version,
	filename string,
	diagnostics *[]Diagnostic,
) int {
	if isMethodNameUse(tokens, index) {
		return -1
	}

	openIndex := -1
	for cursor := index + 1; cursor < len(tokens); cursor++ {
		switch tokens[cursor].ID {
		case token.ID('('):
			openIndex = cursor
		case token.ID(';'), token.ID('{'), token.ID('}'):
			openIndex = -1
		}
		if openIndex >= 0 || tokens[cursor].ID == token.ID(';') {
			break
		}
	}
	if openIndex < 0 {
		return -1
	}

	closeIndex := matchingToken(tokens, openIndex, token.ID('('), token.ID(')'))
	if closeIndex < 0 || closeIndex+1 >= len(tokens) {
		return -1
	}

	next := tokens[closeIndex+1].ID
	if next != token.T_OBJECT_OPERATOR &&
		next != token.T_NULLSAFE_OBJECT_OPERATOR &&
		next != token.T_PAAMAYIM_NEKUDOTAYIM &&
		next != token.ID('[') {
		return -1
	}

	addFeatureDiagnostic(
		diagnostics,
		filename,
		tokens[index],
		tokens[closeIndex],
		version,
		PHP84,
		"unparenthesized new-expression dereferencing",
	)
	return closeIndex
}

func checkFinalPromotedProperty(
	tokens []*token.Token,
	index int,
	version Version,
	filename string,
	diagnostics *[]Diagnostic,
) {
	end := findBefore2(tokens, index+1, token.T_VARIABLE, token.ID(','), token.ID(')'))
	if end < 0 || tokens[end].ID != token.T_VARIABLE {
		return
	}

	hasVisibility := false
	for cursor := index + 1; cursor < end; cursor++ {
		if isVisibility(tokens[cursor].ID) {
			hasVisibility = true
			break
		}
	}
	if !hasVisibility {
		return
	}

	addFeatureDiagnostic(
		diagnostics,
		filename,
		tokens[index],
		tokens[index],
		version,
		PHP85,
		"final promoted properties",
	)
}

func addFeatureDiagnostic(
	diagnostics *[]Diagnostic,
	filename string,
	startToken, endToken *token.Token,
	actual, introduced Version,
	feature string,
) {
	if actual >= introduced {
		return
	}

	start, _ := positionFromInternal(startToken.Position)
	_, end := positionFromInternal(endToken.Position)
	*diagnostics = append(*diagnostics, Diagnostic{
		Filename: filename,
		Message:  feature + " require PHP " + introduced.String(),
		Phase:    PhaseCompile,
		Start:    start,
		End:      end,
	})
}

func findBefore2(tokens []*token.Token, start int, wanted, stop1, stop2 token.ID) int {
	for index := start; index < len(tokens); index++ {
		id := tokens[index].ID
		if id == stop1 || id == stop2 {
			return -1
		}
		if id == wanted {
			return index
		}
	}
	return -1
}

func findBefore3(tokens []*token.Token, start int, wanted, stop1, stop2, stop3 token.ID) int {
	for index := start; index < len(tokens); index++ {
		id := tokens[index].ID
		if id == stop1 || id == stop2 || id == stop3 {
			return -1
		}
		if id == wanted {
			return index
		}
	}
	return -1
}

func matchingHookBlock(tokens []*token.Token, start int) int {
	depth := 0
	for index := start; index < len(tokens); index++ {
		switch tokens[index].ID {
		case token.ID('{'), token.T_PROPERTY_HOOKS, token.T_CURLY_OPEN, token.T_DOLLAR_OPEN_CURLY_BRACES:
			depth++
		case token.ID('}'):
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func matchingToken(tokens []*token.Token, start int, open, close token.ID) int {
	depth := 0
	for index := start; index < len(tokens); index++ {
		id := tokens[index].ID
		if id == open || (open == token.ID('{') && isInterpolatedCurly(id)) {
			depth++
			continue
		}
		if id == close {
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func isInterpolatedCurly(id token.ID) bool {
	return id == token.T_CURLY_OPEN || id == token.T_DOLLAR_OPEN_CURLY_BRACES
}

func matchingAttributeEnd(tokens []*token.Token, start int) int {
	depth := 1
	for index := start + 1; index < len(tokens); index++ {
		switch tokens[index].ID {
		case token.ID('['):
			depth++
		case token.ID(']'):
			depth--
			if depth == 0 {
				return index
			}
		}
	}
	return -1
}

func hasTopLevelComma(tokens []*token.Token, start, end int) bool {
	paren, square, curly := 0, 0, 0
	for index := start; index < end; index++ {
		switch tokens[index].ID {
		case token.ID('('):
			paren++
		case token.ID(')'):
			paren--
		case token.ID('['):
			square++
		case token.ID(']'):
			square--
		case token.ID('{'):
			curly++
		case token.ID('}'):
			curly--
		case token.ID(','):
			if paren == 0 && square == 0 && curly == 0 {
				return true
			}
		}
	}
	return false
}

func tokenStart(current *token.Token) int {
	if current == nil || current.Position == nil {
		return 0
	}
	return current.Position.StartPos
}

func tokenEnd(current *token.Token) int {
	if current == nil || current.Position == nil {
		return 0
	}
	return current.Position.EndPos
}

func tokenIsWord(current *token.Token, word string) bool {
	return current != nil && equalFoldASCIIBytes(current.Value, word)
}

// equalFoldASCIIBytes reports whether b matches lowercased ASCII word
// case-insensitively without allocating.
func equalFoldASCIIBytes(b []byte, lower string) bool {
	if len(b) != len(lower) {
		return false
	}
	for i := 0; i < len(b); i++ {
		c := b[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

func asciiLowerString(b []byte) string {
	buf := make([]byte, len(b))
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		buf[i] = c
	}
	return string(buf)
}

func isIdentifierToken(current *token.Token) bool {
	if current == nil {
		return false
	}
	switch current.ID {
	case token.T_STRING,
		token.T_NAME_FULLY_QUALIFIED,
		token.T_NAME_QUALIFIED,
		token.T_NAME_RELATIVE:
		return true
	default:
		return current.ID >= token.T_INCLUDE && current.ID <= token.T_ENUM &&
			len(current.Value) > 0
	}
}

func isVisibility(id token.ID) bool {
	return id == token.T_PUBLIC || id == token.T_PROTECTED || id == token.T_PRIVATE ||
		id == token.T_PUBLIC_SET || id == token.T_PROTECTED_SET || id == token.T_PRIVATE_SET
}

// isReadonlyToken reports whether the token is the `readonly` keyword. The
// unified lexer emits it as a plain identifier on PHP 7 profiles, where it
// is not yet reserved.
func isReadonlyToken(current *token.Token) bool {
	if current == nil {
		return false
	}
	return current.ID == token.T_READONLY ||
		(current.ID == token.T_STRING && tokenIsWord(current, "readonly"))
}

func canStartExpression(current *token.Token) bool {
	if current == nil {
		return false
	}
	switch current.ID {
	case token.T_VARIABLE,
		token.T_LNUMBER,
		token.T_DNUMBER,
		token.T_CONSTANT_ENCAPSED_STRING,
		token.T_STRING,
		token.T_NAME_FULLY_QUALIFIED,
		token.T_NAME_QUALIFIED,
		token.T_NAME_RELATIVE,
		token.T_NEW,
		token.T_CLONE,
		token.T_FUNCTION,
		token.T_FN,
		token.ID('('),
		token.ID('['):
		return true
	default:
		return false
	}
}
