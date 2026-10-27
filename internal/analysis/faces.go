package analysis

import (
	_ "embed"
	"fmt"
	"math"
	"runtime"
	"sort"
	"sync"

	pigo "github.com/esimov/pigo/core"

	"kleos/internal/model"
)

// facefinderCascade is pigo's frontal face cascade (MIT, see cascade/LICENSE-pigo).
//
//go:embed cascade/facefinder
var facefinderCascade []byte

var (
	faceOnce       sync.Once
	faceClassifier *pigo.Pigo
	faceErr        error
)

func classifier() (*pigo.Pigo, error) {
	faceOnce.Do(func() {
		faceClassifier, faceErr = pigo.NewPigo().Unpack(facefinderCascade)
		if faceErr != nil {
			faceErr = fmt.Errorf("analysis: unpack face cascade: %w", faceErr)
		}
	})
	return faceClassifier, faceErr
}

// Face detection tuning for thumbnails (on the ~480 px wide work frame).
// Thumbnail faces are usually big and close-up, so the scan goes up to the
// full frame height. Windows larger than facePadFrom of the height run on a
// copy padded by facePad of the height on every side (edge-replicated) so
// big faces cut by the frame border are still found; small windows (the
// bulk of the cost) run on the unpadded frame.
const (
	faceMinFrac   = 0.085 // min face size as a share of the frame height
	faceMinPx     = 20
	faceShift     = 0.1  // window step as a share of the window size
	faceScale     = 1.1  // window growth per scale
	faceIoU       = 0.20 // pigo cluster IoU
	faceMinQ      = 12.0 // min summed cluster score (true faces score 45-300 here)
	faceMinQLarge = 18.0 // stricter score for very large windows (> 70% of height)
	facePad       = 0.1
	facePadFrom   = 0.2 // windows >= 20% of the height use the padded copy
)

// FaceDetection is one detected face (normalized box plus pigo's score).
type FaceDetection struct {
	Box   model.Box `json:"box"`
	Score float64   `json:"score"`
}

// detectFaces runs pigo frontal face detection on a frame and returns faces
// sorted by area (largest first).
func (f *frame) detectFaces() []FaceDetection {
	cl, err := classifier()
	if err != nil || f.w < 24 || f.h < 24 {
		return nil
	}
	pad := int(float64(f.h) * facePad)
	cols, rows := f.w+2*pad, f.h+2*pad
	px := make([]uint8, cols*rows)
	plain := make([]uint8, f.w*f.h)
	for i, v := range f.y {
		plain[i] = uint8(v*255 + 0.5)
	}
	for y := 0; y < rows; y++ {
		sy := min(max(y-pad, 0), f.h-1)
		src := plain[sy*f.w : sy*f.w+f.w]
		dst := px[y*cols : y*cols+cols]
		for x := 0; x < cols; x++ {
			dst[x] = src[min(max(x-pad, 0), f.w-1)]
		}
	}
	minSize := max(faceMinPx, int(faceMinFrac*float64(f.h)))
	split := max(minSize+1, int(facePadFrom*float64(f.h)))
	small := pigo.ImageParams{Pixels: plain, Rows: f.h, Cols: f.w, Dim: f.w}
	big := pigo.ImageParams{Pixels: px, Rows: rows, Cols: cols, Dim: cols}
	dets := runCascadeParallel(cl, []scanJob{
		{img: small, lo: minSize, hi: min(split-1, f.h, f.w), offset: pad},
		{img: big, lo: split, hi: min(rows, cols)},
	})
	dets = cl.ClusterDetections(dets, faceIoU)

	var out []FaceDetection
	for _, d := range dets {
		q := float64(d.Q)
		if q < faceMinQ {
			continue
		}
		s := float64(d.Scale)
		if s > 0.7*float64(f.h) && q < faceMinQLarge {
			continue
		}
		cx, cy := float64(d.Col-pad), float64(d.Row-pad)
		x0 := math.Max(0, cx-s/2)
		y0 := math.Max(0, cy-s/2)
		x1 := math.Min(float64(f.w), cx+s/2)
		y1 := math.Min(float64(f.h), cy+s/2)
		if x1-x0 < s*0.5 || y1-y0 < s*0.5 { // mostly outside the image
			continue
		}
		out = append(out, FaceDetection{
			Box: model.Box{
				X: round4(x0 / float64(f.w)), Y: round4(y0 / float64(f.h)),
				W: round4((x1 - x0) / float64(f.w)), H: round4((y1 - y0) / float64(f.h)),
			},
			Score: math.Round(q*10) / 10,
		})
	}
	out = suppressNested(out)
	sort.Slice(out, func(i, j int) bool { return out[i].Box.W*out[i].Box.H > out[j].Box.W*out[j].Box.H })
	return out
}

