package analysis

import "math"

// Saliency and subject focus.
//
// The saliency map is a center-surround color contrast in OKLab (Itti-style
// with box-approximated Gaussians, plus the frequency-tuned global term of
// Achanta et al. 2009) on a 128 px wide copy of the image:
//
//	S(p) = |c(p) - s1(p)| + |c(p) - s2(p)| + 0.5 |c(p) - mean|
//
// where c is the image blurred with radius 1, s1/s2 are surrounds with
// radius w/16 and w/6 and |.| is the OKLab Euclidean distance. Uniform
// backgrounds score ~0, a subject that pops out of its surroundings scores
// high, busy textures score everywhere.
//
// SubjectFocus is the share of saliency mass inside the best window that
// covers 25% of the frame (three shapes: square-ish, portrait, landscape),
// rescaled so 0.25 (mass spread evenly) -> 0 and >= 0.65 -> 1:
// focus = clamp((best - 0.25) / 0.40). Measured on 28 real thumbnails:
// busy collages and split layouts (text block + face) 0.06-0.25, one
// clear subject on a calm or blurred background 0.45-0.6.
const (
	salWidth = 128
	salArea  = 0.25
	salRange = 0.40
)

// saliency returns the saliency map and its size.
func (f *frame) saliency() ([]float32, int, int) {
	sw := min(salWidth, f.w)
	sh := max(1, int(math.Round(float64(f.h)*float64(sw)/float64(f.w))))
	s := f.resize(sw, sh)
	n := sw * sh
	L, A, B := make([]float32, n), make([]float32, n), make([]float32, n)
	var mL, mA, mB float64
	for i := 0; i < n; i++ {
		l, a, b := linearToOKLab(srgbToLinear(s.r[i]), srgbToLinear(s.g[i]), srgbToLinear(s.b[i]))
		L[i], A[i], B[i] = float32(l), float32(a), float32(b)
		mL += l
		mA += a
		mB += b
	}
	mL, mA, mB = mL/float64(n), mA/float64(n), mB/float64(n)
	blur := func(r int) ([]float32, []float32, []float32) {
		return boxBlur2(L, sw, sh, r), boxBlur2(A, sw, sh, r), boxBlur2(B, sw, sh, r)
	}
	cL, cA, cB := blur(1)
	s1L, s1A, s1B := blur(max(2, sw/16))
	s2L, s2A, s2B := blur(max(3, sw/6))
	sal := make([]float32, n)
	for i := 0; i < n; i++ {
		d1 := dist3(cL[i]-s1L[i], cA[i]-s1A[i], cB[i]-s1B[i])
		d2 := dist3(cL[i]-s2L[i], cA[i]-s2A[i], cB[i]-s2B[i])
		dg := dist3(cL[i]-float32(mL), cA[i]-float32(mA), cB[i]-float32(mB))
		sal[i] = d1 + d2 + 0.5*dg
	}
	return sal, sw, sh
}

func dist3(a, b, c float32) float32 {
	return float32(math.Sqrt(float64(a*a + b*b + c*c)))
}

// subjectFocus computes the focus score (see package comment above).
func (f *frame) subjectFocus() float64 {
	sal, w, h := f.saliency()
	if w < 4 || h < 4 {
		return 0
	}
	stride := w + 1
	integral := make([]float64, (w+1)*(h+1))
	var total float64
	for y := 0; y < h; y++ {
		var row float64
		for x := 0; x < w; x++ {
			row += float64(sal[y*w+x])
			integral[(y+1)*stride+x+1] = integral[y*stride+x+1] + row
		}
		total += row
	}
	if total <= 1e-9 {
		return 0
	}
	best := 0.0
	for _, shape := range [][2]float64{{0.5, 0.5}, {0.35, 0.714}, {0.714, 0.35}} {
		ww := max(1, int(math.Round(shape[0]*float64(w))))
		wh := max(1, int(math.Round(shape[1]*float64(h))))
		for y := 0; y+wh <= h; y += 2 {
			for x := 0; x+ww <= w; x += 2 {
				m := integral[(y+wh)*stride+x+ww] - integral[y*stride+x+ww] - integral[(y+wh)*stride+x] + integral[y*stride+x]
				best = math.Max(best, m)
			}
		}
	}
	return clamp01((best/total - salArea) / salRange)
}

// boxBlur2 applies two passes of a separable box blur of radius r (an
// approximation of a Gaussian with sigma ~ r*0.8) with clamped edges.
func boxBlur2(src []float32, w, h, r int) []float32 {
	a := make([]float32, len(src))
	b := make([]float32, len(src))
	copy(a, src)
	for pass := 0; pass < 2; pass++ {
		boxH(a, b, w, h, r)
		boxV(b, a, w, h, r)
	}
	return a
}

func boxH(src, dst []float32, w, h, r int) {
	k := 1 / float32(2*r+1)
	for y := 0; y < h; y++ {
		row := src[y*w : y*w+w]
		var acc float32
		for x := -r; x <= r; x++ {
			acc += row[min(max(x, 0), w-1)]
		}
		for x := 0; x < w; x++ {
			dst[y*w+x] = acc * k
			acc += row[min(x+r+1, w-1)] - row[max(x-r, 0)]
		}
	}
}

func boxV(src, dst []float32, w, h, r int) {
	k := 1 / float32(2*r+1)
	for x := 0; x < w; x++ {
		var acc float32
		for y := -r; y <= r; y++ {
			acc += src[min(max(y, 0), h-1)*w+x]
		}
		for y := 0; y < h; y++ {
			dst[y*w+x] = acc * k
			acc += src[min(y+r+1, h-1)*w+x] - src[max(y-r, 0)*w+x]
		}
	}
}
