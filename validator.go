package phplint

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"sync"

	"github.com/shyim/go-phplint/internal/ast"
	"github.com/shyim/go-phplint/internal/token"
	"github.com/shyim/go-phplint/internal/visitor/traverser"
)

type modifierFlags uint16

const (
	modPublic modifierFlags = 1 << iota
	modProtected
	modPrivate
	modPublicSet
	modProtectedSet
	modPrivateSet
	modStatic
	modAbstract
	modFinal
	modReadonly
	modVar
)

const (
	modPlainVisMask = modPublic | modProtected | modPrivate
	modSetVisMask   = modPublicSet | modProtectedSet | modPrivateSet
)

type classAlias struct {
	alias  []byte
	prefix []byte
	target []byte
}

type compileValidator struct {
	filename         string
	source           []byte
	version          Version
	currentNamespace []byte
	aliasBuf         [16]classAlias
	aliases          []classAlias
	classBuf         [8]linkedClass
	classList        []linkedClass
	memberBuf        [32]classMember
	memberList       []classMember
	classIndex       map[string]int
	classIndexed     int
	stackBuf         [32]ast.Vertex
	stack            []ast.Vertex
	diagnostics      []Diagnostic
}

type validatorRunner struct {
	validator compileValidator
	traverser *traverser.Traverser
}

var validatorRunnerPool = sync.Pool{
	New: func() any {
		r := &validatorRunner{}
		r.traverser = traverser.NewNodeTraverser(&r.validator, &r.validator)
		return r
	},
}

func (v *compileValidator) run(tr *traverser.Traverser, root ast.Vertex, source []byte, filename string, version Version) []Diagnostic {
	v.filename = filename
	v.source = source
	v.version = version
	v.currentNamespace = nil
	if v.aliases == nil {
		v.aliases = v.aliasBuf[:0]
	} else {
		v.aliases = v.aliases[:0]
	}
	if v.classList == nil {
		v.classList = v.classBuf[:0]
	} else {
		v.classList = v.classList[:0]
	}
	if v.memberList == nil {
		v.memberList = v.memberBuf[:0]
	} else {
		v.memberList = v.memberList[:0]
	}
	v.classIndexed = 0
	if v.stack == nil {
		v.stack = v.stackBuf[:0]
	} else {
		v.stack = v.stack[:0]
	}
	v.diagnostics = nil

	tr.Traverse(root)
	diags := v.diagnostics
	v.clearRefs()
	return diags
}

func (v *compileValidator) clearRefs() {
	v.filename = ""
	v.source = nil
	v.currentNamespace = nil
	if len(v.aliases) > 0 {
		clear(v.aliases)
		v.aliases = v.aliases[:0]
	}
	if cap(v.aliases) > 64 {
		v.aliases = v.aliasBuf[:0]
	}
	if len(v.classList) > 0 {
		clear(v.classList)
		v.classList = v.classList[:0]
	}
	if cap(v.classList) > 256 {
		v.classList = v.classBuf[:0]
	}
	if len(v.memberList) > 0 {
		clear(v.memberList)
		v.memberList = v.memberList[:0]
	}
	if cap(v.memberList) > 1024 {
		v.memberList = v.memberBuf[:0]
	}
	if len(v.classIndex) > 0 {
		clear(v.classIndex)
	}
	v.classIndexed = 0
	if len(v.stack) > 0 {
		clear(v.stack)
		v.stack = v.stack[:0]
	}
	v.diagnostics = nil
}

func validate(root ast.Vertex, source []byte, filename string, version Version) []Diagnostic {
	runner := validatorRunnerPool.Get().(*validatorRunner)
	diags := runner.validator.run(runner.traverser, root, source, filename, version)
	validatorRunnerPool.Put(runner)
	return diags
}

func (v *compileValidator) EnterNode(node ast.Vertex) bool {
	switch current := node.(type) {
	// Leaf / childless-for-validation nodes: skip pushing onto stack and LeaveNode.
	case *ast.Identifier,
		*ast.Name,
		*ast.NameFullyQualified,
		*ast.NameRelative,
		*ast.NamePart,
		*ast.ScalarString,
		*ast.ScalarDnumber,
		*ast.ScalarMagicConstant,
		*ast.ScalarEncapsedStringPart,
		*ast.StmtNop,
		*ast.StmtInlineHtml,
		*ast.ExprConstFetch,
		*ast.Nullable,
		*ast.Union,
		*ast.Intersection:
		return false
	case *ast.ExprVariable:
		if _, simple := current.Name.(*ast.Identifier); simple {
			return false
		}
	case *ast.ScalarLnumber:
		v.validateNumberLiteral(current)
		return false

	case *ast.Root:
		v.validateRoot(current)
	case *ast.StmtNamespace:
		v.enterNamespace(current)
		v.validateDeclarationList(current.Stmts)
	case *ast.StmtUseList:
		v.addUseList(current)
		return false
	case *ast.StmtGroupUseList:
		v.addGroupUseList(current)
		return false
	case *ast.StmtClass:
		v.validateClass(current)
		if current.Name == nil {
			v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
			v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNew)
		}
	case *ast.StmtInterface:
		v.validateClassStatements("interface", false, current.Stmts)
		v.bindClass(current, current.Name, "interface", nil, current.Stmts, 0, len(current.Extends) > 0)
	case *ast.StmtTrait:
		v.validateClassStatements("trait", false, current.Stmts)
		v.bindClass(current, current.Name, "trait", nil, current.Stmts, 0, false)
	case *ast.StmtEnum:
		v.requireVersion(current, PHP81, "enums")
		v.validateClassStatements("enum", false, current.Stmts)
	case *ast.StmtClassMethod:
		v.validateMethod(current)
	case *ast.StmtFunction:
		v.validateFunction(current)
	case *ast.ExprClosure:
		v.validateClosure(current)
	case *ast.ExprArrowFunction:
		v.validateArrowFunction(current)
	case *ast.ExprMatch:
		v.requireVersion(current, PHP80, "match expressions")
	case *ast.ExprNullsafeMethodCall:
		v.requireVersion(current, PHP80, "the nullsafe operator")
		v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNullsafe)
	case *ast.ExprNullsafePropertyFetch:
		v.requireVersion(current, PHP80, "the nullsafe operator")
	case *ast.ExprThrow:
		v.requireVersion(current, PHP80, "throw expressions")
	case *ast.Argument:
		v.validateArgument(current)
	case *ast.ExprAssignCoalesce:
		v.requireVersion(current, PHP74, "null coalescing assignment")
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssign:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignReference:
		// `$x = &OBJ->prop` and `OBJ->prop =& $x` both bind a reference
		// to the fetched property.
		v.validateWriteTarget(current.Var)
		v.validateWriteTarget(current.Expr)
	case *ast.ExprAssignPlus:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignMinus:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignMul:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignDiv:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignMod:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignPow:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignConcat:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignBitwiseAnd:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignBitwiseOr:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignBitwiseXor:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignShiftLeft:
		v.validateWriteTarget(current.Var)
	case *ast.ExprAssignShiftRight:
		v.validateWriteTarget(current.Var)
	case *ast.ExprPostInc:
		v.validateWriteTarget(current.Var)
	case *ast.ExprPreInc:
		v.validateWriteTarget(current.Var)
	case *ast.ExprPostDec:
		v.validateWriteTarget(current.Var)
	case *ast.ExprPreDec:
		v.validateWriteTarget(current.Var)
	case *ast.StmtForeach:
		v.validateWriteTarget(current.Key)
		v.validateWriteTarget(current.Var)
	case *ast.StmtUnset:
		for _, variable := range current.Vars {
			v.validateWriteTarget(variable)
		}
	case *ast.ExprArrayItem:
		v.validateArrayItem(current)
	case *ast.StmtPropertyList:
		v.validatePropertyList(current)
	case *ast.Parameter:
		v.validateParameter(current)
	case *ast.StmtBreak:
		v.validateLoopControl(current, "break", current.Expr)
	case *ast.StmtContinue:
		v.validateLoopControl(current, "continue", current.Expr)
	case *ast.StmtCatch:
		v.validateCatch(current)
	case *ast.StmtReturn:
		v.validateReturn(current)
	case *ast.ExprYield:
		v.validateYield(current)
	case *ast.ExprYieldFrom:
		v.validateYield(current)
	case *ast.ExprFunctionCall:
		v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
		if current.EllipsisTkn != nil {
			v.requireVersion(current, PHP81, "first-class callable syntax")
		}
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNormal)
	case *ast.ExprMethodCall:
		v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
		if current.EllipsisTkn != nil {
			v.requireVersion(current, PHP81, "first-class callable syntax")
		}
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNormal)
	case *ast.ExprStaticCall:
		v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
		if current.EllipsisTkn != nil {
			v.requireVersion(current, PHP81, "first-class callable syntax")
		}
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNormal)
	case *ast.ExprNew:
		v.validateTrailingCallComma(current, len(current.Args), len(current.SeparatorTkns))
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNew)
	case *ast.ExprExit:
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callNormal)
	case *ast.ExprClone:
		if current.EllipsisTkn != nil {
			v.requireVersion(current, PHP85, "first-class callable syntax for clone")
		} else if current.OpenParenthesisTkn != nil {
			v.requireVersion(current, PHP85, "parenthesized clone argument lists")
		}
		v.validateCallArguments(current, current.Args, nil, callNormal)
	case *ast.Attribute:
		v.validateOverrideTarget(current)
		v.validateCallArguments(current, current.Args, current.EllipsisTkn, callAttribute)
	case *ast.StmtClassConstList:
		v.validateClassConstants(current)
	case *ast.StmtTraitUseAlias:
		v.validateTraitAlias(current)
	case *ast.EnumCase:
		v.validateEnumCase(current)
	case *ast.StmtConstList:
		v.validateConstants(current.Consts, "constant", constantContextGlobalConstant)
	case *ast.StmtStaticVar:
		v.validateStaticVariable(current)
	}

	v.stack = append(v.stack, node)
	return true
}

