// Package qr draws a text, such as the address of a page, as a QR code for the camera of a
// phone. [Size] says how much room that takes, and [Lines] draws it.
//
// It has what an address needs and no more. The text is held as bytes: the denser ways of
// writing digits and capitals do not help an address, which mixes them. Of the four levels
// of error correction it uses the two lowest, because a screen is neither torn nor dirty.
// It knows the sizes, called versions, 1 to 20: up to 858 bytes in 97 x 97 modules, the small
// squares of a code. A longer text has no code here, for hardly any terminal has room for one.
//
// A text that is not ASCII is held as UTF-8. The code does not say so, as is usual, and a reader
// has to guess: write the letters of an address as %C3%A9 to be sure.
//
// The names and numbers are those of the standard, ISO/IEC 18004.
package qr

const maxVersion = 20

// The levels of error correction, as a code writes them. M repairs 15% of a code, L 7%.
const (
	levelL = 1
	levelM = 0
)

// format is a version with a level, and how the bytes of such a code are divided: into
// blocks, each with ecc bytes that correct it.
type format struct {
	version, level int
	ecc, blocks    int
}

// newFormat looks the division up in the standard's table of error correction.
func newFormat(version, level int) format {
	table := [maxVersion][2]int{{10, 1}, {16, 1}, {26, 1}, {18, 2}, {24, 2}, {16, 4}, {18, 4}, {22, 4}, {22, 5}, {26, 5},
		{30, 5}, {22, 8}, {22, 9}, {24, 9}, {24, 10}, {28, 10}, {28, 11}, {26, 13}, {26, 14}, {26, 16}}
	if level == levelL {
		table = [maxVersion][2]int{{7, 1}, {10, 1}, {15, 1}, {20, 1}, {26, 1}, {18, 2}, {20, 2}, {24, 2}, {30, 2}, {18, 4},
			{20, 4}, {24, 4}, {26, 4}, {30, 4}, {22, 6}, {24, 6}, {28, 6}, {30, 6}, {28, 7}, {28, 8}}
	}
	row := table[version-1]
	return format{version: version, level: level, ecc: row[0], blocks: row[1]}
}

// pick returns the smallest version for a text of n bytes, with the better level when that
// costs no room. ok is false when there is nothing to draw or too much of it.
func pick(n int) (f format, ok bool) {
	for version := 1; version <= maxVersion && n > 0; version++ {
		for _, level := range []int{levelM, levelL} {
			f := newFormat(version, level)
			if 4+f.lengthBits()+8*n <= 8*f.data() {
				return f, true
			}
		}
	}
	return format{}, false
}

// size is how many modules the code is wide, and high.
func (f format) size() int { return 17 + 4*f.version }

// lengthBits is how many bits say how long the text is.
func (f format) lengthBits() int {
	if f.version < 10 {
		return 8
	}
	return 16
}

// total is how many bytes the code holds, correcting ones included: a module for each bit
// but for the fixed patterns and the lines with the format and the version.
func (f format) total() int {
	free := f.size()*f.size() - 3*8*8 - 2*(f.size()-16) - 2*15 - 1
	if n := len(f.alignment()); n > 0 {
		free -= 25 * (n*n - 3)  // all but the three corners have a small square
		free += 5 * 2 * (n - 2) // of which some lie on the lines of the timing pattern
	}
	if f.version >= 7 {
		free -= 2 * 18
	}
	return free / 8
}

// data is how many of the bytes hold the text.
func (f format) data() int { return f.total() - f.blocks*f.ecc }

// alignment returns the rows, and the columns, that the small squares are centred on.
func (f format) alignment() []int {
	if f.version == 1 {
		return nil
	}
	// Evenly spaced from the right, by an even number; the first gap takes what is left over.
	gaps := f.version/7 + 1
	last := f.size() - 7
	step := (last - 6 + 2*gaps - 1) / (2 * gaps) * 2
	at := make([]int, gaps+1)
	at[0] = 6
	for i := range gaps {
		at[gaps-i] = last - i*step
	}
	return at
}

// codewords returns all bytes of the code for text, in the order in which they are drawn.
func (f format) codewords(text string) []byte {
	data := f.payload(text)
	gen := generator(f.ecc)
	n := len(data) / f.blocks
	short := f.blocks - len(data)%f.blocks // so many have only n bytes, the others one more
	var blocks, checks [][]byte
	for i := range f.blocks {
		if i == short {
			n++
		}
		blocks, checks = append(blocks, data[:n]), append(checks, remainder(data[:n], gen))
		data = data[n:]
	}
	return append(interleave(blocks), interleave(checks)...)
}

// payload is the text with its kind and length in front, filled up to all the data bytes.
func (f format) payload(text string) []byte {
	var b bits
	b.write(0b0100, 4) // the text is bytes
	b.write(len(text), f.lengthBits())
	for _, c := range []byte(text) {
		b.write(int(c), 8)
	}
	n := f.data()
	b.write(0, min(4, 8*n-b.n)) // the end, where there is room for it
	b.write(0, (8-b.n%8)%8)
	for fill := 0xEC; len(b.bytes) < n; fill ^= 0xEC ^ 0x11 {
		b.write(fill, 8)
	}
	return b.bytes
}

// interleave takes a byte of each block in turn, so that damage in one place is a little
// damage to each block.
func interleave(blocks [][]byte) []byte {
	var out []byte
	for i := range blocks[len(blocks)-1] {
		for _, b := range blocks {
			if i < len(b) {
				out = append(out, b[i])
			}
		}
	}
	return out
}

// bits is a row of bits being written.
type bits struct {
	bytes []byte
	n     int
}

// write adds the lowest n bits of v, the highest of them first.
func (b *bits) write(v, n int) {
	for i := n - 1; i >= 0; i-- {
		if b.n%8 == 0 {
			b.bytes = append(b.bytes, 0)
		}
		b.bytes[len(b.bytes)-1] |= byte(v>>i&1) << (7 - b.n%8)
		b.n++
	}
}

// The correcting bytes are a Reed-Solomon code: the remainder of the data, taken as the
// factors of a polynomial, divided by a generator. The factors are elements of a field of
// 256, in which adding is ^ and multiplying is mul.

// mul multiplies two elements of the field, whose modulus is x^8 + x^4 + x^3 + x^2 + 1.
func mul(x, y byte) byte {
	var z int
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x11D ^ int(y>>i&1)*int(x)
	}
	return byte(z)
}

// generator returns (x-1)(x-2)(x-4)... with n such terms, highest factor first, without
// the leading 1.
func generator(n int) []byte {
	g := make([]byte, n)
	g[n-1] = 1
	root := byte(1)
	for range n {
		for i := range g {
			g[i] = mul(g[i], root)
			if i+1 < n {
				g[i] ^= g[i+1]
			}
		}
		root = mul(root, 2)
	}
	return g
}

// remainder divides data by the generator gen and returns what is left.
func remainder(data, gen []byte) []byte {
	rest := make([]byte, len(gen)+1) // the last one stays 0: it is what moves in
	for _, b := range data {
		factor := b ^ rest[0]
		for i, g := range gen {
			rest[i] = rest[i+1] ^ mul(g, factor)
		}
	}
	return rest[:len(gen)]
}
