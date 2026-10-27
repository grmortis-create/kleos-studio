package analysis

import (
	"image"
	"math"
	"time"

	"kleos/internal/model"
)

// Metric definitions (all computed on the area-averaged work frame, at most
// 480 px wide, so values are comparable between 1280x720 and 480x270 inputs).
// Luma is Rec.601 Y' = 0.299 R' + 0.587 G' + 0.114 B' on gamma-encoded 0-1
// values. Calibration ranges quoted below come from 26 real thumbnails
// (Greek and international channels).
//
//   - Brightness   mean Y'.
//   - Contrast     RMS contrast = standard deviation of Y' (0-0.5 in theory,
//     0.15-0.30 for typical thumbnails).
//   - Colorfulness Hasler & Suesstrunk (2003): rg = R-G, yb = (R+G)/2 - B on
//     0-255 values, M = sqrt(sd(rg)^2 + sd(yb)^2) + 0.3 sqrt(mean(rg)^2 +
//     mean(yb)^2). ~0 grey, 15-33 slightly, 45-59 quite, 82-109 highly, >109
//     extremely colorful.
//   - Saturation   mean HSV S = (max-min)/max.
//   - Sharpness    variance V of the 4-neighbour Laplacian of Y' (0-255
//     scale), normalized 1 - exp(-V / 1500). Measured V: blurred Shorts
//     composite ~240 (0.15), soft frame grabs 500-700 (0.3-0.4), crisp
//     designed thumbnails 1500-2500 (0.63-0.81), busy collages > 3500 (> 0.9).
//   - EdgeDensity  share of pixels whose Sobel gradient magnitude (divided by
//     4, i.e. the luma step it represents) exceeds 0.12. Measured 0.03-0.38.
//   - Entropy      Shannon entropy of the 256-bin Y' histogram (0-8 bits).
//   - Clutter      0.5 * clamp(EdgeDensity / 0.35) +
//     0.25 * clamp((colors - 10) / 90) + 0.25 * clamp((Entropy - 5) / 2.8),
//     where colors is the number of 3-bit-per-channel RGB bins (of 512)
//     holding >= 0.2% of the pixels (measured 17-108). Clean designed
//     thumbnails ~0.3-0.5, busy photos / collages 0.75-1.
//   - MobileContrast  at 168x94 (the mobile feed size): 0.5 * clamp(RMS /
//     0.30) + 0.5 * clamp(mean Sobel magnitude / 0.16). Whether the image
//     still "reads" at small size: flat grey frame grabs ~0.25, typical
//     0.5-0.75, bold high-contrast designs > 0.85.
//   - Faces / Text / SubjectFocus / DominantColors / DHash: see faces.go,
//     text.go, saliency.go, colors.go, hash.go.
const (
	sharpV0       = 1500.0
	edgeThreshold = 0.12
	colorBinShare = 0.002
	mobileW       = 168
	mobileH       = 94
)

// RawStats are the un-normalized measurements behind the 0-1 metrics.
type RawStats struct {
	LaplacianVar  float64 `json:"laplacianVar"` // variance of the Laplacian (0-255 scale)
	ColorCount    int     `json:"colorCount"`   // populated 3-bit RGB bins (>= 0.2% of pixels)
	MeanGradient  float64 `json:"meanGradient"` // mean Sobel magnitude (luma step units)
	MobileRMS     float64 `json:"mobileRms"`    // luma RMS contrast at 168x94
	MobileGrad    float64 `json:"mobileGrad"`   // mean Sobel magnitude at 168x94
	WorkWidth     int     `json:"workWidth"`    // analysis frame size
	WorkHeight    int     `json:"workHeight"`
	DurationMicro int64   `json:"durationMicro"` // analysis time
}

// ImageReport is the detailed result of AnalyzeImageDetailed: the contract
// metrics plus face scores, color shares and raw statistics.
type ImageReport struct {
	Metrics *model.ThumbMetrics `json:"metrics"`
	Faces   []FaceDetection     `json:"faces"`
	Colors  []ColorShare        `json:"colors"`
	Raw     RawStats            `json:"raw"`
}

// AnalyzeImage computes all metrics of a decoded image. It never returns nil;
// an empty image yields zero metrics.
func AnalyzeImage(img image.Image) *model.ThumbMetrics {
	return AnalyzeImageDetailed(img).Metrics
}

