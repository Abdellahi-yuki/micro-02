package display

import (
	"fmt"
	"math"
	"strings"

	"github.com/micro-editor/micro/v2/internal/buffer"
	"github.com/micro-editor/micro/v2/internal/config"
	"github.com/micro-editor/micro/v2/internal/screen"
	"github.com/micro-editor/micro/v2/internal/util"
	"github.com/micro-editor/tcell/v2"
)

// ColorPicker is a small on-screen color picker widget.
// It draws on top of the editor and can be driven by keys/mouse.
type ColorPicker struct {
	Open bool
	X, Y int

	// Hue in degrees [0,360). Sat/Val in [0,1].
	Hue float64
	Sat float64
	Val float64

	// Optional replacement target (hex color token under cursor when opened).
	HasTarget   bool
	TargetBuf   *buffer.Buffer
	TargetStart buffer.Loc
	TargetEnd   buffer.Loc

	// Saved buffer/token text so we only replace if the original token is still there.
	TargetLine     int
	TargetText     string
	TargetLineText string

	// Set when the picker was opened on a hex token. Kept separate from
	// HasTarget so a stray ClearTarget cannot turn a replace into an insert.
	ReplaceOnConfirm bool

	// Saved cursor/selection state to restore on cancel.
	HasOrigState  bool
	OrigBuf       *buffer.Buffer
	OrigLoc       buffer.Loc
	OrigSelStart  buffer.Loc
	OrigSelEnd    buffer.Loc
	OrigHadSelect bool
}

// Global picker instance used by the editor.
var ColorPickerWidget = &ColorPicker{
	X:   4,
	Y:   2,
	Hue: 0,
	Sat: 1,
	Val: 1,
}

const (
	cpSVWidth  = 56
	cpSVHeight = 22
	cpPadX     = 1
	cpPadY     = 1
)

func (cp *ColorPicker) innerWidth() int {
	return cpSVWidth
}

func (cp *ColorPicker) Width() int {
	return cp.innerWidth() + cpPadX*2
}

func (cp *ColorPicker) Height() int {
	// padding + hue row + SV area + hex row + help row + padding
	return cpPadY + 1 + cpSVHeight + 1 + 1 + cpPadY
}

// OpenAt opens the picker at the given position, clamped to screen.
func (cp *ColorPicker) OpenAt(x, y int) {
	w, h := screen.Screen.Size()
	cp.X = x
	cp.Y = y
	if cp.X < 0 {
		cp.X = 0
	}
	if cp.Y < 0 {
		cp.Y = 0
	}
	if cp.X+cp.Width() > w {
		cp.X = w - cp.Width()
	}
	if cp.Y+cp.Height() > h {
		cp.Y = h - cp.Height()
	}
	if cp.X < 0 {
		cp.X = 0
	}
	if cp.Y < 0 {
		cp.Y = 0
	}
	cp.Open = true
}

func (cp *ColorPicker) Toggle() {
	if cp.Open {
		cp.Open = false
		return
	}
	w, h := screen.Screen.Size()
	cp.OpenAt((w-cp.Width())/2, (h-cp.Height())/2)
}

