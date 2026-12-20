package php

import "github.com/shyim/go-phplint/internal/ast"

const maxRetainedArenaSlabs = 16

// slabPool bump-allocates values of type T in growing slabs and can be reset
// for reuse without discarding the retained slabs. The 1-slab common case
// keeps slabs == nil so each pool is only 64 bytes and adds zero overhead when
// unused.
type slabPool[T any] struct {
	block   []T
	slabs   [][]T
	slab    int32
	off     int32
	initCap int32
	maxCap  int32
}

func (p *slabPool[T]) init(initCap, maxCap int32) {
	p.initCap = initCap
	p.maxCap = maxCap
}

func (p *slabPool[T]) get() *T {
	if int(p.off) == len(p.block) {
		return p.getSlow()
	}
	v := &p.block[p.off]
	p.off++
	return v
}

func (p *slabPool[T]) getSlow() *T {
	if p.slabs != nil && int(p.slab)+1 < len(p.slabs) {
		p.slab++
		p.block = p.slabs[p.slab]
		p.off = 1
		return &p.block[0]
	}
	next := int32(len(p.block)) * 2
	if next == 0 {
		next = p.initCap
	}
	if next > p.maxCap {
		next = p.maxCap
	}
	blk := make([]T, next)
	if p.block == nil {
		p.block = blk
		p.slab = 0
		p.off = 1
		return &blk[0]
	}
	if p.slabs == nil {
		p.slabs = make([][]T, 2, 4)
		p.slabs[0] = p.block
		p.slabs[1] = blk
	} else {
		p.slabs = append(p.slabs, blk)
	}
	p.slab = int32(len(p.slabs) - 1)
	p.block = blk
	p.off = 1
	return &blk[0]
}

func (p *slabPool[T]) reset() {
	if p.block == nil {
		return
	}
	if p.slabs == nil {
		if p.off > 0 {
			clear(p.block[:p.off])
			p.off = 0
		}
		return
	}
	for i := int32(0); i < p.slab; i++ {
		clear(p.slabs[i])
	}
	if p.off > 0 {
		clear(p.block[:p.off])
	}
	if len(p.slabs) > maxRetainedArenaSlabs {
		copy(p.slabs[:maxRetainedArenaSlabs], p.slabs[len(p.slabs)-maxRetainedArenaSlabs:])
		clear(p.slabs[maxRetainedArenaSlabs:])
		p.slabs = p.slabs[:maxRetainedArenaSlabs]
	}
	p.slab = 0
	p.off = 0
	p.block = p.slabs[0]
}

// vertexSlab bump-allocates small []ast.Vertex backing slices. Returned slices
// always cap at their requested size (3-index slice) so any external append
// safely moves to the heap instead of aliasing into subsequent allocations.
type vertexSlab struct {
	block   []ast.Vertex
	slabs   [][]ast.Vertex
	slab    int32
	off     int32
	initCap int32
	maxCap  int32
}

const vertexSlabMaxReq = 64

func (s *vertexSlab) init(initCap, maxCap int32) {
	s.initCap = initCap
	s.maxCap = maxCap
}

func (s *vertexSlab) alloc(need int) []ast.Vertex {
	if int(s.off)+need > len(s.block) {
		return s.allocSlow(need)
	}
	start := int(s.off)
	s.off += int32(need)
	return s.block[start : start : start+need]
}

func (s *vertexSlab) allocSlow(need int) []ast.Vertex {
	if s.slabs != nil {
		for int(s.slab)+1 < len(s.slabs) {
			s.slab++
			s.block = s.slabs[s.slab]
			if len(s.block) >= need {
				s.off = int32(need)
				return s.block[0:0:need]
			}
			s.off = 0
		}
	}
	next := int32(len(s.block)) * 2
	if next == 0 {
		next = s.initCap
	}
	if int(next) < need {
		next = int32(need)
	}
	if next > s.maxCap {
		next = s.maxCap
	}
	blk := make([]ast.Vertex, next)
	if s.block == nil {
		s.block = blk
		s.slab = 0
		s.off = int32(need)
		return blk[0:0:need]
	}
	if s.slabs == nil {
		s.slabs = make([][]ast.Vertex, 2, 4)
		s.slabs[0] = s.block
		s.slabs[1] = blk
	} else {
		s.slabs = append(s.slabs, blk)
	}
	s.slab = int32(len(s.slabs) - 1)
	s.block = blk
	s.off = int32(need)
	return blk[0:0:need]
}

