package scoring

import (
	"fmt"
	"math"

	"kleos/internal/model"
)

func metricsEmpty(m *model.ThumbMetrics) bool {
	return m.Width == 0 && m.Brightness == 0 && m.Contrast == 0 && m.Colorfulness == 0 && m.Saturation == 0 &&
		m.Sharpness == 0 && m.Clutter == 0 && m.MobileContrast == 0 && m.DHash == "" && !m.CustomLikely
}

// scoreThumb rates thumbnail metrics. v, ctx and p may be nil (stand-alone
// image): then Shorts handling and the channel rules are skipped.
func scoreThumb(m *model.ThumbMetrics, v *model.Video, ctx *Context, p *prepared) model.ElementScore {
	e := newElem(model.ElThumbnail)
	if m == nil {
		return unavailable(model.ElThumbnail, "thumbnail not analyzed yet")
	}
	if metricsEmpty(m) {
		return unavailable(model.ElThumbnail, "no image metrics")
	}
	short := v != nil && v.IsShort
	generated := m.Variant == "generated"

	// --- custom
	switch {
	case short:
		e.info("thumbnail.custom", "Shorts feeds mostly show a frame of the Short; custom thumbnail not judged")
	case generated:
		e.add("thumbnail.custom", 1, model.CheckPass, "Designed / generated image", "")
	case m.CustomLikely && designed(m):
		e.add("thumbnail.custom", 1, model.CheckPass, "Custom, designed thumbnail", "")
	case m.CustomLikely:
		// Not one of YouTube's default frames, but no design signals either:
		// often a chosen video still. The frame match cannot prove "custom".
		e.add("thumbnail.custom", 0.5, model.CheckWarn, "Not a default frame, but it looks like a plain video still (no text, face or designed elements)",
			"Design the thumbnail: one large subject (a face with emotion or the key object) plus 2-4 bold words.")
	default:
		e.add("thumbnail.custom", 0, model.CheckFail, "Looks like an auto-generated frame (no HD custom upload)", "Upload a designed 1280x720 custom thumbnail; 90% of top-performing videos use one.")
	}

	// --- resolution & aspect
	ar := m.AspectRatio
	if ar == 0 && m.Height > 0 {
		ar = float64(m.Width) / float64(m.Height)
	}
	dims := fmt.Sprintf("%dx%d", m.Width, m.Height)
	switch {
	case m.Width == 0 || m.Height == 0:
		e.info("thumbnail.resolution", "Size unknown")
	case short:
		sideMin := m.Width
		if m.Height < sideMin {
			sideMin = m.Height
		}
		if sideMin >= 640 || m.Height >= 1280 {
			e.add("thumbnail.resolution", 1, model.CheckPass, dims, "")
		} else {
			e.add("thumbnail.resolution", 0.5, model.CheckWarn, dims+" - low resolution", "Use at least 1080x1920 (9:16) for Shorts.")
		}
	case m.Width >= 1280:
		judgeAspect := m.Variant == "" || m.Variant == "maxres" || generated
		if judgeAspect && math.Abs(ar-16.0/9.0) > 0.06 {
			e.add("thumbnail.resolution", 0.5, model.CheckWarn, fmt.Sprintf("%s, aspect %.2f instead of 16:9", dims, ar), "Export the thumbnail at 16:9 (1280x720 or larger).")
		} else {
			e.add("thumbnail.resolution", 1, model.CheckPass, dims+" (HD)", "")
		}
	case m.Width >= 640:
		e.add("thumbnail.resolution", 0.6, model.CheckWarn, dims+" - no HD version available", "Upload the thumbnail at 1280x720 or larger.")
	default:
		e.add("thumbnail.resolution", 0.2, model.CheckFail, dims+" - below the 640 px minimum", "Upload the thumbnail at 1280x720 or larger.")
	}

	// --- brightness
	b := m.Brightness
	bd := fmt.Sprintf("Mean brightness %.2f", b)
	switch {
	case b >= 0.35 && b <= 0.70:
		e.add("thumbnail.brightness", 1, model.CheckPass, bd, "")
	case b >= 0.25 && b < 0.35:
		e.add("thumbnail.brightness", lerp(b, 0.25, 0.35, 0.5, 0.8), model.CheckWarn, bd+" - a bit dark", "Brighten the subject and face; dark thumbnails vanish in dark mode.")
	case b > 0.70 && b <= 0.80:
		e.add("thumbnail.brightness", 0.7, model.CheckWarn, bd+" - a bit bright", "Add a darker background or stronger colours so the subject pops.")
	case b < 0.25:
		e.add("thumbnail.brightness", lerp(b, 0.12, 0.25, 0, 0.2), model.CheckFail, bd+" - too dark", "Brighten the image; light the subject.")
	default:
		e.add("thumbnail.brightness", 0.3, model.CheckFail, bd+" - washed out", "Reduce brightness and add contrast.")
	}

	// --- contrast
	c := m.Contrast
	cd := fmt.Sprintf("RMS contrast %.2f", c)
	switch {
	case c >= 0.22:
		e.add("thumbnail.contrast", 1, model.CheckPass, cd, "")
	case c >= 0.16:
		e.add("thumbnail.contrast", lerp(c, 0.16, 0.22, 0.6, 0.85), model.CheckWarn, cd+" - moderate", "Increase contrast: bright subject on a darker, simpler background.")
	case c >= 0.10:
		e.add("thumbnail.contrast", 0.45, model.CheckWarn, cd+" - low", "Increase contrast: bright subject on a darker, simpler background, outlined text.")
	default:
		e.add("thumbnail.contrast", lerp(c, 0.05, 0.10, 0, 0.15), model.CheckFail, cd+" - flat image", "Rework the thumbnail with strong light/dark separation.")
	}

	// --- colorfulness (Hasler-Suesstrunk M)
	cf := m.Colorfulness
	fd := fmt.Sprintf("Colorfulness %.0f", cf)
	switch {
	case cf >= 60:
		e.add("thumbnail.colorfulness", 1, model.CheckPass, fd+" (strong)", "")
	case cf >= 40:
		e.add("thumbnail.colorfulness", 0.9, model.CheckPass, fd+" (good)", "")
	case cf >= 25:
		e.add("thumbnail.colorfulness", 0.6, model.CheckWarn, fd+" (moderate)", "Use bolder, complementary colours for the subject or background.")
	case cf >= 15:
		e.add("thumbnail.colorfulness", 0.4, model.CheckWarn, fd+" (dull)", "Add a strong accent colour.")
	default:
		e.add("thumbnail.colorfulness", lerp(cf, 5, 15, 0, 0.15), model.CheckFail, fd+" (almost grey)", "Add colour: a vivid background or accent elements.")
	}

	// --- saturation
	s := m.Saturation
	sd := fmt.Sprintf("Saturation %.2f", s)
	switch {
	case s >= 0.2 && s <= 0.8:
		e.add("thumbnail.saturation", 1, model.CheckPass, sd, "")
	case s > 0.8:
		e.add("thumbnail.saturation", 0.5, model.CheckWarn, sd+" - oversaturated", "Tone down saturation so skin and text look natural.")
	case s >= 0.12:
		e.add("thumbnail.saturation", 0.7, model.CheckWarn, sd+" - a bit dull", "Increase vibrance slightly.")
	default:
		e.add("thumbnail.saturation", 0.4, model.CheckWarn, sd+" - washed out", "Increase vibrance or add colour accents.")
	}

	// --- sharpness
	sh := m.Sharpness
	switch {
	case sh == 0 && m.EdgeDensity == 0:
		e.info("thumbnail.sharpness", "Sharpness not measured")
	case sh >= 0.35:
		e.add("thumbnail.sharpness", 1, model.CheckPass, fmt.Sprintf("Sharpness %.2f", sh), "")
	case sh >= 0.15:
		e.add("thumbnail.sharpness", lerp(sh, 0.15, 0.35, 0.5, 0.8), model.CheckWarn, fmt.Sprintf("Sharpness %.2f - slightly soft", sh), "Use a sharper source frame or photo.")
	default:
		e.add("thumbnail.sharpness", 0.2, model.CheckFail, fmt.Sprintf("Sharpness %.2f - blurry", sh), "Use a sharp, high-resolution source image.")
	}

	// --- focal point (face or salient subject)
	faceTxt := ""
	if m.FaceCount > 0 {
		faceTxt = fmt.Sprintf("%d face(s), largest %.0f%% of the frame", m.FaceCount, m.FaceArea*100)
	}
	// Subject focus bands from the benchmark: pass from the top creators'
	// median focus, warn from their p25 (0.5 / 0.3 without a benchmark).
	focusPass := benchMinQ("subjectFocus", 50, 0.2, 0.5, 0.5)
	focusWarn := benchMinQ("subjectFocus", 25, 0.12, 0.3, 0.3)
	switch {
	case m.FaceCount > 0 && m.FaceArea >= faceSizeBand().pass:
		e.add("thumbnail.focus", 1, model.CheckPass, faceTxt, "")
	case m.SubjectFocus >= focusPass:
		d := fmt.Sprintf("Clear subject (focus %.2f)", m.SubjectFocus)
		if faceTxt != "" {
			d += "; " + faceTxt
		}
		e.add("thumbnail.focus", 1, model.CheckPass, d, "")
	case m.FaceCount > 0:
		e.add("thumbnail.focus", 0.6, model.CheckWarn, faceTxt+" - face too small", "Crop closer: the face should fill a large part of the frame.")
	case m.SubjectFocus >= focusWarn:
		e.add("thumbnail.focus", 0.6, model.CheckWarn, fmt.Sprintf("Subject focus %.2f - competing elements", m.SubjectFocus), "Make one subject clearly dominant (bigger, brighter, centred on a third).")
	default:
		e.add("thumbnail.focus", 0.35, model.CheckWarn, fmt.Sprintf("No face and no dominant subject (focus %.2f)", m.SubjectFocus), "Build the thumbnail around one large subject: a face with emotion or the key object.")
	}

	// --- text amount
	tc := m.TextCoverage
	boxes := len(m.TextBoxes)
	td := fmt.Sprintf("Text covers %.0f%% (%d text areas)", tc*100, boxes)
	switch {
	case tc < 0.02 && boxes == 0:
		e.add("thumbnail.text", 0.65, model.CheckWarn, "No text detected", "Optional: add 2-4 big words that add to the title (not repeat it).")
	case tc <= 0.25 && boxes > 6:
		e.add("thumbnail.text", 0.6, model.CheckWarn, td+" - many separate text blocks", "Keep text to 2-4 words in one block.")
	case tc <= 0.25:
		e.add("thumbnail.text", 1, model.CheckPass, td, "")
	case tc <= 0.40:
		e.add("thumbnail.text", 0.5, model.CheckWarn, td+" - a lot of text", "Cut the text to 2-4 big words.")
	default:
		e.add("thumbnail.text", lerp(tc, 0.55, 0.40, 0, 0.2), model.CheckFail, td+" - text-heavy", "Cut the text to 2-4 big words; the title explains the rest.")
	}
	if boxes > 0 {
		covered := false
		for _, bx := range m.TextBoxes {
			if bx.X+bx.W > 0.80 && bx.Y+bx.H > 0.82 {
				covered = true
				break
			}
		}
		if covered {
			e.add("thumbnail.text_position", 0.4, model.CheckWarn, "Text in the lower-right corner, under the duration stamp", "Move the text away from the lower-right corner.")
		} else {
			e.add("thumbnail.text_position", 1, model.CheckPass, "Text clear of the duration stamp", "")
		}
	}

	// --- text size & amount, face size & position (layout rules)
	judge, why := true, ""
	switch {
	case short:
		judge, why = false, "Shorts are shown as a frame of the Short"
	case !generated && !m.CustomLikely:
		judge, why = false, "auto-generated frame, not a designed thumbnail"
	}
	scoreTextLayout(e, m, judge, why)
	scoreFaceLayout(e, m, judge, why)

	// --- clutter
	// Bands from the top-creator benchmark (international group = the
	// cleaner one): full points up to their median, pass up to their p75,
	// warn up to their p90, fail above. Without a benchmark: 0.45 / 0.65.
	cl := m.Clutter
	cb := clutterBand()
	cld := fmt.Sprintf("Clutter %.2f", cl)
	if p := benchPct(BenchGlobal, "clutter", cl); p >= 0 {
		cld += fmt.Sprintf(" (top creators p%.0f)", p)
	}
	switch {
	case cl <= cb.good:
		e.add("thumbnail.clutter", 1, model.CheckPass, cld, "")
	case cl <= cb.pass:
		e.add("thumbnail.clutter", lerp(cl, cb.good, cb.pass, 1, 0.85), model.CheckPass, cld+" - detailed", "")
	case cl <= cb.fail:
		e.add("thumbnail.clutter", lerp(cl, cb.pass, cb.fail, 0.8, 0.45), model.CheckWarn, cld+" - busy", "Remove secondary elements and simplify the background.")
	default:
		e.add("thumbnail.clutter", lerp(cl, cb.fail+0.15, cb.fail, 0, 0.2), model.CheckFail, cld+" - cluttered", "Simplify: one subject, a clean background, 2-4 words.")
	}

	// --- mobile legibility
	mc := m.MobileContrast
	switch {
	case mc == 0 && m.Contrast > 0:
		e.info("thumbnail.mobile", "Mobile contrast not measured")
	case mc >= 0.20:
		e.add("thumbnail.mobile", 1, model.CheckPass, fmt.Sprintf("Contrast at phone size %.2f", mc), "")
	case mc >= 0.13:
		e.add("thumbnail.mobile", lerp(mc, 0.13, 0.20, 0.5, 0.8), model.CheckWarn, fmt.Sprintf("Contrast at phone size %.2f - fades when small", mc), "Check it at 168x94 px: bigger subject, thicker outlined text.")
	default:
		e.add("thumbnail.mobile", lerp(mc, 0.06, 0.13, 0, 0.2), model.CheckFail, fmt.Sprintf("Contrast at phone size %.2f - unreadable when small", mc), "Redesign for phone size: one big subject, strong contrast.")
	}

	scoreBenchmarkInfo(e, m)

	// --- channel rules
	if p == nil || v == nil {
		return e.result("")
	}
	// near-duplicate
	h := parseHex(m.DHash)
	if len(h) > 0 {
		minD, minTitle, compared := 1<<30, "", 0
		p.others(v.ID, func(o *vinfo) {
			d := hamming(h, o.hash)
			if d < 0 {
				return
			}
			compared++
			if d < minD {
				minD, minTitle = d, o.title
			}
		})
		switch {
		case compared == 0:
			e.info("thumbnail.duplicate", "No other thumbnails to compare")
		case minD <= 5:
			e.add("thumbnail.duplicate", 0.1, model.CheckFail, fmt.Sprintf("Almost identical to the thumbnail of '%s' (%d-bit difference)", minTitle, minD), "Design a visibly different thumbnail for this video.")
		case minD <= 10:
			e.add("thumbnail.duplicate", 0.6, model.CheckWarn, fmt.Sprintf("Very similar to the thumbnail of '%s' (%d-bit difference)", minTitle, minD), "Change the composition or colours so it is not mistaken for another video.")
		default:
			e.add("thumbnail.duplicate", 1, model.CheckPass, fmt.Sprintf("Distinct from %d other thumbnails", compared), "")
		}
	} else {
		e.info("thumbnail.duplicate", "No perceptual hash")
	}
	// branding / palette consistency
	var palettes [][]rgb
	p.others(v.ID, func(o *vinfo) {
		if len(o.colors) > 0 {
			palettes = append(palettes, o.colors)
		}
	})
	mine := parseColors(m.DominantColors)
	if len(palettes) < 4 || len(mine) == 0 {
		e.info("thumbnail.consistency", "Need 4+ analysed thumbnails of the channel")
	} else {
		brand, _ := brandColors(palettes, 0.3)
		if len(brand) == 0 {
			e.info("thumbnail.consistency", "The channel has no recurring accent colour (see channel rules)")
		} else {
			match := false
			for _, c := range mine {
				if c.neutral() {
					continue
				}
				for _, bc := range brand {
					if c.dist(bc) < 70 {
						match = true
					}
				}
			}
			if match {
				e.add("thumbnail.consistency", 1, model.CheckPass, "Uses the channel's recurring accent colour", "")
			} else {
				e.add("thumbnail.consistency", 0.5, model.CheckWarn, "Palette differs from the channel's recurring colours", "Reuse your brand accent colour or frame so subscribers recognise the video.")
			}
		}
	}
	// text style consistency
	if short {
		e.info("thumbnail.text_consistency", "Shorts are not compared with the channel's thumbnail style")
	} else {
		scoreTextConsistency(e, m, v, p)
	}
	return e.result("")
}

// designed reports whether an image shows design signals typical of a made
// thumbnail (overlay text, a large face, or a punchy, high-contrast palette).
func designed(m *model.ThumbMetrics) bool {
	return m.TextCoverage >= 0.015 || m.FaceArea >= 0.04 || (m.Colorfulness >= 45 && m.Contrast >= 0.22 && m.Saturation >= 0.4)
}