func (cp *ColorPicker) Close() {
	cp.Open = false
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

func clampHue(h float64) float64 {
	for h < 0 {
		h += 360
	}
	for h >= 360 {
		h -= 360
	}
	return h
}

// SelectedColor returns the currently selected color.
func (cp *ColorPicker) SelectedColor() tcell.Color {
	r, g, b := hsvToRGB(cp.Hue, cp.Sat, cp.Val)
	return tcell.NewRGBColor(int32(r), int32(g), int32(b))
}

// SelectedHex returns the selected color as #RRGGBB.
func (cp *ColorPicker) SelectedHex() string {
	r, g, b := hsvToRGB(cp.Hue, cp.Sat, cp.Val)
	return fmt.Sprintf("#%02X%02X%02X", r, g, b)
}

func hsvToRGB(h, s, v float64) (int, int, int) {
	h = clampHue(h)
	s = clamp01(s)
	v = clamp01(v)

	c := v * s
	x := c * (1 - math.Abs(math.Mod(h/60.0, 2)-1))
	m := v - c

	var rp, gp, bp float64
	switch {
	case h < 60:
		rp, gp, bp = c, x, 0
	case h < 120:
		rp, gp, bp = x, c, 0
	case h < 180:
		rp, gp, bp = 0, c, x
	case h < 240:
		rp, gp, bp = 0, x, c
	case h < 300:
		rp, gp, bp = x, 0, c
	default:
		rp, gp, bp = c, 0, x
	}

	r := int(math.Round((rp + m) * 255))
	g := int(math.Round((gp + m) * 255))
	b := int(math.Round((bp + m) * 255))
	if r < 0 {
		r = 0
	}
	if r > 255 {
		r = 255
	}
	if g < 0 {
		g = 0
	}
	if g > 255 {
		g = 255
	}
	if b < 0 {
		b = 0
	}
	if b > 255 {
		b = 255
	}
	return r, g, b
}

func contrastFGColor(r, g, b int) tcell.Color {
	lum := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
	if lum > 140 {
		return tcell.ColorBlack
	}
	return tcell.ColorWhite
}

// Draw renders the picker on top of existing screen contents.
func (cp *ColorPicker) Draw() {
	if !cp.Open {
		return
	}

	// Clamp to screen in case of resize.
	sw, sh := screen.Screen.Size()
	w := cp.Width()
	h := cp.Height()
	if cp.X+w > sw {
		cp.X = sw - w
	}
	if cp.Y+h > sh {
		cp.Y = sh - h
	}
	if cp.X < 0 {
		cp.X = 0
	}
	if cp.Y < 0 {
		cp.Y = 0
	}

	defStyle := config.DefStyle
	bgStyle := defStyle.Foreground(tcell.ColorWhite).Background(tcell.ColorDarkSlateGray)
	textStyle := bgStyle

	x0, y0 := cp.X, cp.Y

	// Fill background (padding).
	for yy := 0; yy < h; yy++ {
		for xx := 0; xx < w; xx++ {
			screen.SetContent(x0+xx, y0+yy, ' ', nil, bgStyle)
		}
	}

	svX := x0 + cpPadX
	hueY := y0 + cpPadY

	// Horizontal hue slider (top). Left = 0 deg, right = 360 deg.
	selHueCol := int(math.Round((cp.Hue / 360.0) * float64(cpSVWidth-1)))
	if selHueCol < 0 {
		selHueCol = 0
	}
	if selHueCol >= cpSVWidth {
		selHueCol = cpSVWidth - 1
	}
	for col := 0; col < cpSVWidth; col++ {
		hue := (float64(col) / float64(cpSVWidth-1)) * 360.0
		r, g, b := hsvToRGB(hue, 1, 1)
		bg := tcell.NewRGBColor(int32(r), int32(g), int32(b))
		st := defStyle.Background(bg).Foreground(contrastFGColor(r, g, b))
		ch := ' '
		if col == selHueCol {
			ch = '▼'
		}
		screen.SetContent(svX+col, hueY, ch, nil, st)
	}

	// SV square (saturation left->right = 0->1, value top->bottom = 1->0)
	svY := hueY + 1
	selSVCol := int(math.Round(cp.Sat * float64(cpSVWidth-1)))
	selSVRow := int(math.Round((1.0 - cp.Val) * float64(cpSVHeight-1)))
	if selSVCol < 0 {
		selSVCol = 0
	}
	if selSVCol >= cpSVWidth {
		selSVCol = cpSVWidth - 1
	}
	if selSVRow < 0 {
		selSVRow = 0
	}
	if selSVRow >= cpSVHeight {
		selSVRow = cpSVHeight - 1
	}

	for row := 0; row < cpSVHeight; row++ {
		v := 1.0 - (float64(row) / float64(cpSVHeight-1))
		for col := 0; col < cpSVWidth; col++ {
			s := float64(col) / float64(cpSVWidth-1)
			r, g, b := hsvToRGB(cp.Hue, s, v)
			bg := tcell.NewRGBColor(int32(r), int32(g), int32(b))
			st := defStyle.Background(bg).Foreground(contrastFGColor(r, g, b))
			ch := ' '
			if row == selSVRow && col == selSVCol {
				ch = '●'
			}
			screen.SetContent(svX+col, svY+row, ch, nil, st)
		}
	}

	// Hex + preview line
	hex := cp.SelectedHex()
	hr, hg, hb := hsvToRGB(cp.Hue, cp.Sat, cp.Val)
	previewStyle := defStyle.Background(tcell.NewRGBColor(int32(hr), int32(hg), int32(hb))).Foreground(contrastFGColor(hr, hg, hb))
	labelY := svY + cpSVHeight
	for xx := 0; xx < w; xx++ {
		screen.SetContent(x0+xx, labelY, ' ', nil, textStyle)
	}
	label := " " + hex + " "
	for i, r := range []rune(label) {
		if svX+i >= x0+w-cpPadX {
			break
		}
		screen.SetContent(svX+i, labelY, r, nil, textStyle)
	}
	px := svX + len([]rune(label)) + 1
	for i := 0; i < 6 && px+i < x0+w-cpPadX; i++ {
		screen.SetContent(px+i, labelY, ' ', nil, previewStyle)
	}

	// Help line
	helpY := labelY + 1
	for xx := 0; xx < w; xx++ {
		screen.SetContent(x0+xx, helpY, ' ', nil, textStyle)
	}
	help := " Arrows SV  [] Hue  Enter"
	for i, r := range []rune(help) {
		if svX+i >= x0+w-cpPadX {
			break
		}
		screen.SetContent(svX+i, helpY, r, nil, textStyle)
	}
}

// HandleEvent processes a key or mouse event while the picker is open.
// It returns (consumed, insertHex). If insertHex is non-empty the caller
// should insert it into the active buffer. consumed is true when the event
// was handled by the picker (and should not be forwarded to the editor).
func (cp *ColorPicker) HandleEvent(ev tcell.Event) (bool, string) {
	if !cp.Open {
		return false, ""
	}

	switch e := ev.(type) {
	case *tcell.EventKey:
		switch e.Key() {
		case tcell.KeyEscape, tcell.KeyCtrlC:
			cp.Close()
			cp.ClearTarget()
			return true, ""
		case tcell.KeyEnter:
			hex := cp.SelectedHex()
			cp.Close()
			return true, hex
		case tcell.KeyLeft:
			cp.Sat -= 1.0 / float64(cpSVWidth-1)
			cp.Sat = clamp01(cp.Sat)
			return true, ""
		case tcell.KeyRight:
			cp.Sat += 1.0 / float64(cpSVWidth-1)
			cp.Sat = clamp01(cp.Sat)
			return true, ""
		case tcell.KeyUp:
			cp.Val += 1.0 / float64(cpSVHeight-1)
			cp.Val = clamp01(cp.Val)
			return true, ""
		case tcell.KeyDown:
			cp.Val -= 1.0 / float64(cpSVHeight-1)
			cp.Val = clamp01(cp.Val)
			return true, ""
		case tcell.KeyRune:
			switch e.Rune() {
			case '[', '-', '_':
				cp.Hue = clampHue(cp.Hue - 5)
				return true, ""
			case ']', '=', '+':
				cp.Hue = clampHue(cp.Hue + 5)
				return true, ""
			}
			// swallow other runes while picker is open
			return true, ""
		default:
			// swallow other keys
			return true, ""
		}
	case *tcell.EventMouse:
		mx, my := e.Position()
		btn := e.Buttons()
		if btn&tcell.Button1 != 0 {
			svX := cp.X + cpPadX
			hueY := cp.Y + cpPadY
			svY := hueY + 1

			// click/drag in hue slider
			if mx >= svX && mx < svX+cpSVWidth && my == hueY {
				col := mx - svX
				cp.Hue = clampHue((float64(col) / float64(cpSVWidth-1)) * 360.0)
				return true, ""
			}
			// click/drag in SV square
			if mx >= svX && mx < svX+cpSVWidth && my >= svY && my < svY+cpSVHeight {
				col := mx - svX
				row := my - svY
				cp.Sat = clamp01(float64(col) / float64(cpSVWidth-1))
				cp.Val = clamp01(1.0 - (float64(row) / float64(cpSVHeight-1)))
				return true, ""
			}
			// click outside closes
			if mx < cp.X || mx >= cp.X+cp.Width() || my < cp.Y || my >= cp.Y+cp.Height() {
				cp.Close()
				cp.ClearTarget()
				return true, ""
			}
			return true, ""
		}
		// consume other mouse events (motion/scroll) while open
		return true, ""
	}

	// swallow other events while open
	return true, ""
}

func (cp *ColorPicker) ClearTarget() {
	cp.HasTarget = false
	cp.TargetBuf = nil
	cp.TargetLine = -1
	cp.TargetText = ""
	cp.TargetLineText = ""
}

// SetTargetFromBuffer detects a hex color token at/around loc and, if found,
// stores it as the replacement target and sets the picker color to it.
func (cp *ColorPicker) SetTargetFromBuffer(b *buffer.Buffer, loc buffer.Loc) {
	cp.ClearTarget()
	if b == nil || loc.Y < 0 || loc.Y >= b.LinesNum() {
		return
	}
	lineBytes := b.LineBytes(loc.Y)
	line := util.String(lineBytes)
	if line == "" {
		return
	}

	// Cursor X is a character/rune index in micro's buffer coords.
	// Convert to byte offset for ASCII hex scanning.
	byteOff := 0
	ri := 0
	for i := range line {
		if ri == loc.X {
			byteOff = i
			break
		}
		ri++
		byteOff = len(line)
	}
	if loc.X <= 0 {
		byteOff = 0
	} else if loc.X >= util.CharacterCount(lineBytes) {
		byteOff = len(line)
	}

	// Allow matching when cursor is just after the token.
	probe := byteOff
	if probe == len(line) && probe > 0 {
		probe--
	}
	// If on whitespace/punct after token, also try one char left.
	candidates := []int{byteOff, probe}
	if byteOff > 0 {
		candidates = append(candidates, byteOff-1)
	}

	for _, x := range candidates {
		if x < 0 || x > len(line) {
			continue
		}
		left := x
		if left == len(line) && left > 0 {
			left--
		}
		start := -1
		for i := left; i >= 0; i-- {
			c := line[i]
			if c == '#' {
				start = i
				break
			}
			if !isHexDigit(c) {
				break
			}
		}
		if start == -1 {
			if left >= 0 && left < len(line) && line[left] == '#' {
				start = left
			} else {
				continue
			}
		}
		end := start + 1
		for end < len(line) && isHexDigit(line[end]) {
			end++
		}
		if x < start || x > end {
			continue
		}
		token := line[start:end]
		r, g, bb, ok := parseHexColor(token)
		if !ok {
			continue
		}
		startChar := util.CharacterCount([]byte(line[:start]))
		endChar := util.CharacterCount([]byte(line[:end]))
		cp.HasTarget = true
		cp.TargetBuf = b
		cp.TargetStart = buffer.Loc{X: startChar, Y: loc.Y}
		cp.TargetEnd = buffer.Loc{X: endChar, Y: loc.Y}
		cp.TargetLine = loc.Y
		cp.TargetText = token
		cp.TargetLineText = line
		cp.SetRGB(r, g, bb)
		return
	}
}

func (cp *ColorPicker) SetRGB(r, g, b int) {
	h, s, v := rgbToHSV(r, g, b)
	cp.Hue = h
	cp.Sat = s
	cp.Val = v
}

// ReplaceTarget explicitly deletes the hex token captured when the picker was
// opened and inserts newHex in its place.
//
// It does not depend on the live cursor selection. The token's text and line
// are remembered at open time; on confirm the token is located on that line
// and removed with an explicit buffer Remove before the new hex is inserted.
func (cp *ColorPicker) ReplaceTarget(b *buffer.Buffer, newHex string) bool {
	if b == nil {
		return false
	}
	// Last resort: if the captured text was cleared for any reason, detect
	// the token again from the cursor (which was left at the token's end).
	if cp.TargetText == "" {
		if c := b.GetActiveCursor(); c != nil {
			cp.SetTargetFromBuffer(b, c.Loc)
		}
	}
	if cp.TargetText == "" {
		return false
	}
	y := cp.TargetLine
	if y < 0 || y >= b.LinesNum() {
		return false
	}

	line := string(b.LineBytes(y))
	// Find the remembered token on its line, preferring the occurrence
	// closest to where the cursor was when the picker opened.
	found := -1
	bestDist := int(^uint(0) >> 1)
	for from := 0; from < len(line); {
		i := strings.Index(line[from:], cp.TargetText)
		if i < 0 {
			break
		}
		i += from
		after := i + len(cp.TargetText)
		beforeOK := i == 0 || (!isHexDigit(line[i-1]) && line[i-1] != '#')
		afterOK := after >= len(line) || !isHexDigit(line[after])
		if beforeOK && afterOK {
			startX := util.CharacterCount([]byte(line[:i]))
			d := startX - cp.TargetStart.X
			if d < 0 {
				d = -d
			}
			if d < bestDist {
				bestDist = d
				found = i
			}
		}
		from = i + 1
	}
	if found < 0 {
		return false
	}

	start := buffer.Loc{X: util.CharacterCount([]byte(line[:found])), Y: y}
	end := buffer.Loc{X: start.X + util.CharacterCountInString(cp.TargetText), Y: y}

	// Explicitly delete the old token, then insert the new one.
	b.Remove(start, end)
	b.Insert(start, newHex)
	if c := b.GetActiveCursor(); c != nil {
		c.ResetSelection()
		c.GotoLoc(buffer.Loc{X: start.X + util.CharacterCountInString(newHex), Y: y})
	}
	return true
}

func isHexDigit(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'f') || (b >= 'A' && b <= 'F')
}