func (s *vertexSlab) appendVertex(list []ast.Vertex, node ast.Vertex) []ast.Vertex {
	if len(list) < cap(list) {
		return append(list, node)
	}
	if len(list) == 0 {
		dst := s.alloc(4)
		return append(dst, node)
	}
	newCap := cap(list) * 2
	if newCap < 4 {
		newCap = 4
	}
	if newCap <= vertexSlabMaxReq {
		dst := s.alloc(newCap)
		dst = append(dst, list...)
		return append(dst, node)
	}
	return append(list, node)
}

func (s *vertexSlab) singleVertex(node ast.Vertex, initCap int) []ast.Vertex {
	dst := s.alloc(initCap)
	return append(dst, node)
}

func (s *vertexSlab) twoVertices(a, b ast.Vertex) []ast.Vertex {
	dst := s.alloc(4)
	return append(dst, a, b)
}

func (s *vertexSlab) reset() {
	if s.block == nil {
		return
	}
	if s.slabs == nil {
		if s.off > 0 {
			clear(s.block[:s.off])
			s.off = 0
		}
		return
	}
	for i := int32(0); i < s.slab; i++ {
		clear(s.slabs[i])
	}
	if s.off > 0 {
		clear(s.block[:s.off])
	}
	if len(s.slabs) > maxRetainedArenaSlabs {
		copy(s.slabs[:maxRetainedArenaSlabs], s.slabs[len(s.slabs)-maxRetainedArenaSlabs:])
		clear(s.slabs[maxRetainedArenaSlabs:])
		s.slabs = s.slabs[:maxRetainedArenaSlabs]
	}
	s.slab = 0
	s.off = 0
	s.block = s.slabs[0]
}