// suppressNested drops detections mostly contained in a higher-scoring one
// (pigo sometimes fires on a face and on an eye/mouth region inside it).
func suppressNested(in []FaceDetection) []FaceDetection {
	sort.Slice(in, func(i, j int) bool { return in[i].Score > in[j].Score })
	var out []FaceDetection
	for _, d := range in {
		keep := true
		for _, k := range out {
			inter := intersectArea(d.Box, k.Box)
			small := math.Min(d.Box.W*d.Box.H, k.Box.W*k.Box.H)
			if small > 0 && inter/small > 0.5 {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, d)
		}
	}
	return out
}

func intersectArea(a, b model.Box) float64 {
	w := math.Min(a.X+a.W, b.X+b.W) - math.Max(a.X, b.X)
	h := math.Min(a.Y+a.H, b.Y+b.H) - math.Max(a.Y, b.Y)
	if w <= 0 || h <= 0 {
		return 0
	}
	return w * h
}

func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// scanJob is one pigo scan: windows lo..hi on img; detections are shifted
// by offset (to the padded coordinate system).
type scanJob struct {
	img    pigo.ImageParams
	lo, hi int
	offset int
}

// runCascadeParallel splits the scale ranges of the jobs into up to 4 bands
// of similar cost and scans them concurrently. Small windows dominate the
// cost (a w*h/step^2 grid per scale), so bands are cut on the estimated
// window count. Each band walks pigo's own scale sequence.
func runCascadeParallel(cl *pigo.Pigo, jobs []scanJob) []pigo.Detection {
	type scale struct {
		job  int
		s    int
		cost float64
	}
	var scales []scale
	total := 0.0
	for j, job := range jobs {
		for s := job.lo; s <= job.hi; s = int(float64(s) + math.Max(2, float64(s)*faceScale-float64(s))) {
			step := math.Floor(math.Max(faceShift*float64(s), 1))
			c := (float64(job.img.Rows-s) / step) * (float64(job.img.Cols-s) / step)
			scales = append(scales, scale{j, s, c})
			total += c
		}
	}
	if len(scales) == 0 {
		return nil
	}
	nb := min(4, runtime.GOMAXPROCS(0), len(scales))
	type band struct{ job, lo, hi int }
	var bands []band
	start, acc := 0, 0.0
	for i, sc := range scales {
		acc += sc.cost
		last := i == len(scales)-1 || scales[i+1].job != sc.job
		if last || (len(bands) < nb-1 && acc >= total*float64(len(bands)+1)/float64(nb)) {
			hi := sc.s
			if last {
				hi = jobs[sc.job].hi
			}
			bands = append(bands, band{sc.job, scales[start].s, hi})
			start = i + 1
		}
	}
	results := make([][]pigo.Detection, len(bands))
	var wg sync.WaitGroup
	for i, b := range bands {
		wg.Add(1)
		go func(i int, b band) {
			defer wg.Done()
			job := jobs[b.job]
			dets := cl.RunCascade(pigo.CascadeParams{
				MinSize: b.lo, MaxSize: b.hi,
				ShiftFactor: faceShift, ScaleFactor: faceScale,
				ImageParams: job.img,
			}, 0)
			for k := range dets {
				dets[k].Row += job.offset
				dets[k].Col += job.offset
			}
			results[i] = dets
		}(i, b)
	}
	wg.Wait()
	var all []pigo.Detection
	for _, r := range results {
		all = append(all, r...)
	}
	return all
}
