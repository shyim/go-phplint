package token

// DefaultBlockSize is the first slab. Later slabs double up to maxBlockSize so
// small files do not over-allocate and large files do not allocate unbounded slabs.
const (
	DefaultBlockSize = 32
	maxBlockSize     = 4096
	inlineSlabs      = 4
	maxRetainedSlabs = 16
)

type Pool struct {
	slabBuf [inlineSlabs][]Token
	slabs   [][]Token
	block   []Token
	slab    int
	off     int
}

func NewPool(blockSize int) *Pool {
	if blockSize < 1 {
		blockSize = DefaultBlockSize
	}
	if blockSize > maxBlockSize {
		blockSize = maxBlockSize
	}
	p := &Pool{
		block: make([]Token, blockSize),
	}
	p.slabBuf[0] = p.block
	p.slabs = p.slabBuf[:1]
	return p
}

func (p *Pool) Get() *Token {
	if p.off == len(p.block) {
		return p.getSlow()
	}
	t := &p.block[p.off]
	p.off++
	return t
}

func (p *Pool) getSlow() *Token {
	if p.slab+1 < len(p.slabs) {
		p.slab++
		p.block = p.slabs[p.slab]
		p.off = 1
		return &p.block[0]
	}
	next := len(p.block) * 2
	if next < DefaultBlockSize {
		next = DefaultBlockSize
	}
	if next > maxBlockSize {
		next = maxBlockSize
	}
	blk := make([]Token, next)
	p.slabs = append(p.slabs, blk)
	p.slab = len(p.slabs) - 1
	p.block = blk
	p.off = 1
	return &blk[0]
}

// Reset clears all tokens handed out since the last Reset and rewinds the pool
// for reuse without discarding the retained slabs.
func (p *Pool) Reset() {
	for i := 0; i < p.slab; i++ {
		clear(p.slabs[i])
	}
	if p.off > 0 {
		clear(p.block[:p.off])
	}
	if len(p.slabs) > maxRetainedSlabs {
		// Retain the largest slabs so steady-state reuse avoids small-slab churn.
		copy(p.slabs[:maxRetainedSlabs], p.slabs[len(p.slabs)-maxRetainedSlabs:])
		clear(p.slabs[maxRetainedSlabs:])
		p.slabs = p.slabs[:maxRetainedSlabs]
	}
	p.slab = 0
	p.off = 0
	if len(p.slabs) > 0 {
		p.block = p.slabs[0]
	}
}
