package analysis

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"  // register GIF (first frame)
	_ "image/jpeg" // register JPEG
	_ "image/png"  // register PNG

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp" // register WebP
)

// Decoding limits protect against decompression bombs.
const (
	maxImageBytes  = 32 << 20 // encoded size
	maxImagePixels = 80 << 20 // ~80 megapixels
	maxImageSide   = 20000    // pixels on one side
	workWidth      = 480      // analysis width for most metrics
	workHeightMax  = 480      // cap for very tall images (portrait uploads)
	lumaR, lumaG   = 0.299, 0.587
	lumaB          = 0.114
	inv255         = 1.0 / 255.0
)

// ErrImageTooLarge is returned when an image exceeds the decoding limits.
var ErrImageTooLarge = errors.New("analysis: image too large")

// DecodeImage decodes a JPEG, PNG, WebP or GIF (first frame) image after a
// size check of its header. It never panics on corrupt input.
func DecodeImage(b []byte) (img image.Image, format string, err error) {
	if len(b) == 0 {
		return nil, "", errors.New("analysis: empty image data")
	}
	if len(b) > maxImageBytes {
		return nil, "", fmt.Errorf("%w: %d bytes", ErrImageTooLarge, len(b))
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return nil, "", fmt.Errorf("analysis: decode config: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return nil, "", fmt.Errorf("analysis: invalid image size %dx%d", cfg.Width, cfg.Height)
	}
	if cfg.Width > maxImageSide || cfg.Height > maxImageSide || cfg.Width*cfg.Height > maxImagePixels {
		return nil, "", fmt.Errorf("%w: %dx%d", ErrImageTooLarge, cfg.Width, cfg.Height)
	}
	defer func() {
		// Some third-party decoders panic on truncated data; turn that into an error.
		if r := recover(); r != nil {
			img, err = nil, fmt.Errorf("analysis: decode %s: %v", format, r)
		}
	}()
	img, format, err = image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, format, fmt.Errorf("analysis: decode %s: %w", format, err)
	}
	return img, format, nil
}

// toRGBA converts any image to a tightly packed *image.RGBA with origin 0,0.
// Transparent pixels end up composited over black (premultiplied alpha).
func toRGBA(img image.Image) *image.RGBA {
	if m, ok := img.(*image.RGBA); ok && m.Rect.Min == (image.Point{}) && m.Stride == 4*m.Rect.Dx() {
		return m
	}
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Rect, img, b.Min, draw.Src)
	return dst
}

// frame is a planar float32 image (values 0-1) with precomputed luma.
type frame struct {
	w, h       int
	r, g, b, y []float32
}

func newFrame(w, h int) *frame {
	n := w * h
	buf := make([]float32, 4*n)
	return &frame{w: w, h: h, r: buf[:n:n], g: buf[n : 2*n : 2*n], b: buf[2*n : 3*n : 3*n], y: buf[3*n:]}
}

// spans returns, for each of the n output cells, the half-open source range
// [lo, hi) of an area-average resample from src samples. Every range has at
// least one sample, so it also works (as nearest neighbour) when upscaling.
func spans(src, n int) []int {
	s := make([]int, n+1)
	for i := 0; i <= n; i++ {
		s[i] = i * src / n
	}
	out := make([]int, 2*n)
	for i := 0; i < n; i++ {
		lo, hi := s[i], s[i+1]
		if lo >= src {
			lo = src - 1
		}
		if hi <= lo {
			hi = lo + 1
		}
		out[2*i], out[2*i+1] = lo, hi
	}
	return out
}

// frameFromRGBA builds a w x h frame from an RGBA image by area averaging.
func frameFromRGBA(src *image.RGBA, w, h int) *frame {
	sw, sh := src.Rect.Dx(), src.Rect.Dy()
	f := newFrame(w, h)
	xs, ys := spans(sw, w), spans(sh, h)
	acc := make([]float32, 3*w)
	for oy := 0; oy < h; oy++ {
		for i := range acc {
			acc[i] = 0
		}
		y0, y1 := ys[2*oy], ys[2*oy+1]
		for sy := y0; sy < y1; sy++ {
			row := src.Pix[sy*src.Stride : sy*src.Stride+4*sw]
			for ox := 0; ox < w; ox++ {
				x0, x1 := xs[2*ox], xs[2*ox+1]
				var r, g, b uint32
				for p := 4 * x0; p < 4*x1; p += 4 {
					r += uint32(row[p])
					g += uint32(row[p+1])
					b += uint32(row[p+2])
				}
				acc[3*ox] += float32(r)
				acc[3*ox+1] += float32(g)
				acc[3*ox+2] += float32(b)
			}
		}
		rows := float32(y1 - y0)
		for ox := 0; ox < w; ox++ {
			k := float32(inv255) / (rows * float32(xs[2*ox+1]-xs[2*ox]))
			i := oy*w + ox
			r, g, b := acc[3*ox]*k, acc[3*ox+1]*k, acc[3*ox+2]*k
			f.r[i], f.g[i], f.b[i] = r, g, b
			f.y[i] = lumaR*r + lumaG*g + lumaB*b
		}
	}
	return f
}

