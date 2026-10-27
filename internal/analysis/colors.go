package analysis

import (
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
)

// ColorShare is one dominant color and its share of the image (0-1).
type ColorShare struct {
	Hex   string  `json:"hex"`
	Share float64 `json:"share"`
}

const (
	kmeansK        = 5
	kmeansWidth    = 96 // sample grid width (96x54 for 16:9)
	kmeansIter     = 20
	kmeansMergeDE  = 0.04  // OKLab distance under which two clusters are merged
	kmeansMinShare = 0.015 // clusters smaller than this are dropped
)

func srgbToLinear(v float32) float64 {
	c := float64(v)
	if c <= 0.04045 {
		return c / 12.92
	}
	return math.Pow((c+0.055)/1.055, 2.4)
}

func linearToSRGB(c float64) float64 {
	if c <= 0.0031308 {
		return 12.92 * c
	}
	return 1.055*math.Pow(c, 1/2.4) - 0.055
}

// linearToOKLab converts linear sRGB to OKLab (Ottosson 2020).
func linearToOKLab(r, g, b float64) (L, A, B float64) {
	l := math.Cbrt(0.4122214708*r + 0.5363325363*g + 0.0514459929*b)
	m := math.Cbrt(0.2119034982*r + 0.6806995451*g + 0.1073969566*b)
	s := math.Cbrt(0.0883024619*r + 0.2817188376*g + 0.6299787005*b)
	return 0.2104542553*l + 0.7936177850*m - 0.0040720468*s,
		1.9779984951*l - 2.4285922050*m + 0.4505937099*s,
		0.0259040371*l + 0.7827717662*m - 0.8086757660*s
}

// okLabToLinear converts OKLab back to linear sRGB.
func okLabToLinear(L, A, B float64) (r, g, b float64) {
	l := L + 0.3963377774*A + 0.2158037573*B
	m := L - 0.1055613458*A - 0.0638541728*B
	s := L - 0.0894841775*A - 1.2914855480*B
	l, m, s = l*l*l, m*m*m, s*s*s
	return 4.0767416621*l - 3.3077115913*m + 0.2309699292*s,
		-1.2684380046*l + 2.6097574011*m - 0.3413193965*s,
		-0.0041960863*l - 0.7034186147*m + 1.7076147010*s
}

func okLabHex(L, A, B float64) string {
	r, g, b := okLabToLinear(L, A, B)
	to8 := func(c float64) int { return int(math.Round(clamp01(linearToSRGB(clamp01(c))) * 255)) }
	return fmt.Sprintf("#%02x%02x%02x", to8(r), to8(g), to8(b))
}

// dominantColors clusters the image colors with k-means (k=5, k-means++
// seeding with a fixed seed, so results are deterministic) in OKLab and
// returns the cluster centers ordered by share. Near-identical clusters are
// merged and clusters under 1.5% of the pixels dropped, so flat images
// return fewer than k colors.
func (f *frame) dominantColors(k int) []ColorShare {
	sw := min(kmeansWidth, f.w)
	sh := max(1, int(math.Round(float64(f.h)*float64(sw)/float64(f.w))))
	s := f.resize(sw, sh)
	n := sw * sh
	pts := make([][3]float64, n)
	for i := 0; i < n; i++ {
		L, A, B := linearToOKLab(srgbToLinear(s.r[i]), srgbToLinear(s.g[i]), srgbToLinear(s.b[i]))
		pts[i] = [3]float64{L, A, B}
	}
	if k > n {
		k = n
	}
	d2 := func(a, b [3]float64) float64 {
		x, y, z := a[0]-b[0], a[1]-b[1], a[2]-b[2]
		return x*x + y*y + z*z
	}
	rng := rand.New(rand.NewPCG(0x6b6c656f, 0x73)) // fixed seed: deterministic output
	centers := [][3]float64{pts[rng.IntN(n)]}
	minD := make([]float64, n)
	for i := range pts {
		minD[i] = d2(pts[i], centers[0])
	}
	for len(centers) < k {
		var sum float64
		for _, d := range minD {
			sum += d
		}
		if sum <= 1e-12 {
			break // all remaining points coincide with a center
		}
		t := rng.Float64() * sum
		pick := n - 1
		for i, d := range minD {
			t -= d
			if t <= 0 {
				pick = i
				break
			}
		}
		c := pts[pick]
		centers = append(centers, c)
		for i := range pts {
			minD[i] = math.Min(minD[i], d2(pts[i], c))
		}
	}
	assign := make([]int, n)
	for i := range assign {
		assign[i] = -1
	}
	counts := make([]int, len(centers))
	for iter := 0; iter < kmeansIter; iter++ {
		changed := false
		for i, p := range pts {
			best, bd := 0, math.MaxFloat64
			for c := range centers {
				if d := d2(p, centers[c]); d < bd {
					best, bd = c, d
				}
			}
			if assign[i] != best {
				assign[i] = best
				changed = true
			}
		}
		sums := make([][3]float64, len(centers))
		for c := range counts {
			counts[c] = 0
		}
		for i, p := range pts {
			c := assign[i]
			counts[c]++
			sums[c][0] += p[0]
			sums[c][1] += p[1]
			sums[c][2] += p[2]
		}
		for c := range centers {
			if counts[c] > 0 {
				centers[c] = [3]float64{sums[c][0] / float64(counts[c]), sums[c][1] / float64(counts[c]), sums[c][2] / float64(counts[c])}
			}
		}
		if !changed {
			break
		}
	}
	type cl struct {
		c [3]float64
		n int
	}
	var cls []cl
	for c := range centers {
		if counts[c] > 0 {
			cls = append(cls, cl{centers[c], counts[c]})
		}
	}
	sort.Slice(cls, func(i, j int) bool { return cls[i].n > cls[j].n })
	// Merge near-duplicates into the bigger cluster (weighted mean).
	var merged []cl
	for _, c := range cls {
		done := false
		for i := range merged {
			if math.Sqrt(d2(merged[i].c, c.c)) < kmeansMergeDE {
				m := &merged[i]
				t := float64(m.n + c.n)
				for j := 0; j < 3; j++ {
					m.c[j] = (m.c[j]*float64(m.n) + c.c[j]*float64(c.n)) / t
				}
				m.n += c.n
				done = true
				break
			}
		}
		if !done {
			merged = append(merged, c)
		}
	}
	sort.Slice(merged, func(i, j int) bool { return merged[i].n > merged[j].n })
	out := make([]ColorShare, 0, len(merged))
	for i, c := range merged {
		if i > 0 && float64(c.n) < kmeansMinShare*float64(n) {
			continue // anti-aliasing blends at edges, not a color of the design
		}
		out = append(out, ColorShare{Hex: okLabHex(c.c[0], c.c[1], c.c[2]), Share: round4(float64(c.n) / float64(n))})
	}
	return out
}