func (v *compileValidator) LeaveNode(node ast.Vertex) {
	if ns, ok := node.(*ast.StmtNamespace); ok && ns.Stmts != nil {
		v.currentNamespace = nil
		if len(v.aliases) > 0 {
			clear(v.aliases)
			v.aliases = v.aliases[:0]
		}
	}
	if len(v.stack) > 0 {
		v.stack = v.stack[:len(v.stack)-1]
	}
}

func (v *compileValidator) enterNamespace(n *ast.StmtNamespace) {
	if n.Name == nil {
		v.currentNamespace = nil
	} else {
		v.currentNamespace = nameNodeRawBytes(n.Name)
	}
	if len(v.aliases) > 0 {
		clear(v.aliases)
		v.aliases = v.aliases[:0]
	}
}

func (v *compileValidator) addUseList(n *ast.StmtUseList) {
	if n.Type != nil {
		// function / const imports do not affect class or attribute resolution.
		return
	}
	for _, item := range n.Uses {
		use, ok := item.(*ast.StmtUse)
		if !ok || use.Type != nil {
			continue
		}
		v.addClassAlias(nil, use)
	}
}

func (v *compileValidator) addGroupUseList(n *ast.StmtGroupUseList) {
	if n.Type != nil {
		return
	}
	prefix := nameNodeRawBytes(n.Prefix)
	for _, item := range n.Uses {
		use, ok := item.(*ast.StmtUse)
		if !ok || use.Type != nil {
			continue
		}
		v.addClassAlias(prefix, use)
	}
}

func (v *compileValidator) addClassAlias(prefix []byte, use *ast.StmtUse) {
	raw := nameNodeRawBytes(use.Use)
	if len(raw) == 0 {
		return
	}
	var aliasBytes []byte
	if use.Alias != nil {
		aliasBytes = nodeNameBytes(use.Alias)
	} else if idx := bytes.LastIndexByte(raw, '\\'); idx >= 0 {
		aliasBytes = raw[idx+1:]
	} else {
		aliasBytes = raw
	}
	if len(aliasBytes) == 0 {
		return
	}
	v.aliases = append(v.aliases, classAlias{
		alias:  aliasBytes,
		prefix: prefix,
		target: raw,
	})
}

func (v *compileValidator) lookupClassAlias(name []byte) (prefix, target []byte, ok bool) {
	if len(v.aliases) == 0 || len(name) == 0 {
		return nil, nil, false
	}
	for i := len(v.aliases) - 1; i >= 0; i-- {
		if equalFoldASCIISlices(v.aliases[i].alias, name) {
			return v.aliases[i].prefix, v.aliases[i].target, true
		}
	}
	return nil, nil, false
}

func appendLowerASCII(dst, src []byte) []byte {
	for _, c := range src {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst = append(dst, c)
	}
	return dst
}

func appendLowerQualified(dst, p1, p2, p3 []byte) []byte {
	wrote := false
	if len(p1) > 0 {
		dst = appendLowerASCII(dst, p1)
		wrote = true
	}
	if len(p2) > 0 {
		if wrote {
			dst = append(dst, '\\')
		}
		dst = appendLowerASCII(dst, p2)
		wrote = true
	}
	if len(p3) > 0 {
		if wrote {
			dst = append(dst, '\\')
		}
		dst = appendLowerASCII(dst, p3)
	}
	return dst
}

func equalLowerQualified(ns, name, lowerTarget []byte) bool {
	if len(ns) == 0 {
		if len(name) != len(lowerTarget) {
			return false
		}
		for i, c := range name {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			if c != lowerTarget[i] {
				return false
			}
		}
		return true
	}
	if len(ns)+1+len(name) != len(lowerTarget) || lowerTarget[len(ns)] != '\\' {
		return false
	}
	for i, c := range ns {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerTarget[i] {
			return false
		}
	}
	off := len(ns) + 1
	for i, c := range name {
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lowerTarget[off+i] {
			return false
		}
	}
	return true
}

