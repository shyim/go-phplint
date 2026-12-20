package position

// DefaultBlockSize is the first slab. Full slabs grow up to maxBlockSize;
// pointers into earlier slabs stay valid.
const (
	DefaultBlockSize = 32
	maxBlockSize     = 4096
	inlineSlabs      = 4
	maxRetainedSlabs = 16
)

type Pool struct {
	slabBuf [inlineSlabs][]Position
	slabs   [][]Position
	block   []Position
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
		block: make([]Position, blockSize),
	}
	p.slabBuf[0] = p.block
	p.slabs = p.slabBuf[:1]
	return p
}

func (p *Pool) Get() *Position {
	if p.off == len(p.block) {
		return p.getSlow()
	}
	pos := &p.block[p.off]
	p.off++
	return pos
}

func (p *Pool) getSlow() *Position {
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
	blk := make([]Position, next)
	p.slabs = append(p.slabs, blk)
	p.slab = len(p.slabs) - 1
	p.block = blk
	p.off = 1
	return &blk[0]
}

// Reset rewinds the pool for reuse while keeping up to maxRetainedSlabs slabs.
func (p *Pool) Reset() {
	for i := 0; i < p.slab; i++ {
		clear(p.slabs[i])
	}
	if p.off > 0 {
		clear(p.block[:p.off])
	}
	if len(p.slabs) > maxRetainedSlabs {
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
