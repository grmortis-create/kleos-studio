package analysis

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"

	xdraw "golang.org/x/image/draw"
)

// YouTube custom thumbnail requirements.
const (
	ThumbWidth    = 1280
	ThumbHeight   = 720
	ThumbMaxBytes = 2 << 20 // 2 MB upload limit
)

// ToThumbnailJPEG converts any image (JPEG, PNG, WebP, GIF first frame) to a
// 1280x720 JPEG under 2 MB, ready for YouTube: the image is center-cropped to
// 16:9, resampled with Catmull-Rom and encoded starting at quality 92,
// stepping down until it fits. Transparent areas become black.
func ToThumbnailJPEG(b []byte) ([]byte, error) {
	img, _, err := DecodeImage(b)
	if err != nil {
		return nil, err
	}
	dst := FitThumbnail(img)
	var buf bytes.Buffer
	for q := 92; q >= 40; q -= 6 {
		buf.Reset()
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: q}); err != nil {
			return nil, fmt.Errorf("analysis: encode jpeg: %w", err)
		}
		if buf.Len() < ThumbMaxBytes {
			return buf.Bytes(), nil
		}
	}
	return nil, fmt.Errorf("analysis: thumbnail still %d bytes at quality 40", buf.Len())
}

// FitThumbnail center-crops an image to 16:9 and resizes it to 1280x720 with
// a Catmull-Rom filter over an opaque black background.
func FitThumbnail(img image.Image) *image.RGBA {
	src := img.Bounds()
	crop := centerCrop(src, ThumbWidth, ThumbHeight)
	dst := image.NewRGBA(image.Rect(0, 0, ThumbWidth, ThumbHeight))
	xdraw.Draw(dst, dst.Rect, image.NewUniform(color.Black), image.Point{}, xdraw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Rect, img, crop, xdraw.Over, nil)
	return dst
}

// centerCrop returns the largest rectangle of aspect aw:ah centered in r.
func centerCrop(r image.Rectangle, aw, ah int) image.Rectangle {
	w, h := r.Dx(), r.Dy()
	if w*ah > h*aw { // too wide
		nw := max(1, h*aw/ah)
		x0 := r.Min.X + (w-nw)/2
		return image.Rect(x0, r.Min.Y, x0+nw, r.Max.Y)
	}
	nh := max(1, w*ah/aw)
	y0 := r.Min.Y + (h-nh)/2
	return image.Rect(r.Min.X, y0, r.Max.X, y0+nh)
}