func (v *compileValidator) resolveClassNameLower(dst []byte, nameNode ast.Vertex) []byte {
	switch n := nameNode.(type) {
	case *ast.NameFullyQualified:
		return appendLowerASCII(dst, nameNodeRawBytes(n))
	case *ast.NameRelative:
		return appendLowerQualified(dst, v.currentNamespace, nameNodeRawBytes(n), nil)
	case *ast.Name:
		raw := nameNodeRawBytes(n)
		slash := bytes.IndexByte(raw, '\\')
		if slash < 0 {
			if builtin, ok := builtinClassName(raw); ok {
				return append(dst, builtin...)
			}
			if prefix, target, ok := v.lookupClassAlias(raw); ok {
				return appendLowerQualified(dst, prefix, target, nil)
			}
			return appendLowerQualified(dst, v.currentNamespace, raw, nil)
		}
		first := raw[:slash]
		rest := raw[slash+1:]
		if prefix, target, ok := v.lookupClassAlias(first); ok {
			return appendLowerQualified(dst, prefix, target, rest)
		}
		return appendLowerQualified(dst, v.currentNamespace, raw, nil)
	default:
		return dst
	}
}

func builtinClassName(b []byte) (string, bool) {
	switch len(b) {
	case 3:
		if equalFoldASCIIBytes(b, "int") {
			return "int", true
		}
	case 4:
		switch b[0] | 0x20 {
		case 's':
			if equalFoldASCIIBytes(b, "self") {
				return "self", true
			}
		case 'b':
			if equalFoldASCIIBytes(b, "bool") {
				return "bool", true
			}
		case 'v':
			if equalFoldASCIIBytes(b, "void") {
				return "void", true
			}
		}
	case 5:
		if equalFoldASCIIBytes(b, "float") {
			return "float", true
		}
	case 6:
		switch b[0] | 0x20 {
		case 's':
			if equalFoldASCIIBytes(b, "static") {
				return "static", true
			}
			if equalFoldASCIIBytes(b, "string") {
				return "string", true
			}
		case 'p':
			if equalFoldASCIIBytes(b, "parent") {
				return "parent", true
			}
		case 'o':
			if equalFoldASCIIBytes(b, "object") {
				return "object", true
			}
		}
	case 8:
		if equalFoldASCIIBytes(b, "iterable") {
			return "iterable", true
		}
	}
	return "", false
}

func nameNodeRawBytes(node ast.Vertex) []byte {
	switch n := node.(type) {
	case *ast.Name:
		if len(n.Parts) > 0 {
			return []byte(joinNameParts(n.Parts))
		}
		return bytes.TrimPrefix(n.Value, []byte{'\\'})
	case *ast.NameFullyQualified:
		if len(n.Parts) > 0 {
			return []byte(joinNameParts(n.Parts))
		}
		return bytes.TrimPrefix(n.Value, []byte{'\\'})
	case *ast.NameRelative:
		if len(n.Parts) > 0 {
			return []byte(joinNameParts(n.Parts))
		}
		val := n.Value
		if len(val) >= 9 && equalFoldASCIIBytes(val[:9], "namespace") {
			val = val[9:]
		}
		return bytes.TrimPrefix(val, []byte{'\\'})
	default:
		return nil
	}
}

func (v *compileValidator) requireVersion(node ast.Vertex, introduced Version, feature string) {
	if v.version >= introduced {
		return
	}
	v.report(node, feature+" require PHP "+introduced.String())
}

func (v *compileValidator) report(node ast.Vertex, message string) {
	if node == nil {
		return
	}
	start, end := positionFromInternal(node.GetPosition())
	v.diagnostics = append(v.diagnostics, Diagnostic{
		Filename: v.filename,
		Message:  message,
		Phase:    PhaseCompile,
		Start:    start,
		End:      end,
	})
}

func (v *compileValidator) validateRoot(root *ast.Root) {
	v.validateDeclarationList(root.Stmts)

	var namespaceMode string
	seenNamespace := false
	for _, statement := range root.Stmts {
		namespace, ok := statement.(*ast.StmtNamespace)
		if !ok {
			if seenNamespace && namespaceMode == "bracketed" && !allowedOutsideNamespace(statement) {
				v.report(statement, "code may not exist outside a bracketed namespace")
			}
			continue
		}

		mode := "unbracketed"
		if namespace.OpenCurlyBracketTkn != nil {
			mode = "bracketed"
		}
		if namespaceMode != "" && namespaceMode != mode {
			v.report(namespace, "cannot mix bracketed and unbracketed namespace declarations")
		}
		namespaceMode = mode
		seenNamespace = true
	}

	if seenNamespace {
		for _, statement := range root.Stmts {
			if _, ok := statement.(*ast.StmtNamespace); ok {
				break
			}
			if !allowedBeforeNamespace(statement) {
				v.report(statement, "namespace declaration must be the first statement or follow declare")
				break
			}
		}
	}
}

func (v *compileValidator) validateDeclarationList(statements []ast.Vertex) {
	var functions foldNameSet
	for _, statement := range statements {
		if current, ok := statement.(*ast.StmtFunction); ok {
			name := nodeNameBytes(current.Name)
			if len(name) > 0 && functions.add(name) {
				v.report(current, fmt.Sprintf("cannot redeclare function %s", string(name)))
			}
		}
	}
}

func (v *compileValidator) validateClass(class *ast.StmtClass) {
	modifiers := v.validateModifiers(class, class.Modifiers)
	readonly := modifiers&modReadonly != 0
	if readonly {
		v.requireVersion(class, PHP82, "readonly classes")
	}
	v.validateClassStatements("class", readonly, class.Stmts)
	v.bindClass(class, class.Name, "class", class.Extends, class.Stmts, modifiers, len(class.Implements) > 0)
}

func (v *compileValidator) validateClassStatements(
	kind string,
	readonlyClass bool,
	statements []ast.Vertex,
) {
	var methods foldNameSet
	var properties exactNameSet
	var constants exactNameSet
	var enumCases exactNameSet

	for _, statement := range statements {
		switch current := statement.(type) {
		case *ast.StmtClassMethod:
			name := nodeNameBytes(current.Name)
			if len(name) > 0 && methods.add(name) {
				v.report(current, fmt.Sprintf("cannot redeclare method %s", string(name)))
			}
		case *ast.StmtPropertyList:
			if kind == "interface" {
				if !current.Hooked {
					v.report(current, "interfaces may not declare properties")
				} else if interfacePropertyVisibilityForbidden(current.Modifiers) {
					v.report(current, "property in interface cannot be protected or private")
				}
			}
			if kind == "enum" {
				v.report(current, "enums may not declare properties")
			}
			for _, property := range current.Props {
				name := propertyNameBytes(property)
				if len(name) > 0 && properties.add(name) {
					v.report(property, fmt.Sprintf("cannot redeclare property %s", string(name)))
				}
			}
			if readonlyClass {
				modifiers := modifierSet(current.Modifiers)
				if modifiers&modStatic != 0 {
					v.report(current, "readonly classes cannot declare static properties")
				}
				if current.Type == nil {
					v.report(current, "readonly properties must have a type")
				}
			}
		case *ast.StmtClassConstList:
			if kind == "trait" && v.version < PHP82 {
				v.report(current, "trait constants require PHP 8.2")
			}
			for _, constant := range current.Consts {
				name := constantNameBytes(constant)
				if len(name) > 0 && constants.add(name) {
					v.report(constant, fmt.Sprintf("cannot redeclare class constant %s", string(name)))
				}
			}
		case *ast.EnumCase:
			name := nodeNameBytes(current.Name)
			if len(name) > 0 {
				if enumCases.add(name) {
					v.report(current, fmt.Sprintf("cannot redeclare enum case %s", string(name)))
				}
				if constants.add(name) {
					v.report(current, fmt.Sprintf("cannot redeclare class constant %s", string(name)))
				}
			}
		}
	}
}