// resize area-averages a frame to w x h (nearest neighbour when upscaling).
func (f *frame) resize(w, h int) *frame {
	if w == f.w && h == f.h {
		return f
	}
	out := newFrame(w, h)
	xs, ys := spans(f.w, w), spans(f.h, h)
	for oy := 0; oy < h; oy++ {
		y0, y1 := ys[2*oy], ys[2*oy+1]
		for ox := 0; ox < w; ox++ {
			x0, x1 := xs[2*ox], xs[2*ox+1]
			var r, g, b float32
			for sy := y0; sy < y1; sy++ {
				base := sy * f.w
				for sx := x0; sx < x1; sx++ {
					r += f.r[base+sx]
					g += f.g[base+sx]
					b += f.b[base+sx]
				}
			}
			k := 1 / float32((y1-y0)*(x1-x0))
			i := oy*w + ox
			out.r[i], out.g[i], out.b[i] = r*k, g*k, b*k
			out.y[i] = lumaR*out.r[i] + lumaG*out.g[i] + lumaB*out.b[i]
		}
	}
	return out
}

// workSize returns the analysis size of a w x h image: at most workWidth wide
// (and workHeightMax tall), never upscaled, aspect ratio kept.
func workSize(w, h int) (int, int) {
	ow, oh := w, h
	if ow > workWidth {
		oh = max(1, int(float64(h)*workWidth/float64(w)+0.5))
		ow = workWidth
	}
	if oh > workHeightMax {
		ow = max(1, int(float64(ow)*workHeightMax/float64(oh)+0.5))
		oh = workHeightMax
	}
	return ow, oh
}

// letterboxThreshold is the max mean luma (0-255) of a black bar row/column.
const (
	barMaxMean = 22.0
	barMaxStd  = 10.0
)

// DetectLetterbox finds uniform black bars (letterbox top/bottom, pillarbox
// left/right) as added by YouTube to the 4:3 sddefault/hqdefault variants of
// 16:9 videos. It returns the content rectangle (in img coordinates); the
// full bounds when no bars are found. Bars are cropped symmetrically (the
// smaller of the two opposite bars) so that dark image content next to one
// bar is kept.
func DetectLetterbox(img image.Image) image.Rectangle {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w < 16 || h < 16 {
		return b
	}
	rgba := toRGBA(img)
	isBarRow := func(y int) bool {
		row := rgba.Pix[y*rgba.Stride : y*rgba.Stride+4*w]
		return barStats(row, 4)
	}
	isBarCol := func(x int) bool {
		col := make([]byte, 0, 4*h)
		for y := 0; y < h; y++ {
			p := y*rgba.Stride + 4*x
			col = append(col, rgba.Pix[p:p+4]...)
		}
		return barStats(col, 4)
	}
	maxV, maxH := h*35/100, w*35/100
	top := 0
	for top < maxV && isBarRow(top) {
		top++
	}
	bottom := 0
	for bottom < maxV && isBarRow(h-1-bottom) {
		bottom++
	}
	left := 0
	for left < maxH && isBarCol(left) {
		left++
	}
	right := 0
	for right < maxH && isBarCol(w-1-right) {
		right++
	}
	minBarV, minBarH := max(2, h/50), max(2, w/50)
	v := min(top, bottom)
	// Bars reaching the 35% cap on both sides mean a (nearly) black image,
	// not letterboxing.
	if v < minBarV || (top >= maxV && bottom >= maxV) {
		v = 0
	}
	hb := min(left, right)
	if hb < minBarH || (left >= maxH && right >= maxH) {
		hb = 0
	}
	return image.Rect(b.Min.X+hb, b.Min.Y+v, b.Max.X-hb, b.Max.Y-v)
}

// barStats reports whether a run of RGBA pixels is a near-uniform black bar.
func barStats(px []byte, step int) bool {
	n := len(px) / step
	if n == 0 {
		return false
	}
	var sum, sq float64
	for p := 0; p+2 < len(px); p += step {
		l := lumaR*float64(px[p]) + lumaG*float64(px[p+1]) + lumaB*float64(px[p+2])
		sum += l
		sq += l * l
	}
	mean := sum / float64(n)
	if mean > barMaxMean {
		return false
	}
	variance := sq/float64(n) - mean*mean
	return variance <= barMaxStd*barMaxStd
}

// cropImage returns the sub-image r of img (a copy-free view when possible).
func cropImage(img image.Image, r image.Rectangle) image.Image {
	if r == img.Bounds() {
		return img
	}
	type subImager interface {
		SubImage(r image.Rectangle) image.Image
	}
	if s, ok := img.(subImager); ok {
		return s.SubImage(r)
	}
	dst := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
	draw.Draw(dst, dst.Rect, img, r.Min, draw.Src)
	return dst
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// largeImagePixels: above this size images are pre-shrunk with a bilinear
// filter instead of being converted to a full-size RGBA copy first.
const largeImagePixels = 4 << 20

// workFrame converts an image to its analysis frame (at most 480 px wide,
// area averaged).
func workFrame(img image.Image) *frame {
	b := img.Bounds()
	w, h := workSize(b.Dx(), b.Dy())
	if b.Dx()*b.Dy() <= largeImagePixels {
		return frameFromRGBA(toRGBA(img), w, h)
	}
	mid := image.NewRGBA(image.Rect(0, 0, 2*w, 2*h))
	xdraw.ApproxBiLinear.Scale(mid, mid.Rect, img, b, xdraw.Src, nil)
	return frameFromRGBA(mid, w, h)
}
