package phplint

import (
	"bytes"
	"fmt"

	"github.com/shyim/go-phplint/internal/ast"
)

const (
	memberMethod   uint8 = 1
	memberProperty uint8 = 2
	memberConstant uint8 = 3
)

func memberKindName(kind uint8) string {
	switch kind {
	case memberMethod:
		return "method"
	case memberProperty:
		return "property"
	case memberConstant:
		return "constant"
	default:
		return ""
	}
}

// linkedClass contains only declarations PHP can bind while linting. Parent
// indices capture the class table at the point of declaration.
type linkedClass struct {
	ns          []byte
	name        []byte
	kind        string
	parent      int
	final       bool
	readonly    bool
	memberStart int
	memberEnd   int
}

func (c *linkedClass) displayName() string {
	if len(c.name) == 0 {
		return ""
	}
	if len(c.ns) == 0 {
		return string(c.name)
	}
	return string(c.ns) + `\` + string(c.name)
}

type classMember struct {
	name                []byte
	kind                uint8
	visibility          uint8
	final               bool
	static              bool
	abstractConstructor bool
}

func (v *compileValidator) lookupMember(classIdx int, kind uint8, name []byte) (classMember, int, bool) {
	for idx := classIdx; idx >= 0; idx = v.classList[idx].parent {
		c := &v.classList[idx]
		for i := c.memberEnd - 1; i >= c.memberStart; i-- {
			m := v.memberList[i]
			if m.kind != kind {
				continue
			}
			if kind == memberMethod {
				if equalFoldASCIISlices(m.name, name) {
					return m, idx, true
				}
			} else if bytes.Equal(m.name, name) {
				return m, idx, true
			}
		}
	}
	return classMember{}, -1, false
}

func (v *compileValidator) findClass(lowerTarget []byte) int {
	if len(v.classList) == 0 || len(lowerTarget) == 0 {
		return -1
	}
	if len(v.classList) <= 16 && v.classIndex == nil {
		for i := range v.classList {
			c := &v.classList[i]
			if equalLowerQualified(c.ns, c.name, lowerTarget) {
				return i
			}
		}
		return -1
	}
	if v.classIndex == nil {
		v.classIndex = make(map[string]int, len(v.classList))
	}
	if v.classIndexed < len(v.classList) {
		var buf [128]byte
		for i := v.classIndexed; i < len(v.classList); i++ {
			c := &v.classList[i]
			key := string(appendLowerQualified(buf[:0], c.ns, c.name, nil))
			if _, exists := v.classIndex[key]; !exists {
				v.classIndex[key] = i
			}
		}
		v.classIndexed = len(v.classList)
	}
	if idx, ok := v.classIndex[string(lowerTarget)]; ok {
		return idx
	}
	return -1
}

func (v *compileValidator) isOverride(attr *ast.Attribute) bool {
	switch n := attr.Name.(type) {
	case *ast.NameFullyQualified:
		b := nameNodeRawBytes(n)
		return equalFoldASCIIBytes(b, "override")
	case *ast.NameRelative:
		if len(v.currentNamespace) != 0 {
			return false
		}
		b := nameNodeRawBytes(n)
		return equalFoldASCIIBytes(b, "override")
	case *ast.Name:
		b := nameNodeRawBytes(n)
		if bytes.IndexByte(b, '\\') >= 0 {
			return false
		}
		if len(v.aliases) > 0 {
			if prefix, target, ok := v.lookupClassAlias(b); ok {
				return len(prefix) == 0 && equalFoldASCIIBytes(target, "override")
			}
		}
		return len(v.currentNamespace) == 0 && equalFoldASCIIBytes(b, "override")
	default:
		return false
	}
}

func (v *compileValidator) hasOverride(groups []ast.Vertex) bool {
	if v.version < PHP83 || len(groups) == 0 {
		return false
	}
	for _, group := range groups {
		for _, attr := range group.(*ast.AttributeGroup).Attrs {
			if v.isOverride(attr.(*ast.Attribute)) {
				return true
			}
		}
	}
	return false
}

// The attribute is visited inside its group, immediately below the target.
func (v *compileValidator) validateOverrideTarget(attr *ast.Attribute) {
	if v.version < PHP83 || !v.isOverride(attr) || len(v.stack) < 2 {
		return
	}
	target := v.stack[len(v.stack)-2]
	switch n := target.(type) {
	case *ast.StmtClassMethod:
	case *ast.Parameter:
		if len(n.Modifiers) == 0 && len(n.Hooks) == 0 {
			v.report(attr, "the #[Override] attribute cannot target a parameter")
			return
		}
		v.requireVersion(attr, PHP85, "#[Override] attributes on properties")
	case *ast.StmtPropertyList:
		v.requireVersion(attr, PHP85, "#[Override] attributes on properties")
	case *ast.StmtClassConstList, *ast.EnumCase:
		v.requireVersion(attr, PHP86, "#[Override] attributes on class constants and enum cases")
	default:
		v.report(attr, "invalid target for the #[Override] attribute")
	}
}

func (v *compileValidator) bindClass(node, name ast.Vertex, kind string, extends ast.Vertex, stmts []ast.Vertex, flags modifierFlags, hasInterfaces bool) {
	if hasInterfaces {
		return
	}
	for _, stmt := range stmts {
		if _, ok := stmt.(*ast.StmtTraitUse); ok {
			return
		}
	}

	var topLevel bool
	if len(v.stack) > 0 {
		switch v.stack[len(v.stack)-1].(type) {
		case *ast.Root, *ast.StmtNamespace:
			topLevel = name != nil
		}
	}

	parentIdx := -1
	if extends != nil {
		if !topLevel {
			return
		}
		if len(v.classList) == 0 {
			return
		}
		var buf [128]byte
		lower := v.resolveClassNameLower(buf[:0], extends)
		parentIdx = v.findClass(lower)
		if parentIdx < 0 {
			return
		}
	}

	nameBytes := nodeNameBytes(name)
	isFinal := flags&modFinal != 0
	isReadonly := flags&modReadonly != 0

	if parentIdx >= 0 {
		parent := &v.classList[parentIdx]
		switch {
		case parent.kind != "class":
			display := v.qualifyName(nameBytes)
			v.report(node, fmt.Sprintf("class %s cannot extend %s %s", display, parent.kind, parent.displayName()))
			return
		case parent.final:
			display := v.qualifyName(nameBytes)
			v.report(node, fmt.Sprintf("class %s cannot extend final class %s", display, parent.displayName()))
			return
		case isReadonly != parent.readonly:
			display := v.qualifyName(nameBytes)
			v.report(node, fmt.Sprintf("class %s and parent %s must agree on readonly", display, parent.displayName()))
			return
		}
	}

	// A future child only needs member information for an extensible class.
	saveMembers := topLevel && kind == "class" && !isFinal

	memberStart := len(v.memberList)
	if kind != "trait" {
		for _, stmt := range stmts {
			v.checkClassMembers(parentIdx, stmt, saveMembers, nameBytes)
		}
	}
	memberEnd := len(v.memberList)

	if topLevel {
		v.classList = append(v.classList, linkedClass{
			ns:          v.currentNamespace,
			name:        nameBytes,
			kind:        kind,
			parent:      parentIdx,
			final:       isFinal,
			readonly:    isReadonly,
			memberStart: memberStart,
			memberEnd:   memberEnd,
		})
	}
}

func (v *compileValidator) qualifyName(nameBytes []byte) string {
	if len(nameBytes) == 0 {
		return ""
	}
	if len(v.currentNamespace) == 0 {
		return string(nameBytes)
	}
	return string(v.currentNamespace) + `\` + string(nameBytes)
}

func (v *compileValidator) checkClassMembers(parentIdx int, stmt ast.Vertex, save bool, classNameBytes []byte) {
	needCheck := save || parentIdx >= 0

	switch n := stmt.(type) {
	case *ast.StmtClassMethod:
		override := v.hasOverride(n.AttrGroups)
		if override || needCheck {
			v.checkMember(parentIdx, classNameBytes, n, memberMethod, nodeNameBytes(n.Name), n.Modifiers, override, save)
		}
		if !equalFoldASCIIBytes(nodeNameBytes(n.Name), "__construct") {
			return
		}
		for _, param := range n.Params {
			p := param.(*ast.Parameter)
			if len(p.Modifiers) == 0 && len(p.Hooks) == 0 {
				continue
			}
			override := v.hasOverride(p.AttrGroups)
			if override || needCheck {
				v.checkMember(parentIdx, classNameBytes, p, memberProperty, variableNameBytes(p.Var), p.Modifiers, override, save)
			}
		}
	case *ast.StmtPropertyList:
		override := v.hasOverride(n.AttrGroups)
		if override || needCheck {
			for _, p := range n.Props {
				v.checkMember(parentIdx, classNameBytes, p, memberProperty, propertyNameBytes(p), n.Modifiers, override, save)
			}
		}
	case *ast.StmtClassConstList:
		override := v.hasOverride(n.AttrGroups)
		if override || needCheck {
			for _, c := range n.Consts {
				v.checkMember(parentIdx, classNameBytes, c, memberConstant, constantNameBytes(c), n.Modifiers, override, save)
			}
		}
	}
}

func (v *compileValidator) checkMember(parentIdx int, classNameBytes []byte, node ast.Vertex, kind uint8, nameBytes []byte, modifiers []ast.Vertex, override, save bool) {
	flags := modifierSet(modifiers)
	vis := uint8(plainVisibilityStrength(flags))
	if vis == 0 {
		vis = 3 // public
	}

	var parent classMember
	ownerIdx := -1
	var found bool
	if parentIdx >= 0 {
		parent, ownerIdx, found = v.lookupMember(parentIdx, kind, nameBytes)
	}

	constructor := kind == memberMethod && equalFoldASCIIBytes(nameBytes, "__construct")
	member := classMember{
		name:                nameBytes,
		kind:                kind,
		visibility:          vis,
		static:              flags&modStatic != 0,
		final:               flags&modFinal != 0 || (kind == memberProperty && flags&modPrivateSet != 0 && vis != 1),
		abstractConstructor: constructor && (flags&modAbstract != 0 || parent.abstractConstructor),
	}
	if save {
		v.memberList = append(v.memberList, member)
	}

	private := parent.visibility == 1
	concreteConstructor := constructor && !parent.abstractConstructor
	if override && (!found || private || concreteConstructor) {
		v.report(node, fmt.Sprintf("%s::%s has #[\\Override] attribute, but no matching parent %s exists", v.qualifyName(classNameBytes), string(nameBytes), memberKindName(kind)))
	}
	if !found {
		return
	}
	if parent.final && !(private && kind == memberMethod && !constructor && v.version >= PHP80) {
		v.report(node, fmt.Sprintf("cannot override final %s %s::%s", memberKindName(kind), v.classList[ownerIdx].displayName(), string(nameBytes)))
	}
	if private && (kind != memberMethod || v.version >= PHP80) {
		return
	}
	if member.static != parent.static {
		v.report(node, fmt.Sprintf("static modifier on %s::%s must match %s", v.qualifyName(classNameBytes), string(nameBytes), v.classList[ownerIdx].displayName()))
	}
	if !private && !concreteConstructor && member.visibility < parent.visibility {
		v.report(node, fmt.Sprintf("cannot restrict visibility of %s::%s", v.classList[ownerIdx].displayName(), string(nameBytes)))
	}
}
