package main

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

type parsedColor struct {
	R, G, B uint8
	A       float64 // 0..1
}

var (
	colorNumRe = regexp.MustCompile(`-?\d+(?:\.\d+)?%?`)
	hexColorRe = regexp.MustCompile(`^#?([0-9a-f]{3}|[0-9a-f]{4}|[0-9a-f]{6}|[0-9a-f]{8})$`)
)

// colorCommandPrefixes are the launcher command prefixes for the quick color viewer.
var colorCommandPrefixes = []string{"color ", "colour ", "ys ", "yanse ", "颜色 ", "hex ", "rgb ", "hsl "}

func clampF(v, lo, hi float64) float64 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func parseHexColor(s string) (parsedColor, bool) {
	m := hexColorRe.FindStringSubmatch(s)
	if m == nil {
		return parsedColor{}, false
	}
	h := m[1]
	if len(h) == 3 || len(h) == 4 {
		var b strings.Builder
		for _, c := range h {
			b.WriteRune(c)
			b.WriteRune(c)
		}
		h = b.String()
	}
	v, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		return parsedColor{}, false
	}
	if len(h) == 8 {
		return parsedColor{R: uint8(v >> 24), G: uint8(v >> 16), B: uint8(v >> 8), A: float64(uint8(v)) / 255}, true
	}
	return parsedColor{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 1}, true
}

func parseColorNumbers(s string) []string {
	return colorNumRe.FindAllString(s, -1)
}

func parseChannel(tok string) float64 {
	if strings.HasSuffix(tok, "%") {
		f, _ := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		return clampF(f, 0, 100) / 100 * 255
	}
	f, _ := strconv.ParseFloat(tok, 64)
	return clampF(f, 0, 255)
}

func parseAlpha(tok string) float64 {
	if strings.HasSuffix(tok, "%") {
		f, _ := strconv.ParseFloat(strings.TrimSuffix(tok, "%"), 64)
		return clampF(f/100, 0, 1)
	}
	f, _ := strconv.ParseFloat(tok, 64)
	return clampF(f, 0, 1)
}

func hslToRGB(h, s, l float64) (uint8, uint8, uint8) {
	h = math.Mod(math.Mod(h, 360)+360, 360) / 360
	if s == 0 {
		v := uint8(math.Round(l * 255))
		return v, v, v
	}
	var q float64
	if l < 0.5 {
		q = l * (1 + s)
	} else {
		q = l + s - l*s
	}
	p := 2*l - q
	hue := func(t float64) float64 {
		if t < 0 {
			t++
		}
		if t > 1 {
			t--
		}
		switch {
		case t < 1.0/6:
			return p + (q-p)*6*t
		case t < 0.5:
			return q
		case t < 2.0/3:
			return p + (q-p)*(2.0/3-t)*6
		}
		return p
	}
	return uint8(math.Round(hue(h+1.0/3) * 255)), uint8(math.Round(hue(h) * 255)), uint8(math.Round(hue(h-1.0/3) * 255))
}

func rgbToHSL(r, g, b uint8) (h, s, l float64) {
	rf, gf, bf := float64(r)/255, float64(g)/255, float64(b)/255
	mx := math.Max(rf, math.Max(gf, bf))
	mn := math.Min(rf, math.Min(gf, bf))
	l = (mx + mn) / 2
	if mx == mn {
		return 0, 0, l
	}
	d := mx - mn
	if l > 0.5 {
		s = d / (2 - mx - mn)
	} else {
		s = d / (mx + mn)
	}
	switch mx {
	case rf:
		h = (gf - bf) / d
		if gf < bf {
			h += 6
		}
	case gf:
		h = (bf-rf)/d + 2
	default:
		h = (rf-gf)/d + 4
	}
	return h * 60, s, l
}

