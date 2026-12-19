package ui

import (
	"math"
	"strconv"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// rgb is a 24-bit color the gradient-heavy renderers work in. Drawing a frame in
// the aurora style colors thousands of cells individually, and going through a
// lipgloss.Style for each one costs an allocation-heavy render per cell; these
// helpers emit the escape sequence directly when the terminal has true color and
// fall back to lipgloss (which degrades to 256/16/no color) when it does not.
type rgb struct{ r, g, b uint8 }

var rgbWhite = rgb{0xff, 0xff, 0xff}

// toRGB parses a #rrggbb lipgloss color; anything else reads as white.
func toRGB(c lipgloss.Color) rgb {
	hex := string(c)
	if len(hex) != 7 || hex[0] != '#' {
		return rgbWhite
	}
	return rgb{parseHexByte(hex, 1), parseHexByte(hex, 3), parseHexByte(hex, 5)}
}

func (c rgb) color() lipgloss.Color {
	const digits = "0123456789abcdef"
	return lipgloss.Color([]byte{'#',
		digits[c.r>>4], digits[c.r&0xf],
		digits[c.g>>4], digits[c.g&0xf],
		digits[c.b>>4], digits[c.b&0xf]})
}

// mixRGB blends a toward b by t (0 = a, 1 = b).
func mixRGB(a, b rgb, t float64) rgb {
	t = clamp01(t)
	mix := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*t + 0.5) }
	return rgb{mix(a.r, b.r), mix(a.g, b.g), mix(a.b, b.b)}
}

// rampRGB samples ramp at t (0..1).
func rampRGB(t float64, ramp []colorStop) rgb {
	t = clamp01(t)
	if len(ramp) == 0 {
		return rgbWhite
	}
	stop := func(s colorStop) rgb { return rgb{uint8(s.red), uint8(s.green), uint8(s.blue)} }
	if len(ramp) == 1 || t <= ramp[0].pos {
		return stop(ramp[0])
	}
	for i := 1; i < len(ramp); i++ {
		if t > ramp[i].pos {
			continue
		}
		prev, next := ramp[i-1], ramp[i]
		span := next.pos - prev.pos
		if span <= 0 {
			return stop(next)
		}
		frac := (t - prev.pos) / span
		return rgb{
			uint8(math.Round(prev.red + (next.red-prev.red)*frac)),
			uint8(math.Round(prev.green + (next.green-prev.green)*frac)),
			uint8(math.Round(prev.blue + (next.blue-prev.blue)*frac)),
		}
	}
	return stop(ramp[len(ramp)-1])
}

// rampFromColors spreads colors evenly over 0..1.
func rampFromColors(colors ...lipgloss.Color) []colorStop {
	ramp := make([]colorStop, len(colors))
	denom := math.Max(1, float64(len(colors)-1))
	for i, c := range colors {
		v := toRGB(c)
		ramp[i] = colorStop{pos: float64(i) / denom, red: float64(v.r), green: float64(v.g), blue: float64(v.b)}
	}
	return ramp
}

func appendRGB(buf []byte, c rgb) []byte {
	buf = strconv.AppendUint(buf, uint64(c.r), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.g), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.b), 10)
	return buf
}

const sgrReset = "\x1b[0m"

// paintFG renders s in foreground color c.
func paintFG(c rgb, s string) string {
	if !trueColorAvailable() {
		return lipgloss.NewStyle().Foreground(c.color()).Render(s)
	}
	buf := make([]byte, 0, len(s)+24)
	buf = append(buf, "\x1b[38;2;"...)
	buf = appendRGB(buf, c)
	buf = append(buf, 'm')
	buf = append(buf, s...)
	buf = append(buf, sgrReset...)
	return string(buf)
}

// paintBold renders s bold in foreground color c.
func paintBold(c rgb, s string) string {
	if !trueColorAvailable() {
		return lipgloss.NewStyle().Foreground(c.color()).Bold(true).Render(s)
	}
	buf := make([]byte, 0, len(s)+26)
	buf = append(buf, "\x1b[1;38;2;"...)
	buf = appendRGB(buf, c)
	buf = append(buf, 'm')
	buf = append(buf, s...)
	buf = append(buf, sgrReset...)
	return string(buf)
}

// paintChip renders s bold in fg on a solid bg: the inverse "pill" used for
// panel titles and keycaps.
func paintChip(fg, bg rgb, s string) string {
	if !trueColorAvailable() {
		return lipgloss.NewStyle().Foreground(fg.color()).Background(bg.color()).Bold(true).Render(s)
	}
	buf := make([]byte, 0, len(s)+44)
	buf = append(buf, "\x1b[1;38;2;"...)
	buf = appendRGB(buf, fg)
	buf = append(buf, ";48;2;"...)
	buf = appendRGB(buf, bg)
	buf = append(buf, 'm')
	buf = append(buf, s...)
	buf = append(buf, sgrReset...)
	return string(buf)
}

// padVisible right-pads s with spaces to width visible cells.
func padVisible(s string, width int) string {
	if gap := width - lipgloss.Width(s); gap > 0 {
		return s + strings.Repeat(" ", gap)
	}
	return s
}

// centerVisible centers s within width visible cells.
func centerVisible(s string, width int) string {
	gap := width - lipgloss.Width(s)
	if gap <= 0 {
		return s
	}
	left := gap / 2
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", gap-left)
}