// Arena holds lazily allocated slab pools for frequent AST nodes, parser stack
// helper values, and small vertex lists.
type Arena struct {
	// Parser-stack helper values (keeps yySymType compact).
	delimited slabPool[delimited]
	tknNodes  slabPool[tknNode]
	hookLists slabPool[propertyHookList]

	// Core AST nodes.
	roots              slabPool[ast.Root]
	identifiers        slabPool[ast.Identifier]
	variables          slabPool[ast.ExprVariable]
	names              slabPool[ast.Name]
	namesFQ            slabPool[ast.NameFullyQualified]
	namesRel           slabPool[ast.NameRelative]
	arguments          slabPool[ast.Argument]
	parameters         slabPool[ast.Parameter]
	exprStmts          slabPool[ast.StmtExpression]
	propFetches        slabPool[ast.ExprPropertyFetch]
	methodCalls        slabPool[ast.ExprMethodCall]
	nullsafeMethCalls  slabPool[ast.ExprNullsafeMethodCall]
	funcCalls          slabPool[ast.ExprFunctionCall]
	constFetches       slabPool[ast.ExprConstFetch]
	classMethods       slabPool[ast.StmtClassMethod]
	scalarStrings      slabPool[ast.ScalarString]
	scalarLnumbers     slabPool[ast.ScalarLnumber]
	scalarDnumbers     slabPool[ast.ScalarDnumber]
	arrayItems         slabPool[ast.ExprArrayItem]
	arrays             slabPool[ast.ExprArray]
	assigns            slabPool[ast.ExprAssign]
	assignConcats      slabPool[ast.ExprAssignConcat]
	assignCoalesces    slabPool[ast.ExprAssignCoalesce]
	assignPluses       slabPool[ast.ExprAssignPlus]
	dimFetches         slabPool[ast.ExprArrayDimFetch]
	returns            slabPool[ast.StmtReturn]
	stmtLists          slabPool[ast.StmtStmtList]
	propLists          slabPool[ast.StmtPropertyList]
	props              slabPool[ast.StmtProperty]
	nullables          slabPool[ast.Nullable]
	unions             slabPool[ast.Union]
	brackets           slabPool[ast.ExprBrackets]
	staticCalls        slabPool[ast.ExprStaticCall]
	classConstFetches  slabPool[ast.ExprClassConstFetch]
	news               slabPool[ast.ExprNew]
	constants          slabPool[ast.StmtConstant]
	classConstLists    slabPool[ast.StmtClassConstList]
	classes            slabPool[ast.StmtClass]
	traits             slabPool[ast.StmtTrait]
	interfaces         slabPool[ast.StmtInterface]
	enums              slabPool[ast.StmtEnum]
	enumCases          slabPool[ast.EnumCase]
	traitUses          slabPool[ast.StmtTraitUse]
	functions          slabPool[ast.StmtFunction]
	namespaces         slabPool[ast.StmtNamespace]
	declares           slabPool[ast.StmtDeclare]
	useLists           slabPool[ast.StmtUseList]
	uses               slabPool[ast.StmtUse]
	attributes         slabPool[ast.Attribute]
	attrGroups         slabPool[ast.AttributeGroup]
	matchArms          slabPool[ast.MatchArm]
	matches            slabPool[ast.ExprMatch]
	ifs                slabPool[ast.StmtIf]
	elses              slabPool[ast.StmtElse]
	elseIfs            slabPool[ast.StmtElseIf]
	foreaches          slabPool[ast.StmtForeach]
	switches           slabPool[ast.StmtSwitch]
	cases              slabPool[ast.StmtCase]
	defaults           slabPool[ast.StmtDefault]
	inlineHtmls        slabPool[ast.StmtInlineHtml]
	echos              slabPool[ast.StmtEcho]
	nops               slabPool[ast.StmtNop]
	breaks             slabPool[ast.StmtBreak]
	continues          slabPool[ast.StmtContinue]
	unsets             slabPool[ast.StmtUnset]
	stmtThrows         slabPool[ast.StmtThrow]
	exprThrows         slabPool[ast.ExprThrow]
	binIdenticals      slabPool[ast.ExprBinaryIdentical]
	binNotIdenticals   slabPool[ast.ExprBinaryNotIdentical]
	binConcats         slabPool[ast.ExprBinaryConcat]
	binCoalesces       slabPool[ast.ExprBinaryCoalesce]
	binGreaterOrEquals slabPool[ast.ExprBinaryGreaterOrEqual]
	binMuls            slabPool[ast.ExprBinaryMul]
	binPluses          slabPool[ast.ExprBinaryPlus]
	boolNots           slabPool[ast.ExprBooleanNot]
	empties            slabPool[ast.ExprEmpty]
	ternaries          slabPool[ast.ExprTernary]
	postIncs           slabPool[ast.ExprPostInc]
	arrowFuncs         slabPool[ast.ExprArrowFunction]
	castStrings        slabPool[ast.ExprCastString]
	castDoubles        slabPool[ast.ExprCastDouble]
	yields             slabPool[ast.ExprYield]
	yieldFroms         slabPool[ast.ExprYieldFrom]
	vertices           vertexSlab
}

