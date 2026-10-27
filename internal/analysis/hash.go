package analysis

import (
	"fmt"
	"image"
	"math/bits"
	"strconv"
	"strings"
)

// dHash computes the 64-bit difference hash of a frame: the luma is area
// averaged to 9x8 and bit (row*8+col) is set when a cell is brighter than its
// right neighbour. Robust to scaling, JPEG re-encoding and small color shifts.
func (f *frame) dHash() uint64 {
	s := f.resize(9, 8)
	var h uint64
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			h <<= 1
			if s.y[y*9+x] > s.y[y*9+x+1] {
				h |= 1
			}
		}
	}
	return h
}

func formatHash(h uint64) string { return fmt.Sprintf("%016x", h) }

func parseHash(s string) (uint64, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || len(s) > 16 {
		return 0, false
	}
	v, err := strconv.ParseUint(s, 16, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

// DHash returns the 64-bit difference hash (16 hex chars) of an image.
func DHash(img image.Image) string {
	b := img.Bounds()
	if b.Empty() {
		return formatHash(0)
	}
	return formatHash(workFrame(img).dHash())
}

// HashDistance is the Hamming distance of two hex dHashes (0-64). Invalid or
// empty hashes are maximally distant (64).
func HashDistance(a, b string) int {
	x, ok1 := parseHash(a)
	y, ok2 := parseHash(b)
	if !ok1 || !ok2 {
		return 64
	}
	return bits.OnesCount64(x ^ y)
}

// Similarity of two dHashes, 0-1 (1 = identical, ~0.5 = unrelated images).
func Similarity(a, b string) float64 {
	return 1 - float64(HashDistance(a, b))/64
}
