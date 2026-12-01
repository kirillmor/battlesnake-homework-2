package main

import "math/bits"

// boardSquares stores a row-major 11-by-11 board in two words.
type boardSquares struct {
	low, high uint64
}

var (
	duelBoard     = boardSquares{low: ^uint64(0), high: 1<<(duelCells-64) - 1}
	duelLeftEdge  = duelColumn(0)
	duelRightEdge = duelColumn(duelSize - 1)
)

func duelColumn(column int) (squares boardSquares) {
	for row := range duelSize {
		squares.add(row*duelSize + column)
	}
	return squares
}

func (b *boardSquares) add(cell int) {
	if cell < 64 {
		b.low |= uint64(1) << cell
	} else {
		b.high |= uint64(1) << (cell - 64)
	}
}

func (b boardSquares) or(other boardSquares) boardSquares {
	return boardSquares{b.low | other.low, b.high | other.high}
}

func (b boardSquares) and(other boardSquares) boardSquares {
	return boardSquares{b.low & other.low, b.high & other.high}
}

func (b boardSquares) without(other boardSquares) boardSquares {
	return boardSquares{b.low &^ other.low, b.high &^ other.high}
}

func (b boardSquares) empty() bool { return b.low == 0 && b.high == 0 }
func (b boardSquares) count() int  { return bits.OnesCount64(b.low) + bits.OnesCount64(b.high) }

func (b boardSquares) has(cell int) bool {
	if cell < 64 {
		return b.low&(uint64(1)<<cell) != 0
	}
	return b.high&(uint64(1)<<(cell-64)) != 0
}

func (b boardSquares) adjacent() boardSquares {
	west, east := b.without(duelLeftEdge), b.without(duelRightEdge)
	west = boardSquares{west.low>>1 | west.high<<63, west.high >> 1}
	east = boardSquares{east.low << 1, east.high<<1 | east.low>>63}
	north := boardSquares{b.low << duelSize, b.high<<duelSize | b.low>>(64-duelSize)}
	south := boardSquares{b.low>>duelSize | b.high<<(64-duelSize), b.high >> duelSize}
	return west.or(east).or(north).or(south)
}

func (b *boardSquares) remove(cell int) {
	if cell < 64 {
		b.low &^= uint64(1) << cell
	} else {
		b.high &^= uint64(1) << (cell - 64)
	}
}