func (v *compileValidator) validateMethod(method *ast.StmtClassMethod) {
	modifiers := v.validateModifiers(method, method.Modifiers)
	nameBytes := nodeNameBytes(method.Name)
	_, noBody := method.Stmt.(*ast.StmtNop)
	owner := v.enclosingClassKind()

	if modifiers&modReadonly != 0 {
		v.report(method, "methods cannot be readonly")
	}
	if name, ok := setVisibility(modifiers); ok {
		v.report(method, fmt.Sprintf("cannot use the %s(set) modifier on a method", name))
	}
	if modifiers&modAbstract != 0 && !noBody {
		v.report(method, "abstract methods cannot contain a body")
	}
	if modifiers&modAbstract == 0 && noBody && owner != "interface" {
		v.report(method, "non-abstract methods must contain a body")
	}
	if owner == "interface" && !noBody {
		v.report(method, "interface methods cannot contain a body")
	}
	if len(nameBytes) == len("__construct") && nameBytes[0] == '_' {
		if equalFoldASCIIBytes(nameBytes, "__construct") && method.ReturnType != nil {
			v.report(method.ReturnType, "constructors cannot declare a return type")
		}
	} else if len(nameBytes) == len("__destruct") && nameBytes[0] == '_' {
		if equalFoldASCIIBytes(nameBytes, "__destruct") {
			if method.ReturnType != nil {
				v.report(method.ReturnType, "destructors cannot declare a return type")
			}
			if len(method.Params) > 0 {
				v.report(method, "destructors cannot accept arguments")
			}
		}
	}

	v.validateParameterNames(method.Params)
	v.validateTrailingDeclarationComma(method, len(method.Params), len(method.SeparatorTkns))
	v.validateType(method.ReturnType, typeContextReturn)
}

func (v *compileValidator) validateFunction(function *ast.StmtFunction) {
	v.validateParameterNames(function.Params)
	v.validateTrailingDeclarationComma(function, len(function.Params), len(function.SeparatorTkns))
	v.validateType(function.ReturnType, typeContextReturn)
}

func (v *compileValidator) validateClosure(closure *ast.ExprClosure) {
	v.validateParameterNames(closure.Params)
	v.validateTrailingDeclarationComma(closure, len(closure.Params), len(closure.SeparatorTkns))
	if len(closure.Uses) > 0 && len(closure.UseSeparatorTkns) >= len(closure.Uses) {
		v.requireVersion(closure, PHP80, "trailing commas in closure use lists")
	}
	v.validateType(closure.ReturnType, typeContextReturn)
}

func (v *compileValidator) validateArrowFunction(function *ast.ExprArrowFunction) {
	v.requireVersion(function, PHP74, "arrow functions")
	v.validateParameterNames(function.Params)
	v.validateTrailingDeclarationComma(function, len(function.Params), len(function.SeparatorTkns))
	v.validateType(function.ReturnType, typeContextReturn)
}

func (v *compileValidator) validateArgument(argument *ast.Argument) {
	if argument.Name != nil {
		v.requireVersion(argument, PHP80, "named arguments")
	}
}

func (v *compileValidator) validateNumberLiteral(number *ast.ScalarLnumber) {
	if len(number.Value) >= 2 && number.Value[0] == '0' && (number.Value[1] == 'o' || number.Value[1] == 'O') {
		v.requireVersion(number, PHP81, "explicit octal notation")
	}
}

func (v *compileValidator) validateArrayItem(item *ast.ExprArrayItem) {
	if item.EllipsisTkn != nil {
		v.requireVersion(item, PHP74, "array unpacking")
	}
	if item.AmpersandTkn != nil && v.version < PHP73 && v.inDestructuringTarget(item) {
		v.report(item, "references in list assignments require PHP 7.3")
	}
}

func (v *compileValidator) validateTrailingCallComma(node ast.Vertex, arguments, separators int) {
	if v.version < PHP73 && arguments > 0 && separators >= arguments {
		v.report(node, "trailing commas in function calls require PHP 7.3")
	}
}

func (v *compileValidator) validateTrailingDeclarationComma(node ast.Vertex, parameters, separators int) {
	if parameters > 0 && separators >= parameters {
		v.requireVersion(node, PHP80, "trailing commas in parameter declarations")
	}
}

func (v *compileValidator) validateCatch(catch *ast.StmtCatch) {
	if catch.Var == nil {
		v.requireVersion(catch, PHP80, "non-capturing catches")
	}
}

func (v *compileValidator) inDestructuringTarget(node ast.Vertex) bool {
	for index := len(v.stack) - 1; index >= 0; index-- {
		assignment, ok := v.stack[index].(*ast.ExprAssign)
		if !ok {
			continue
		}
		return positionContains(assignment.Var, node)
	}
	return false
}

func positionContains(container, child ast.Vertex) bool {
	if container == nil || child == nil ||
		container.GetPosition() == nil || child.GetPosition() == nil {
		return false
	}
	return child.GetPosition().StartPos >= container.GetPosition().StartPos &&
		child.GetPosition().EndPos <= container.GetPosition().EndPos
}

func (v *compileValidator) validateParameterNames(parameters []ast.Vertex) {
	if len(parameters) <= 1 {
		return
	}
	var seen exactNameSet
	for _, parameterNode := range parameters {
		parameter, ok := parameterNode.(*ast.Parameter)
		if !ok {
			continue
		}
		name := variableNameBytes(parameter.Var)
		if len(name) > 0 && seen.add(name) {
			v.report(parameter, fmt.Sprintf("duplicate parameter $%s", string(name)))
		}
	}
}

