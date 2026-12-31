package qr

import "math"

// grid is a code being drawn.
type grid struct {
	size  int
	dark  [][]bool // by row and column
	fixed [][]bool // part of a pattern, where no data goes and which no mask changes
}

// modules returns the code for text, true for dark, without the light border around it, or
// nil when there is no code for it.
func modules(text string) [][]bool {
	f, ok := pick(len(text))
	if !ok {
		return nil
	}
	g := newGrid(f, f.codewords(text))
	best, least := 0, math.MaxInt
	for mask := range 8 {
		g.mask(f.level, mask)
		if p := g.penalty(); p < least {
			best, least = mask, p
		}
		g.mask(f.level, mask) // the second time takes it off again
	}
	g.mask(f.level, best)
	return g.dark
}

// newGrid draws the patterns and the data. Without a mask it is not a code yet.
func newGrid(f format, codewords []byte) *grid {
	g := &grid{size: f.size()}
	for range g.size {
		g.dark, g.fixed = append(g.dark, make([]bool, g.size)), append(g.fixed, make([]bool, g.size))
	}
	far := g.size - 4
	for _, at := range [][2]int{{3, 3}, {3, far}, {far, 3}} { // the large squares, and light around them
		g.square(at[0], at[1], 4, func(ring int) bool { return ring != 2 && ring != 4 })
	}
	centers := f.alignment()
	for _, y := range centers {
		for _, x := range centers {
			if !g.fixed[y][x] { // no large square there
				g.square(y, x, 2, func(ring int) bool { return ring != 1 })
			}
		}
	}
	for i := 8; i < g.size-8; i++ { // the timing pattern, for counting rows and columns
		g.fix(6, i, i%2 == 0)
		g.fix(i, 6, i%2 == 0)
	}
	g.version(f.version)
	g.format(f.level, 0) // takes its place; the mask writes it again
	g.fill(codewords)
	return g
}

// fix sets a module that belongs to a pattern. One outside the code is left out.
func (g *grid) fix(y, x int, dark bool) {
	if y >= 0 && x >= 0 && y < g.size && x < g.size {
		g.dark[y][x], g.fixed[y][x] = dark, true
	}
}

// square draws rings around a centre, out to the one that is reach modules away.
func (g *grid) square(y, x, reach int, dark func(ring int) bool) {
	for dy := -reach; dy <= reach; dy++ {
		for dx := -reach; dx <= reach; dx++ {
			g.fix(y+dy, x+dx, dark(max(dy, -dy, dx, -dx)))
		}
	}
}

// format writes the level and the mask twice, around the first corner and at the two others,
// with ten bits that correct them.
func (g *grid) format(level, mask int) {
	v := level<<3 | mask
	v = (v<<10 | rest(v, 10, 0x537)) ^ 0x5412
	for i := range 15 {
		dark := v>>i&1 == 1
		switch { // down the ninth column and back along the ninth row, past the timing pattern
		case i < 6:
			g.fix(i, 8, dark)
		case i < 8:
			g.fix(i+1, 8, dark)
		case i == 8:
			g.fix(8, 7, dark)
		default:
			g.fix(8, 14-i, dark)
		}
		if i < 8 {
			g.fix(8, g.size-1-i, dark)
		} else {
			g.fix(g.size-15+i, 8, dark)
		}
	}
	g.fix(g.size-8, 8, true)
}

// version writes the version of a large code twice, with twelve bits that correct it.
func (g *grid) version(version int) {
	if version < 7 {
		return
	}
	v := version<<12 | rest(version, 12, 0x1F25)
	for i := range 18 {
		a, b := i/3, g.size-11+i%3
		g.fix(a, b, v>>i&1 == 1)
		g.fix(b, a, v>>i&1 == 1)
	}
}

// rest divides v, followed by n zero bits, by a polynomial of n+1 bits and returns what is
// left.
func rest(v, n, by int) int {
	for range n {
		v = v<<1 ^ v>>(n-1)*by
	}
	return v & (1<<n - 1)
}

// fill puts the data into the free modules, two columns at a time from the right, up and
// down in turn. Modules that are left over stay light.
func (g *grid) fill(data []byte) {
	n, up := 0, true
	for right := g.size - 1; right > 0; right -= 2 {
		if right == 6 { // the column of the timing pattern does not count
			right--
		}
		for i := range g.size {
			y := i
			if up {
				y = g.size - 1 - i
			}
			for x := right; x > right-2; x-- {
				if !g.fixed[y][x] && n < 8*len(data) {
					g.dark[y][x] = data[n/8]>>(7-n%8)&1 == 1
					n++
				}
			}
		}
		up = !up
	}
}

// mask turns over the modules of data that the pattern of that number picks, and says so in
// the code. It breaks up areas of one kind, which are hard to read.
func (g *grid) mask(level, mask int) {
	for y := range g.size {
		for x := range g.size {
			if !g.fixed[y][x] && picks(mask, y, x) {
				g.dark[y][x] = !g.dark[y][x]
			}
		}
	}
	g.format(level, mask)
}

func picks(mask, y, x int) bool {
	switch mask {
	case 0:
		return (y+x)%2 == 0
	case 1:
		return y%2 == 0
	case 2:
		return x%3 == 0
	case 3:
		return (y+x)%3 == 0
	case 4:
		return (y/2+x/3)%2 == 0
	case 5:
		return y*x%2+y*x%3 == 0
	case 6:
		return (y*x%2+y*x%3)%2 == 0
	default:
		return ((y+x)%2+y*x%3)%2 == 0
	}
}

// penalty is how hard the code is to read, by the four rules of the standard: runs of five
// or more, blocks of two by two, what looks like a large square, and too much of one kind.
func (g *grid) penalty() int {
	total, dark := 0, 0
	for i := range g.size {
		for _, across := range []bool{true, false} {
			run, last := 0, 0 // last is the last eleven modules, as bits
			for j := range g.size {
				bit := 0
				if across && g.dark[i][j] || !across && g.dark[j][i] {
					bit = 1
				}
				if j > 0 && bit == last&1 {
					run++
				} else {
					run = 1
				}
				switch {
				case run == 5:
					total += 3
				case run > 5:
					total++
				}
				last = last<<1&0x7FF | bit
				if j >= 10 && (last == 0b10111010000 || last == 0b00001011101) {
					total += 40
				}
				if across {
					dark += bit
				}
			}
		}
	}
	for y := range g.size - 1 {
		row, below := g.dark[y], g.dark[y+1]
		for x := range g.size - 1 {
			if row[x] == row[x+1] && below[x] == below[x+1] && row[x] == below[x] {
				total += 3
			}
		}
	}
	all := g.size * g.size
	return total + 10*(max(20*dark-10*all, 10*all-20*dark)/all)
}