// init configures slab capacities for reusable Session parses.
func (a *Arena) init() {
	a.delimited.init(32, 512)
	a.tknNodes.init(16, 256)
	a.hookLists.init(4, 32)

	a.roots.init(1, 1)
	a.identifiers.init(64, 1024)
	a.variables.init(32, 1024)
	a.names.init(32, 1024)
	a.namesFQ.init(8, 256)
	a.namesRel.init(4, 64)
	a.arguments.init(32, 1024)
	a.parameters.init(16, 512)
	a.exprStmts.init(16, 512)
	a.propFetches.init(16, 512)
	a.methodCalls.init(16, 512)
	a.nullsafeMethCalls.init(8, 128)
	a.funcCalls.init(16, 512)
	a.constFetches.init(16, 512)
	a.classMethods.init(8, 256)
	a.scalarStrings.init(16, 512)
	a.scalarLnumbers.init(16, 512)
	a.scalarDnumbers.init(8, 128)
	a.arrayItems.init(16, 512)
	a.arrays.init(8, 256)
	a.assigns.init(16, 512)
	a.assignConcats.init(8, 256)
	a.assignCoalesces.init(4, 128)
	a.assignPluses.init(4, 128)
	a.dimFetches.init(16, 512)
	a.returns.init(16, 512)
	a.stmtLists.init(16, 512)
	a.propLists.init(8, 256)
	a.props.init(8, 256)
	a.nullables.init(8, 256)
	a.unions.init(8, 256)
	a.brackets.init(8, 256)
	a.staticCalls.init(8, 256)
	a.classConstFetches.init(8, 256)
	a.news.init(8, 256)
	a.constants.init(8, 256)
	a.classConstLists.init(8, 256)
	a.classes.init(8, 256)
	a.traits.init(4, 64)
	a.interfaces.init(4, 64)
	a.enums.init(4, 64)
	a.enumCases.init(8, 128)
	a.traitUses.init(4, 64)
	a.functions.init(8, 128)
	a.namespaces.init(2, 32)
	a.declares.init(2, 32)
	a.useLists.init(8, 128)
	a.uses.init(8, 128)
	a.attributes.init(8, 256)
	a.attrGroups.init(8, 256)
	a.matchArms.init(8, 256)
	a.matches.init(4, 128)
	a.ifs.init(8, 256)
	a.elses.init(8, 128)
	a.elseIfs.init(4, 128)
	a.foreaches.init(8, 256)
	a.switches.init(4, 64)
	a.cases.init(8, 128)
	a.defaults.init(4, 64)
	a.inlineHtmls.init(16, 256)
	a.echos.init(16, 256)
	a.nops.init(8, 128)
	a.breaks.init(8, 128)
	a.continues.init(8, 128)
	a.unsets.init(4, 64)
	a.stmtThrows.init(4, 64)
	a.exprThrows.init(4, 64)
	a.binIdenticals.init(8, 256)
	a.binNotIdenticals.init(8, 256)
	a.binConcats.init(8, 256)
	a.binCoalesces.init(8, 128)
	a.binGreaterOrEquals.init(4, 128)
	a.binMuls.init(8, 256)
	a.binPluses.init(8, 256)
	a.boolNots.init(8, 128)
	a.empties.init(4, 128)
	a.ternaries.init(8, 256)
	a.postIncs.init(4, 128)
	a.arrowFuncs.init(4, 128)
	a.castStrings.init(8, 256)
	a.castDoubles.init(4, 128)
	a.yields.init(4, 128)
	a.yieldFroms.init(8, 256)
	a.vertices.init(128, 4096)
}

// initCold configures smaller initial slabs for one-off Parser instances whose
// AST escapes Parse, minimizing cold-parse byte overhead.
func (a *Arena) initCold() {
	a.delimited.init(16, 512)
	a.tknNodes.init(8, 256)
	a.hookLists.init(2, 32)

	a.roots.init(1, 1)
	a.identifiers.init(32, 1024)
	a.variables.init(16, 512)
	a.names.init(16, 512)
	a.namesFQ.init(4, 128)
	a.namesRel.init(2, 64)
	a.arguments.init(16, 512)
	a.parameters.init(8, 256)
	a.exprStmts.init(8, 256)
	a.propFetches.init(8, 256)
	a.methodCalls.init(8, 256)
	a.nullsafeMethCalls.init(2, 64)
	a.funcCalls.init(8, 256)
	a.constFetches.init(8, 256)
	a.classMethods.init(4, 128)
	a.scalarStrings.init(8, 256)
	a.scalarLnumbers.init(8, 256)
	a.scalarDnumbers.init(2, 64)
	a.arrayItems.init(8, 256)
	a.arrays.init(4, 128)
	a.assigns.init(8, 256)
	a.assignConcats.init(4, 128)
	a.assignCoalesces.init(2, 64)
	a.assignPluses.init(2, 64)
	a.dimFetches.init(8, 256)
	a.returns.init(8, 256)
	a.stmtLists.init(8, 256)
	a.propLists.init(4, 128)
	a.props.init(4, 128)
	a.nullables.init(4, 128)
	a.unions.init(4, 128)
	a.brackets.init(4, 128)
	a.staticCalls.init(4, 128)
	a.classConstFetches.init(4, 128)
	a.news.init(4, 128)
	a.constants.init(4, 128)
	a.classConstLists.init(4, 128)
	a.classes.init(2, 128)
	a.traits.init(1, 32)
	a.interfaces.init(1, 32)
	a.enums.init(1, 32)
	a.enumCases.init(4, 128)
	a.traitUses.init(2, 32)
	a.functions.init(2, 64)
	a.namespaces.init(1, 16)
	a.declares.init(1, 16)
	a.useLists.init(4, 64)
	a.uses.init(4, 64)
	a.attributes.init(4, 128)
	a.attrGroups.init(4, 128)
	a.matchArms.init(4, 128)
	a.matches.init(2, 64)
	a.ifs.init(4, 128)
	a.elses.init(2, 64)
	a.elseIfs.init(2, 64)
	a.foreaches.init(4, 128)
	a.switches.init(2, 32)
	a.cases.init(4, 128)
	a.defaults.init(2, 32)
	a.inlineHtmls.init(8, 256)
	a.echos.init(8, 256)
	a.nops.init(4, 128)
	a.breaks.init(4, 64)
	a.continues.init(4, 64)
	a.unsets.init(2, 64)
	a.stmtThrows.init(2, 64)
	a.exprThrows.init(2, 64)
	a.binIdenticals.init(4, 128)
	a.binNotIdenticals.init(4, 128)
	a.binConcats.init(4, 128)
	a.binCoalesces.init(4, 128)
	a.binGreaterOrEquals.init(2, 64)
	a.binMuls.init(4, 128)
	a.binPluses.init(4, 128)
	a.boolNots.init(4, 128)
	a.empties.init(2, 64)
	a.ternaries.init(4, 128)
	a.postIncs.init(2, 64)
	a.arrowFuncs.init(2, 64)
	a.castStrings.init(4, 128)
	a.castDoubles.init(2, 64)
	a.yields.init(2, 64)
	a.yieldFroms.init(4, 128)
	a.vertices.init(64, 2048)
}