func (v *compileValidator) validateParameter(parameter *ast.Parameter) {
	if len(parameter.Modifiers) > 0 || len(parameter.Hooks) > 0 {
		modifiers := v.validateModifiers(parameter, parameter.Modifiers)
		readonly := modifiers&modReadonly != 0 && v.version >= PHP81
		if modifiers&modReadonly != 0 && v.version < PHP81 && parameter.Type != nil {
			v.requireVersion(parameter, PHP81, "readonly promoted properties")
		}
		asymmetric := modifiers&modSetVisMask != 0
		promoted := modifiers&(modPlainVisMask|modFinal) != 0 || asymmetric || readonly || len(parameter.Hooks) > 0
		v.validateAsymmetricUse(parameter, modifiers, parameter.Type != nil)

		if promoted {
			v.requireVersion(parameter, PHP80, "constructor property promotion")
		}
		if readonly && parameter.Type == nil {
			v.report(parameter, "readonly properties must have a type")
		}
		if promoted {
			method := v.enclosingMethod()
			if method == nil || !equalFoldASCIIBytes(nodeNameBytes(method.Name), "__construct") {
				v.report(parameter, "promoted properties are only allowed in constructors")
			}
			if parameter.VariadicTkn != nil {
				v.report(parameter, "promoted properties cannot be variadic")
			}
		}

		if len(parameter.Hooks) > 0 {
			// A promoted parameter default initializes the parameter, not the property.
			property := &ast.StmtPropertyList{
				Position: parameter.Position, Modifiers: parameter.Modifiers, Type: parameter.Type,
				Hooked: true, Hooks: parameter.Hooks,
				Props: []ast.Vertex{&ast.StmtProperty{Position: parameter.Var.GetPosition(), Var: parameter.Var}},
			}
			v.verifyHookedProperty(property, v.enclosingClassKind())
			v.validateType(parameter.Type, typeContextProperty)
			v.validateHookBodies(parameter.Hooks)
		}
	}

	v.validateType(parameter.Type, typeContextParameter)
	if parameter.DefaultValue != nil &&
		!isConstantExpression(parameter.DefaultValue, v.version, constantContextParameter) {
		v.report(parameter.DefaultValue, "default parameter value must be a constant expression")
	}
}

func (v *compileValidator) validatePropertyList(property *ast.StmtPropertyList) {
	modifiers := v.validateModifiers(property, property.Modifiers)
	readonly := modifiers&modReadonly != 0 && v.version >= PHP81
	if property.Type != nil {
		v.requireVersion(property.Type, PHP74, "typed properties")
	}
	if modifiers&modReadonly != 0 && v.version < PHP81 && property.Type != nil {
		v.requireVersion(property, PHP81, "readonly properties")
	}
	if modifiers&modAbstract != 0 && !property.Hooked {
		v.report(property, "properties cannot be abstract")
	}
	if modifiers&modFinal != 0 {
		v.requireVersion(property, PHP84, "final properties")
	}
	if readonly {
		if property.Type == nil {
			v.report(property, "readonly properties must have a type")
		}
		if modifiers&modStatic != 0 {
			v.report(property, "static properties cannot be readonly")
		}
	}

	v.validateAsymmetricUse(property, modifiers, property.Type != nil)
	if property.Hooked {
		v.verifyHookedProperty(property, v.enclosingClassKind())
		v.validateHookBodies(property.Hooks)
	}
	v.validateType(property.Type, typeContextProperty)
	for _, propertyNode := range property.Props {
		current, ok := propertyNode.(*ast.StmtProperty)
		if !ok || current.Expr == nil {
			continue
		}
		if v.version < PHP86 && (readonly || v.enclosingReadonlyClass()) {
			v.report(current, "readonly properties cannot have default values")
		}
		if !isConstantExpression(current.Expr, v.version, constantContextProperty) {
			v.report(current.Expr, "property default value must be a constant expression")
		}
	}
}

func (v *compileValidator) validateClassConstants(constants *ast.StmtClassConstList) {
	modifiers := v.validateModifiers(constants, constants.Modifiers)
	if modifiers&modAbstract != 0 {
		v.report(constants, "class constants cannot be abstract")
	}
	if modifiers&modStatic != 0 {
		v.report(constants, "class constants cannot be static")
	}
	if modifiers&modReadonly != 0 {
		v.report(constants, "class constants cannot be readonly")
	}
	if name, ok := setVisibility(modifiers); ok {
		v.report(constants, fmt.Sprintf("cannot use the %s(set) modifier on a class constant", name))
	}
	if modifiers&modFinal != 0 {
		v.requireVersion(constants, PHP81, "final class constants")
	}
	v.validateConstants(constants.Consts, "class constant", constantContextClassConstant)
}

func (v *compileValidator) validateEnumCase(enumCase *ast.EnumCase) {
	v.validateClassConstantName(enumCase.Name)
}

// validateClassConstantName mirrors the compile-time check PHP applies to
// class constants and enum cases: any semi-reserved keyword is a valid name,
// except "class", which is reserved for the ::class name fetch.
func (v *compileValidator) validateClassConstantName(name ast.Vertex) {
	if equalFoldASCIIBytes(nodeNameBytes(name), "class") {
		v.report(name, "a class constant must not be called 'class'; it is reserved for class name fetching")
	}
}

func (v *compileValidator) validateConstants(
	constants []ast.Vertex,
	kind string,
	context constantContext,
) {
	for _, constantNode := range constants {
		constant, ok := constantNode.(*ast.StmtConstant)
		if !ok {
			continue
		}
		if context == constantContextClassConstant {
			v.validateClassConstantName(constant.Name)
		}
		if constant.Expr == nil {
			continue
		}
		if !isConstantExpression(constant.Expr, v.version, context) {
			v.report(constant.Expr, fmt.Sprintf("%s value must be a constant expression", kind))
		}
	}
}

func (v *compileValidator) validateStaticVariable(variable *ast.StmtStaticVar) {
	if variable.Expr == nil || v.version >= PHP83 {
		return
	}
	if !isConstantExpression(variable.Expr, v.version, constantContextStatic) {
		v.report(variable.Expr, "non-constant static variable initializers require PHP 8.3")
	}
}

func (v *compileValidator) validateTraitAlias(alias *ast.StmtTraitUseAlias) {
	bit, _ := parseModifier(alias.Modifier)
	visibility, ok := setVisibility(bit)
	if !ok {
		return
	}
	target := alias.Modifier
	if target == nil {
		target = alias
	}
	v.report(target, fmt.Sprintf("cannot use the %s(set) modifier on a method", visibility))
}

func (v *compileValidator) validateAsymmetricUse(node ast.Vertex, modifiers modifierFlags, hasType bool) {
	if modifiers&modSetVisMask == 0 {
		return
	}
	v.requireVersion(node, PHP84, "asymmetric property visibility")
	if v.version < PHP84 {
		return
	}
	if !hasType {
		v.report(node, "property with asymmetric visibility must have type")
	}
	if modifiers&modStatic != 0 && v.version < PHP85 {
		v.report(node, "asymmetric visibility for static properties requires PHP 8.5")
	}
	if getStrength := plainVisibilityStrength(modifiers); getStrength != 0 && getStrength < setVisibilityStrength(modifiers) {
		v.report(node, "property visibility must not be weaker than set visibility")
	}
}

func plainVisibilityStrength(modifiers modifierFlags) int {
	switch {
	case modifiers&modPublic != 0:
		return 3
	case modifiers&modProtected != 0:
		return 2
	case modifiers&modPrivate != 0:
		return 1
	default:
		return 0
	}
}