// AnalyzeImageDetailed computes all metrics plus the extra details.
func AnalyzeImageDetailed(img image.Image) *ImageReport {
	start := time.Now()
	m := &model.ThumbMetrics{DominantColors: []string{}, DHash: formatHash(0)}
	rep := &ImageReport{Metrics: m}
	if img == nil {
		m.AnalyzedAt = time.Now().UTC()
		return rep
	}
	b := img.Bounds()
	if b.Empty() {
		m.AnalyzedAt = time.Now().UTC()
		return rep
	}
	m.Width, m.Height = b.Dx(), b.Dy()
	m.AspectRatio = round4(float64(m.Width) / float64(m.Height))
	ww, wh := workSize(m.Width, m.Height)
	f := workFrame(img)
	rep.Raw.WorkWidth, rep.Raw.WorkHeight = ww, wh

	// Face and text detection are the expensive steps: run them next to the
	// cheap global statistics.
	facesCh := make(chan []FaceDetection, 1)
	go func() { facesCh <- f.detectFaces() }()
	linesCh := make(chan []textLine, 1)
	go func() { linesCh <- f.textLines() }()

	st := f.basicStats()
	m.Brightness = round4(st.meanY)
	m.Contrast = round4(st.rmsY)
	m.Colorfulness = math.Round(st.colorfulness*100) / 100
	m.Saturation = round4(st.meanS)
	m.Entropy = round4(st.entropy)
	m.EdgeDensity = round4(st.edgeDensity)
	m.Sharpness = round4(1 - math.Exp(-st.lapVar/sharpV0))
	m.Clutter = round4(clutterScore(st.edgeDensity, st.colorCount, st.entropy))
	rep.Raw.LaplacianVar = math.Round(st.lapVar*10) / 10
	rep.Raw.ColorCount = st.colorCount
	rep.Raw.MeanGradient = round4(st.meanGrad)

	mh := max(1, int(math.Round(float64(mobileW)*float64(wh)/float64(ww))))
	if math.Abs(m.AspectRatio-16.0/9) < 0.02 {
		mh = mobileH
	}
	mob := f.resize(min(mobileW, ww), min(mh, wh))
	mRMS, mGrad := mob.contrastAndGradient()
	m.MobileContrast = round4(0.5*clamp01(mRMS/0.30) + 0.5*clamp01(mGrad/0.16))
	rep.Raw.MobileRMS, rep.Raw.MobileGrad = round4(mRMS), round4(mGrad)

	m.SubjectFocus = round4(f.subjectFocus())
	rep.Colors = f.dominantColors(kmeansK)
	for _, c := range rep.Colors {
		m.DominantColors = append(m.DominantColors, c.Hex)
	}
	m.DHash = formatHash(f.dHash())

	faces, lines := <-facesCh, <-linesCh
	rep.Faces = faces
	m.FaceCount = len(faces)
	for _, fd := range faces {
		m.Faces = append(m.Faces, fd.Box)
		if a := round4(fd.Box.W * fd.Box.H); a > m.FaceArea {
			m.FaceArea = a
			m.FaceCenterX = round4(fd.Box.X + fd.Box.W/2)
			m.FaceCenterY = round4(fd.Box.Y + fd.Box.H/2)
		}
	}
	tr := f.textBoxes(lines, m.Faces)
	m.TextBoxes, m.TextCoverage = tr.boxes, tr.coverage
	m.TextHeight, m.TextLines = tr.height, tr.rows
	m.TextCenterX, m.TextCenterY = tr.cx, tr.cy
	m.AnalyzedAt = time.Now().UTC()
	rep.Raw.DurationMicro = time.Since(start).Microseconds()
	return rep
}

// clutterScore combines edge density, color count and entropy (see above).
func clutterScore(edgeDensity float64, colors int, entropy float64) float64 {
	return clamp01(0.5*clamp01(edgeDensity/0.35) +
		0.25*clamp01(float64(colors-10)/90) +
		0.25*clamp01((entropy-5)/2.8))
}

type basicStats struct {
	meanY, rmsY, meanS, colorfulness float64
	entropy, edgeDensity, meanGrad   float64
	lapVar                           float64
	colorCount                       int
}