// parseColorInput parses HEX (#RGB/#RRGGBB/#RRGGBBAA, with or without #),
// rgb()/rgba(), hsl()/hsla(), and bare "255,0,0" / "255 0 0" triples.
// When strict is true (no color command prefix), only unambiguous forms (#hex, rgb(...), hsl(...)) are accepted.
func parseColorInput(raw string, strict bool) (parsedColor, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(s, "hex:"), "hex"))
	if s == "" {
		return parsedColor{}, false
	}

	if strings.HasPrefix(s, "hsl") {
		nums := parseColorNumbers(s)
		if len(nums) < 3 {
			return parsedColor{}, false
		}
		h, _ := strconv.ParseFloat(strings.TrimSuffix(nums[0], "%"), 64)
		sv, _ := strconv.ParseFloat(strings.TrimSuffix(nums[1], "%"), 64)
		lv, _ := strconv.ParseFloat(strings.TrimSuffix(nums[2], "%"), 64)
		if !strings.HasSuffix(nums[1], "%") && sv <= 1 {
			sv *= 100
		}
		if !strings.HasSuffix(nums[2], "%") && lv <= 1 {
			lv *= 100
		}
		r, g, b := hslToRGB(h, clampF(sv, 0, 100)/100, clampF(lv, 0, 100)/100)
		a := 1.0
		if len(nums) >= 4 {
			a = parseAlpha(nums[3])
		}
		return parsedColor{R: r, G: g, B: b, A: a}, true
	}

	if strings.HasPrefix(s, "rgb") {
		nums := parseColorNumbers(s)
		if len(nums) < 3 {
			return parsedColor{}, false
		}
		a := 1.0
		if len(nums) >= 4 {
			a = parseAlpha(nums[3])
		}
		return parsedColor{
			R: uint8(math.Round(parseChannel(nums[0]))),
			G: uint8(math.Round(parseChannel(nums[1]))),
			B: uint8(math.Round(parseChannel(nums[2]))),
			A: a,
		}, true
	}

	if strings.HasPrefix(s, "#") {
		return parseHexColor(s)
	}
	if strict {
		return parsedColor{}, false
	}
	if c, ok := parseHexColor(s); ok {
		return c, true
	}

	// Bare "255,0,0" or "255 0 0"
	nums := parseColorNumbers(s)
	cleaned := strings.Trim(s, "() ")
	if (len(nums) == 3 || len(nums) == 4) && strings.Trim(colorNumRe.ReplaceAllString(cleaned, ""), " ,/") == "" {
		a := 1.0
		if len(nums) == 4 {
			a = parseAlpha(nums[3])
		}
		return parsedColor{
			R: uint8(math.Round(parseChannel(nums[0]))),
			G: uint8(math.Round(parseChannel(nums[1]))),
			B: uint8(math.Round(parseChannel(nums[2]))),
			A: a,
		}, true
	}
	return parsedColor{}, false
}

func formatAlpha(a float64) string {
	return strconv.FormatFloat(math.Round(a*100)/100, 'f', -1, 64)
}

// buildColorPreviewItems returns quick color viewer result capsules (preview + copy HEX / RGB / HSL).
func buildColorPreviewItems(c parsedColor) []LauncherItem {
	hex := fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
	cssColor := hex
	hexFull := hex
	rgb := fmt.Sprintf("rgb(%d, %d, %d)", c.R, c.G, c.B)
	h, s, l := rgbToHSL(c.R, c.G, c.B)
	hsl := fmt.Sprintf("hsl(%d, %d%%, %d%%)", int(math.Round(h)), int(math.Round(s*100)), int(math.Round(l*100)))

	if c.A < 1 {
		hexFull = fmt.Sprintf("%s%02X", hex, uint8(math.Round(c.A*255)))
		cssColor = hexFull
		rgb = fmt.Sprintf("rgba(%d, %d, %d, %s)", c.R, c.G, c.B, formatAlpha(c.A))
		hsl = fmt.Sprintf("hsla(%d, %d%%, %d%%, %s)", int(math.Round(h)), int(math.Round(s*100)), int(math.Round(l*100)), formatAlpha(c.A))
	}

	return []LauncherItem{
		{
			ID:       "color:preview:" + hexFull,
			Title:    hexFull,
			Subtitle: rgb + " · " + hsl + "（回车复制 HEX）",
			Action:   "copy:" + hexFull,
			Kind:     "colorpreview",
			Badge:    "预览",
			ColorHex: cssColor,
			Score:    2700,
		},
		{
			ID:       "color:hex:" + hexFull,
			Title:    hexFull,
			Subtitle: "复制 HEX 十六进制色值",
			Action:   "copy:" + hexFull,
			Kind:     "colorvalue",
			Badge:    "HEX",
			ColorHex: cssColor,
			Score:    2690,
		},
		{
			ID:       "color:rgb:" + hexFull,
			Title:    rgb,
			Subtitle: "复制 RGB 色值",
			Action:   "copy:" + rgb,
			Kind:     "colorvalue",
			Badge:    "RGB",
			ColorHex: cssColor,
			Score:    2680,
		},
		{
			ID:       "color:hsl:" + hexFull,
			Title:    hsl,
			Subtitle: "复制 HSL 色值",
			Action:   "copy:" + hsl,
			Kind:     "colorvalue",
			Badge:    "HSL",
			ColorHex: cssColor,
			Score:    2670,
		},
	}
}

// detectColorQuery checks whether the launcher query is a quick color viewer command.
func detectColorQuery(q string) ([]LauncherItem, bool) {
	lower := strings.ToLower(strings.TrimSpace(q))
	for _, p := range colorCommandPrefixes {
		if strings.HasPrefix(lower, p) {
			rest := strings.TrimSpace(q[len(p):])
			// "rgb 255 0 0" / "hsl 0 100 50" keep their format hint
			if p == "rgb " || p == "hsl " {
				rest = strings.TrimSpace(p) + "(" + rest + ")"
			}
			if c, ok := parseColorInput(rest, false); ok {
				return buildColorPreviewItems(c), true
			}
			return nil, false
		}
	}
	// Bare unambiguous forms: #ff0000, rgb(...), hsl(...)
	if c, ok := parseColorInput(lower, true); ok {
		return buildColorPreviewItems(c), true
	}
	return nil, false
}