func setVisibilityStrength(modifiers modifierFlags) int {
	switch {
	case modifiers&modPublicSet != 0:
		return 3
	case modifiers&modProtectedSet != 0:
		return 2
	case modifiers&modPrivateSet != 0:
		return 1
	default:
		return 0
	}
}

func setVisibility(modifiers modifierFlags) (string, bool) {
	switch {
	case modifiers&modPublicSet != 0:
		return "public", true
	case modifiers&modProtectedSet != 0:
		return "protected", true
	case modifiers&modPrivateSet != 0:
		return "private", true
	default:
		return "", false
	}
}

func parseModifier(node ast.Vertex) (modifierFlags, string) {
	if ident, ok := node.(*ast.Identifier); ok {
		if ident.IdentifierTkn != nil {
			switch ident.IdentifierTkn.ID {
			case token.T_PUBLIC:
				return modPublic, "public"
			case token.T_PROTECTED:
				return modProtected, "protected"
			case token.T_PRIVATE:
				return modPrivate, "private"
			case token.T_PUBLIC_SET:
				return modPublicSet, "public(set)"
			case token.T_PROTECTED_SET:
				return modProtectedSet, "protected(set)"
			case token.T_PRIVATE_SET:
				return modPrivateSet, "private(set)"
			case token.T_STATIC:
				return modStatic, "static"
			case token.T_ABSTRACT:
				return modAbstract, "abstract"
			case token.T_FINAL:
				return modFinal, "final"
			case token.T_READONLY:
				return modReadonly, "readonly"
			case token.T_VAR:
				return modVar, "var"
			}
		}
		return parseModifierBytes(ident.Value)
	}
	return parseModifierBytes(nodeNameBytes(node))
}

func parseModifierBytes(b []byte) (modifierFlags, string) {
	switch len(b) {
	case 3:
		if equalFoldASCIIBytes(b, "var") {
			return modVar, "var"
		}
	case 5:
		if equalFoldASCIIBytes(b, "final") {
			return modFinal, "final"
		}
	case 6:
		switch b[0] | 0x20 {
		case 'p':
			if equalFoldASCIIBytes(b, "public") {
				return modPublic, "public"
			}
		case 's':
			if equalFoldASCIIBytes(b, "static") {
				return modStatic, "static"
			}
		}
	case 7:
		if equalFoldASCIIBytes(b, "private") {
			return modPrivate, "private"
		}
	case 8:
		switch b[0] | 0x20 {
		case 'a':
			if equalFoldASCIIBytes(b, "abstract") {
				return modAbstract, "abstract"
			}
		case 'r':
			if equalFoldASCIIBytes(b, "readonly") {
				return modReadonly, "readonly"
			}
		}
	case 9:
		if equalFoldASCIIBytes(b, "protected") {
			return modProtected, "protected"
		}
	case 11:
		if equalFoldASCIIBytes(b, "public(set)") {
			return modPublicSet, "public(set)"
		}
	case 12:
		if equalFoldASCIIBytes(b, "private(set)") {
			return modPrivateSet, "private(set)"
		}
	case 14:
		if equalFoldASCIIBytes(b, "protected(set)") {
			return modProtectedSet, "protected(set)"
		}
	}
	return 0, ""
}

func (v *compileValidator) validateModifiers(
	node ast.Vertex,
	modifierNodes []ast.Vertex,
) modifierFlags {
	if len(modifierNodes) == 0 {
		return 0
	}
	var seen modifierFlags
	accessCount := 0
	setCount := 0
	for _, modifier := range modifierNodes {
		bit, name := parseModifier(modifier)
		if bit == 0 {
			continue
		}
		if seen&bit != 0 {
			v.report(modifier, fmt.Sprintf("duplicate %s modifier", name))
		}
		seen |= bit
		if bit&modPlainVisMask != 0 {
			accessCount++
		}
		if bit&modSetVisMask != 0 {
			setCount++
		}
	}

	if accessCount > 1 || setCount > 1 {
		v.report(node, "multiple access type modifiers are not allowed")
	}
	if seen&(modAbstract|modFinal) == modAbstract|modFinal {
		v.report(node, "a declaration cannot be both abstract and final")
	}
	if seen&(modAbstract|modPrivate) == modAbstract|modPrivate {
		v.report(node, "a private declaration cannot be abstract")
	}
	return seen
}

func (v *compileValidator) validateLoopControl(node ast.Vertex, keyword string, level ast.Vertex) {
	available := v.breakableLevels()
	requested := 1
	if level != nil {
		value, ok := integerLiteral(level)
		if !ok || value < 1 {
			v.report(node, fmt.Sprintf("%s accepts only positive integer levels", keyword))
			return
		}
		requested = value
	}

	if available == 0 {
		v.report(node, fmt.Sprintf("%s is not in a loop or switch context", keyword))
		return
	}
	if requested > available {
		v.report(
			node,
			fmt.Sprintf("cannot %s %d level(s); only %d available", keyword, requested, available),
		)
	}
}

func (v *compileValidator) breakableLevels() int {
	levels := 0
	for index := len(v.stack) - 1; index >= 0; index-- {
		switch v.stack[index].(type) {
		case *ast.StmtWhile, *ast.StmtFor, *ast.StmtForeach, *ast.StmtDo, *ast.StmtSwitch:
			levels++
		case *ast.StmtFunction, *ast.StmtClassMethod, *ast.ExprClosure, *ast.ExprArrowFunction:
			return levels
		}
	}
	return levels
}

func (v *compileValidator) validateReturn(statement *ast.StmtReturn) {
	returnType := v.enclosingReturnType()
	if returnType == nil {
		return
	}
	b := simpleTypeNameBytes(returnType)
	if statement.Expr != nil && equalFoldASCIIBytes(b, "void") {
		v.report(statement, "a void function must not return a value")
	}
	if statement.Expr == nil && equalFoldASCIIBytes(b, "never") {
		v.report(statement, "a never-returning function must not return")
	}
}

func (v *compileValidator) validateYield(node ast.Vertex) {
	returnType := v.enclosingReturnType()
	b := simpleTypeNameBytes(returnType)
	if len(b) > 0 && b[0] == '\\' {
		b = b[1:]
	}
	if len(b) == 0 {
		return
	}
	switch len(b) {
	case 5:
		if equalFoldASCIIBytes(b, "mixed") {
			return
		}
	case 6:
		if equalFoldASCIIBytes(b, "object") {
			return
		}
	case 8:
		if equalFoldASCIIBytes(b, "iterator") || equalFoldASCIIBytes(b, "iterable") {
			return
		}
	case 9:
		if equalFoldASCIIBytes(b, "generator") {
			return
		}
	case 11:
		if equalFoldASCIIBytes(b, "traversable") {
			return
		}
	}
	v.report(node, fmt.Sprintf("generator return type %s is not compatible with Generator", asciiLowerString(b)))
}