func (f *frame) basicStats() basicStats {
	var st basicStats
	n := len(f.y)
	if n == 0 {
		return st
	}
	var sumY, sqY, sumS float64
	var sumRG, sqRG, sumYB, sqYB float64
	var hist [256]int
	var bins [512]int
	for i := 0; i < n; i++ {
		r, g, b, y := float64(f.r[i]), float64(f.g[i]), float64(f.b[i]), float64(f.y[i])
		sumY += y
		sqY += y * y
		hist[min(255, max(0, int(y*255+0.5)))]++
		mx := math.Max(r, math.Max(g, b))
		mn := math.Min(r, math.Min(g, b))
		if mx > 1e-6 {
			sumS += (mx - mn) / mx
		}
		rg := 255 * (r - g)
		yb := 255 * (0.5*(r+g) - b)
		sumRG += rg
		sqRG += rg * rg
		sumYB += yb
		sqYB += yb * yb
		q := func(v float64) int { return min(7, max(0, int(v*8))) }
		bins[q(r)<<6|q(g)<<3|q(b)]++
	}
	fn := float64(n)
	st.meanY = sumY / fn
	st.rmsY = math.Sqrt(math.Max(0, sqY/fn-st.meanY*st.meanY))
	st.meanS = sumS / fn
	mRG, mYB := sumRG/fn, sumYB/fn
	sdRG := math.Sqrt(math.Max(0, sqRG/fn-mRG*mRG))
	sdYB := math.Sqrt(math.Max(0, sqYB/fn-mYB*mYB))
	st.colorfulness = math.Sqrt(sdRG*sdRG+sdYB*sdYB) + 0.3*math.Sqrt(mRG*mRG+mYB*mYB)
	for _, c := range hist {
		if c > 0 {
			p := float64(c) / fn
			st.entropy -= p * math.Log2(p)
		}
	}
	minBin := int(math.Ceil(colorBinShare * fn))
	for _, c := range bins {
		if c >= max(1, minBin) {
			st.colorCount++
		}
	}
	st.lapVar = f.laplacianVar()
	st.edgeDensity, st.meanGrad = f.sobel(edgeThreshold)
	return st
}

// laplacianVar is the variance of the 4-neighbour Laplacian of the luma
// (0-255 scale) over interior pixels.
func (f *frame) laplacianVar() float64 {
	w, h := f.w, f.h
	if w < 3 || h < 3 {
		return 0
	}
	var sum, sq float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			l := float64(f.y[i-1]+f.y[i+1]+f.y[i-w]+f.y[i+w]-4*f.y[i]) * 255
			sum += l
			sq += l * l
		}
	}
	n := float64((w - 2) * (h - 2))
	mean := sum / n
	return math.Max(0, sq/n-mean*mean)
}

// sobel returns the share of interior pixels whose normalized Sobel
// magnitude exceeds thr, and the mean magnitude.
func (f *frame) sobel(thr float64) (density, mean float64) {
	w, h := f.w, f.h
	if w < 3 || h < 3 {
		return 0, 0
	}
	Y := f.y
	edges := 0
	var sum float64
	for y := 1; y < h-1; y++ {
		for x := 1; x < w-1; x++ {
			i := y*w + x
			gx := (Y[i-w+1] + 2*Y[i+1] + Y[i+w+1]) - (Y[i-w-1] + 2*Y[i-1] + Y[i+w-1])
			gy := (Y[i+w-1] + 2*Y[i+w] + Y[i+w+1]) - (Y[i-w-1] + 2*Y[i-w] + Y[i-w+1])
			mag := math.Sqrt(float64(gx*gx+gy*gy)) / 4
			sum += mag
			if mag > thr {
				edges++
			}
		}
	}
	n := float64((w - 2) * (h - 2))
	return float64(edges) / n, sum / n
}

// contrastAndGradient returns the luma RMS contrast and the mean Sobel magnitude.
func (f *frame) contrastAndGradient() (rms, grad float64) {
	var sum, sq float64
	for _, v := range f.y {
		sum += float64(v)
		sq += float64(v) * float64(v)
	}
	n := float64(len(f.y))
	if n == 0 {
		return 0, 0
	}
	mean := sum / n
	rms = math.Sqrt(math.Max(0, sq/n-mean*mean))
	_, grad = f.sobel(1)
	return rms, grad
}

// DetectFaces runs the thumbnail-tuned face detector on an image and returns
// the faces (normalized boxes, largest first) with their detection scores.
func DetectFaces(img image.Image) []FaceDetection {
	b := img.Bounds()
	if b.Empty() {
		return nil
	}
	return workFrame(img).detectFaces()
}

// DetectText finds text-like lines in an image (see text.go) and returns
// their normalized boxes and the covered share of the image.
func DetectText(img image.Image) ([]model.Box, float64) {
	b := img.Bounds()
	if b.Empty() {
		return nil, 0
	}
	f := workFrame(img)
	var faces []model.Box
	for _, fd := range f.detectFaces() {
		faces = append(faces, fd.Box)
	}
	return f.detectText(faces)
}

// DominantColors returns the k (1-8) dominant colors of an image with their
// shares, computed by k-means in OKLab.
func DominantColors(img image.Image, k int) []ColorShare {
	b := img.Bounds()
	if b.Empty() {
		return nil
	}
	k = min(max(k, 1), 8)
	return workFrame(img).dominantColors(k)
}