func parseHexColor(s string) (int, int, int, bool) {
	if s == "" || s[0] != '#' {
		return 0, 0, 0, false
	}
	hex := strings.TrimPrefix(s, "#")
	switch len(hex) {
	case 3:
		r, ok1 := parseHexByte(string(hex[0]) + string(hex[0]))
		g, ok2 := parseHexByte(string(hex[1]) + string(hex[1]))
		b, ok3 := parseHexByte(string(hex[2]) + string(hex[2]))
		if ok1 && ok2 && ok3 {
			return r, g, b, true
		}
	case 6, 8: // ignore alpha for 8-digit
		r, ok1 := parseHexByte(hex[0:2])
		g, ok2 := parseHexByte(hex[2:4])
		b, ok3 := parseHexByte(hex[4:6])
		if ok1 && ok2 && ok3 {
			return r, g, b, true
		}
	}
	return 0, 0, 0, false
}

func parseHexByte(s string) (int, bool) {
	if len(s) != 2 {
		return 0, false
	}
	var v int
	for i := 0; i < 2; i++ {
		v <<= 4
		c := s[i]
		switch {
		case c >= '0' && c <= '9':
			v |= int(c - '0')
		case c >= 'a' && c <= 'f':
			v |= int(c-'a') + 10
		case c >= 'A' && c <= 'F':
			v |= int(c-'A') + 10
		default:
			return 0, false
		}
	}
	return v, true
}

func rgbToHSV(r, g, b int) (float64, float64, float64) {
	rf := float64(r) / 255.0
	gf := float64(g) / 255.0
	bf := float64(b) / 255.0

	max := rf
	if gf > max {
		max = gf
	}
	if bf > max {
		max = bf
	}
	min := rf
	if gf < min {
		min = gf
	}
	if bf < min {
		min = bf
	}
	d := max - min

	v := max
	s := 0.0
	if max != 0 {
		s = d / max
	}

	h := 0.0
	if d != 0 {
		switch max {
		case rf:
			h = (gf - bf) / d
			if gf < bf {
				h += 6
			}
		case gf:
			h = (bf-rf)/d + 2
		case bf:
			h = (rf-gf)/d + 4
		}
		h *= 60
	}
	return clampHue(h), clamp01(s), clamp01(v)
}