func (v *compileValidator) enclosingReturnType() ast.Vertex {
	for index := len(v.stack) - 1; index >= 0; index-- {
		switch current := v.stack[index].(type) {
		case *ast.StmtFunction:
			return current.ReturnType
		case *ast.StmtClassMethod:
			return current.ReturnType
		case *ast.ExprClosure:
			return current.ReturnType
		case *ast.ExprArrowFunction:
			return current.ReturnType
		}
	}
	return nil
}

func (v *compileValidator) enclosingMethod() *ast.StmtClassMethod {
	for index := len(v.stack) - 1; index >= 0; index-- {
		switch current := v.stack[index].(type) {
		case *ast.StmtClassMethod:
			return current
		case *ast.StmtFunction, *ast.ExprClosure, *ast.ExprArrowFunction:
			return nil
		}
	}
	return nil
}

func (v *compileValidator) enclosingClassKind() string {
	for index := len(v.stack) - 1; index >= 0; index-- {
		switch v.stack[index].(type) {
		case *ast.StmtClass:
			return "class"
		case *ast.StmtInterface:
			return "interface"
		case *ast.StmtTrait:
			return "trait"
		case *ast.StmtEnum:
			return "enum"
		}
	}
	return ""
}

func (v *compileValidator) enclosingReadonlyClass() bool {
	for index := len(v.stack) - 1; index >= 0; index-- {
		class, ok := v.stack[index].(*ast.StmtClass)
		if ok {
			return modifierSet(class.Modifiers)&modReadonly != 0
		}
	}
	return false
}

func interfacePropertyVisibilityForbidden(modifiers []ast.Vertex) bool {
	return modifierSet(modifiers)&(modProtected|modPrivate) != 0
}

// verifyHookedProperty applies PHP's virtual-property rules. Set visibility
// is asymmetric only when it is stricter than get visibility. A missing get
// visibility is public. Equivalent set visibility, including public(set), is
// not asymmetric.
func (v *compileValidator) verifyHookedProperty(property *ast.StmtPropertyList, kind string) {
	if property == nil || !property.Hooked {
		return
	}
	modifiers := modifierSet(property.Modifiers)
	asymmetric := asymmetricSetVisibility(modifiers)
	hasGet, hasSet, getByRef := hookShape(property.Hooks)
	virtual := kind == "interface" || !hooksUseProperty(property)

	if virtual && propertyHasDefault(property) {
		v.report(property, "cannot specify default value for virtual hooked property")
		return
	}
	if !virtual && hasSet && getByRef {
		v.report(property, "get hook of backed property with set hook may not return by reference")
		return
	}
	if virtual && asymmetric && !hasSet {
		v.report(property, "read-only virtual property must not specify asymmetric visibility")
		return
	}
	if virtual && asymmetric && !hasGet {
		v.report(property, "write-only virtual property must not specify asymmetric visibility")
	}
}

func asymmetricSetVisibility(modifiers modifierFlags) bool {
	setStrength := setVisibilityStrength(modifiers)
	if setStrength == 0 {
		return false
	}
	getStrength := plainVisibilityStrength(modifiers)
	if getStrength == 0 {
		getStrength = 3 // public
	}
	return setStrength < getStrength
}

func hookShape(hooks []ast.PropertyHook) (hasGet, hasSet, getByRef bool) {
	for _, hook := range hooks {
		switch hook.Name {
		case "get":
			hasGet = true
			getByRef = hook.ByRef
		case "set":
			hasSet = true
		}
	}
	return hasGet, hasSet, getByRef
}

func propertyHasDefault(property *ast.StmtPropertyList) bool {
	for _, propertyNode := range property.Props {
		current, ok := propertyNode.(*ast.StmtProperty)
		if ok && current.Expr != nil {
			return true
		}
	}
	return false
}

func hooksUseProperty(property *ast.StmtPropertyList) bool {
	name := propertyBareName(property)
	if len(name) == 0 {
		return false
	}
	for _, hook := range property.Hooks {
		if hook.Name == "set" && hook.Kind == ast.PropertyHookShort {
			return true
		}
		if hookBodyUsesProperty(hook, name) {
			return true
		}
	}
	return false
}

func propertyBareName(property *ast.StmtPropertyList) []byte {
	if len(property.Props) == 0 {
		return nil
	}
	return propertyNameBytes(property.Props[0])
}

func hookBodyUsesProperty(hook ast.PropertyHook, name []byte) bool {
	finder := &propertyUseFinder{name: name}
	walk := traverser.NewNodeTraverser(finder, nil)
	if hook.Kind == ast.PropertyHookShort {
		walk.Traverse(hook.Body)
	}
	for _, stmt := range hook.Stmts {
		walk.Traverse(stmt)
	}
	return finder.found
}

type propertyUseFinder struct {
	name  []byte
	found bool
}

func (f *propertyUseFinder) EnterNode(node ast.Vertex) bool {
	if f.found {
		return false
	}
	switch node.(type) {
	case *ast.ExprClosure, *ast.ExprArrowFunction, *ast.StmtClass, *ast.StmtFunction:
		return false
	}
	switch current := node.(type) {
	case *ast.ExprPropertyFetch:
		if propertyFetchUses(current.Var, current.Prop, current.OpenCurlyBracketTkn, f.name) {
			f.found = true
			return false
		}
	case *ast.ExprNullsafePropertyFetch:
		if propertyFetchUses(current.Var, current.Prop, current.OpenCurlyBracketTkn, f.name) {
			f.found = true
			return false
		}
	}
	return true
}

func propertyFetchUses(object, prop ast.Vertex, computed *token.Token, name []byte) bool {
	if !isThisVariable(object) {
		return false
	}
	// The parser leaves {$this->{"x"}} as ExprBrackets with a nil curly token.
	// A non-constant computed name, such as {$this->{$n}}, is not a use.
	if computed != nil || isBracketProperty(prop) {
		literal, ok := constantPropertyName(prop)
		return ok && bytes.Equal(literal, name)
	}
	return bytes.Equal(nodeNameBytes(prop), name)
}

func isBracketProperty(node ast.Vertex) bool {
	_, ok := node.(*ast.ExprBrackets)
	return ok
}

func constantPropertyName(node ast.Vertex) ([]byte, bool) {
	for {
		brackets, ok := node.(*ast.ExprBrackets)
		if !ok {
			break
		}
		node = brackets.Expr
	}
	literal, ok := node.(*ast.ScalarString)
	if !ok || len(literal.Value) < 2 {
		return nil, false
	}
	quote := literal.Value[0]
	if (quote != '"' && quote != '\'') || literal.Value[len(literal.Value)-1] != quote {
		return nil, false
	}
	return literal.Value[1 : len(literal.Value)-1], true
}

func isThisVariable(node ast.Vertex) bool {
	for {
		brackets, ok := node.(*ast.ExprBrackets)
		if !ok {
			break
		}
		node = brackets.Expr
	}
	variable, ok := node.(*ast.ExprVariable)
	if !ok {
		return false
	}
	value := variableNameBytes(variable)
	return len(value) == 4 && string(value) == "this"
}