func (a *Arena) reset() {
	a.delimited.reset()
	a.tknNodes.reset()
	a.hookLists.reset()

	a.roots.reset()
	a.identifiers.reset()
	a.variables.reset()
	a.names.reset()
	a.namesFQ.reset()
	a.namesRel.reset()
	a.arguments.reset()
	a.parameters.reset()
	a.exprStmts.reset()
	a.propFetches.reset()
	a.methodCalls.reset()
	a.nullsafeMethCalls.reset()
	a.funcCalls.reset()
	a.constFetches.reset()
	a.classMethods.reset()
	a.scalarStrings.reset()
	a.scalarLnumbers.reset()
	a.scalarDnumbers.reset()
	a.arrayItems.reset()
	a.arrays.reset()
	a.assigns.reset()
	a.assignConcats.reset()
	a.assignCoalesces.reset()
	a.assignPluses.reset()
	a.dimFetches.reset()
	a.returns.reset()
	a.stmtLists.reset()
	a.propLists.reset()
	a.props.reset()
	a.nullables.reset()
	a.unions.reset()
	a.brackets.reset()
	a.staticCalls.reset()
	a.classConstFetches.reset()
	a.news.reset()
	a.constants.reset()
	a.classConstLists.reset()
	a.classes.reset()
	a.traits.reset()
	a.interfaces.reset()
	a.enums.reset()
	a.enumCases.reset()
	a.traitUses.reset()
	a.functions.reset()
	a.namespaces.reset()
	a.declares.reset()
	a.useLists.reset()
	a.uses.reset()
	a.attributes.reset()
	a.attrGroups.reset()
	a.matchArms.reset()
	a.matches.reset()
	a.ifs.reset()
	a.elses.reset()
	a.elseIfs.reset()
	a.foreaches.reset()
	a.switches.reset()
	a.cases.reset()
	a.defaults.reset()
	a.inlineHtmls.reset()
	a.echos.reset()
	a.nops.reset()
	a.breaks.reset()
	a.continues.reset()
	a.unsets.reset()
	a.stmtThrows.reset()
	a.exprThrows.reset()
	a.binIdenticals.reset()
	a.binNotIdenticals.reset()
	a.binConcats.reset()
	a.binCoalesces.reset()
	a.binGreaterOrEquals.reset()
	a.binMuls.reset()
	a.binPluses.reset()
	a.boolNots.reset()
	a.empties.reset()
	a.ternaries.reset()
	a.postIncs.reset()
	a.arrowFuncs.reset()
	a.castStrings.reset()
	a.castDoubles.reset()
	a.yields.reset()
	a.yieldFroms.reset()
	a.vertices.reset()
}