func modifierSet(modifiers []ast.Vertex) modifierFlags {
	var result modifierFlags
	for _, modifier := range modifiers {
		bit, _ := parseModifier(modifier)
		result |= bit
	}
	return result
}

func nodeNameBytes(node ast.Vertex) []byte {
	switch current := node.(type) {
	case *ast.Identifier:
		return current.Value
	case *ast.NamePart:
		return current.Value
	case *ast.Name:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(joinNameParts(current.Parts))
	case *ast.NameFullyQualified:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(`\` + joinNameParts(current.Parts))
	case *ast.NameRelative:
		if len(current.Parts) == 0 {
			return current.Value
		}
		return []byte(`namespace\` + joinNameParts(current.Parts))
	default:
		return nil
	}
}

func nodeName(node ast.Vertex) string {
	switch current := node.(type) {
	case *ast.Identifier:
		return string(current.Value)
	case *ast.NamePart:
		return string(current.Value)
	case *ast.Name:
		if len(current.Parts) == 0 {
			return string(current.Value)
		}
		return joinNameParts(current.Parts)
	case *ast.NameFullyQualified:
		if len(current.Parts) == 0 {
			return string(current.Value)
		}
		return `\` + joinNameParts(current.Parts)
	case *ast.NameRelative:
		if len(current.Parts) == 0 {
			return string(current.Value)
		}
		return `namespace\` + joinNameParts(current.Parts)
	default:
		return ""
	}
}

func joinNameParts(parts []ast.Vertex) string {
	names := make([]string, 0, len(parts))
	for _, part := range parts {
		if name := nodeName(part); name != "" {
			names = append(names, name)
		}
	}
	return strings.Join(names, `\`)
}

func variableNameBytes(node ast.Vertex) []byte {
	variable, ok := node.(*ast.ExprVariable)
	if !ok {
		return nil
	}
	b := nodeNameBytes(variable.Name)
	if len(b) > 0 && b[0] == '$' {
		return b[1:]
	}
	return b
}

func variableName(node ast.Vertex) string {
	return string(variableNameBytes(node))
}

func propertyNameBytes(node ast.Vertex) []byte {
	property, ok := node.(*ast.StmtProperty)
	if !ok {
		return nil
	}
	return variableNameBytes(property.Var)
}

func propertyName(node ast.Vertex) string {
	return string(propertyNameBytes(node))
}

func constantNameBytes(node ast.Vertex) []byte {
	constant, ok := node.(*ast.StmtConstant)
	if !ok {
		return nil
	}
	return nodeNameBytes(constant.Name)
}

func constantName(node ast.Vertex) string {
	return string(constantNameBytes(node))
}

func integerLiteral(node ast.Vertex) (int, bool) {
	switch current := node.(type) {
	case *ast.ScalarLnumber:
		value, err := strconv.ParseInt(strings.ReplaceAll(string(current.Value), "_", ""), 0, 32)
		return int(value), err == nil
	case *ast.ExprBrackets:
		return integerLiteral(current.Expr)
	case *ast.ExprUnaryPlus:
		return integerLiteral(current.Expr)
	case *ast.ExprUnaryMinus:
		value, ok := integerLiteral(current.Expr)
		return -value, ok
	default:
		return 0, false
	}
}

func allowedBeforeNamespace(statement ast.Vertex) bool {
	switch current := statement.(type) {
	case *ast.StmtDeclare, *ast.StmtNop:
		return true
	case *ast.StmtInlineHtml:
		return len(bytes.TrimSpace(current.Value)) == 0
	default:
		return false
	}
}

func allowedOutsideNamespace(statement ast.Vertex) bool {
	if allowedBeforeNamespace(statement) {
		return true
	}
	_, isNamespace := statement.(*ast.StmtNamespace)
	return isNamespace
}

// Hooks have their own function scope, independent of the enclosing constructor.
func (v *compileValidator) validateHookBodies(hooks []ast.PropertyHook) {
	walk := traverser.NewNodeTraverser(v, v)
	var closure ast.ExprClosure
	for _, hook := range hooks {
		v.stack = append(v.stack, &closure)
		walk.Traverse(hook.Body)
		for _, statement := range hook.Stmts {
			walk.Traverse(statement)
		}
		v.stack = v.stack[:len(v.stack)-1]
	}
}

// exactNameSet tracks duplicate byte-slice names without heap allocation for
// up to 8 entries and overflows to a map beyond that.
type exactNameSet struct {
	inline   [8][]byte
	count    int
	overflow map[string]struct{}
}

func (s *exactNameSet) add(name []byte) bool {
	if s.overflow != nil {
		if _, exists := s.overflow[string(name)]; exists {
			return true
		}
		s.overflow[string(name)] = struct{}{}
		return false
	}
	for i := 0; i < s.count; i++ {
		if bytes.Equal(s.inline[i], name) {
			return true
		}
	}
	if s.count < len(s.inline) {
		s.inline[s.count] = name
		s.count++
		return false
	}
	s.overflow = make(map[string]struct{}, 16)
	for i := 0; i < s.count; i++ {
		s.overflow[string(s.inline[i])] = struct{}{}
	}
	s.overflow[string(name)] = struct{}{}
	return false
}

// foldNameSet tracks case-insensitive ASCII duplicate names without heap
// allocation for up to 8 entries and overflows to a map beyond that.
type foldNameSet struct {
	inline   [8][]byte
	count    int
	overflow map[string]struct{}
}

func (s *foldNameSet) add(name []byte) bool {
	if s.overflow != nil {
		var buf [64]byte
		if len(name) <= len(buf) {
			for i, c := range name {
				if c >= 'A' && c <= 'Z' {
					c += 'a' - 'A'
				}
				buf[i] = c
			}
			if _, exists := s.overflow[string(buf[:len(name)])]; exists {
				return true
			}
			s.overflow[string(buf[:len(name)])] = struct{}{}
			return false
		}
		key := asciiLowerString(name)
		if _, exists := s.overflow[key]; exists {
			return true
		}
		s.overflow[key] = struct{}{}
		return false
	}
	for i := 0; i < s.count; i++ {
		if equalFoldASCIISlices(s.inline[i], name) {
			return true
		}
	}
	if s.count < len(s.inline) {
		s.inline[s.count] = name
		s.count++
		return false
	}
	s.overflow = make(map[string]struct{}, 16)
	for i := 0; i < s.count; i++ {
		s.overflow[asciiLowerString(s.inline[i])] = struct{}{}
	}
	s.overflow[asciiLowerString(name)] = struct{}{}
	return false
}

func equalFoldASCIISlices(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := 0; i < len(a); i++ {
		ca, cb := a[i], b[i]
		if ca >= 'A' && ca <= 'Z' {
			ca += 'a' - 'A'
		}
		if cb >= 'A' && cb <= 'Z' {
			cb += 'a' - 'A'
		}
		if ca != cb {
			return false
		}
	}
	return true
}
