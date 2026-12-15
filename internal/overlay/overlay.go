package overlay

import (
	"strings"
	"sync"

	"github.com/micro-editor/micro/v2/internal/config"
	"github.com/micro-editor/micro/v2/internal/screen"
	"github.com/micro-editor/tcell/v2"
)

type KeyHandler func(key string) bool
type MouseHandler func(x, y int, button, action string) bool
type DrawHandler func(w *Window)

// Window is a floating overlay window.
type Window struct {
	X, Y, W, H int
	Opened     bool
	Owner      string

	onDraw  DrawHandler
	onKey   KeyHandler
	onMouse MouseHandler

	mu sync.Mutex
}

var (
	mu      sync.Mutex
	windows []*Window
)

// New creates a new overlay window (not opened yet).
func New(x, y, w, h int, owner string) *Window {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &Window{X: x, Y: y, W: w, H: h, Owner: owner}
}

func (w *Window) OnDraw(fn DrawHandler)   { w.mu.Lock(); w.onDraw = fn; w.mu.Unlock() }
func (w *Window) OnKey(fn KeyHandler)     { w.mu.Lock(); w.onKey = fn; w.mu.Unlock() }
func (w *Window) OnMouse(fn MouseHandler) { w.mu.Lock(); w.onMouse = fn; w.mu.Unlock() }

func (w *Window) Open() {
	w.mu.Lock()
	w.Opened = true
	w.mu.Unlock()

	mu.Lock()
	defer mu.Unlock()
	// move to top if already present
	for i, ww := range windows {
		if ww == w {
			windows = append(windows[:i], windows[i+1:]...)
			windows = append(windows, w)
			return
		}
	}
	windows = append(windows, w)
}

func (w *Window) Close() {
	w.mu.Lock()
	w.Opened = false
	w.mu.Unlock()

	mu.Lock()
	defer mu.Unlock()
	for i, ww := range windows {
		if ww == w {
			windows = append(windows[:i], windows[i+1:]...)
			return
		}
	}
}

func (w *Window) IsOpen() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.Opened
}

// SetCell sets a cell in window-relative coordinates.
// Coordinates outside the window are ignored.
func (w *Window) SetCell(x, y int, ch string, fg, bg string) {
	if x < 0 || y < 0 || x >= w.W || y >= w.H {
		return
	}
	r := ' '
	if ch != "" {
		for _, rr := range ch {
			r = rr
			break
		}
	}
	style := config.DefStyle
	fg = strings.TrimSpace(fg)
	bg = strings.TrimSpace(bg)
	if fg != "" || bg != "" {
		fgs := fg
		bgs := bg
		if fgs == "" {
			fgs = "default"
		}
		if bgs == "" {
			bgs = "default"
		}
		style = style.Foreground(tcell.GetColor(fgs)).Background(tcell.GetColor(bgs))
	}
	screen.SetContent(w.X+x, w.Y+y, r, nil, style)
}

// List returns a snapshot of open windows in draw order (bottom to top).
func List() []*Window {
	mu.Lock()
	defer mu.Unlock()
	out := make([]*Window, len(windows))
	copy(out, windows)
	return out
}

// Topmost returns the topmost open window, or nil.
func Topmost() *Window {
	mu.Lock()
	defer mu.Unlock()
	if len(windows) == 0 {
		return nil
	}
	return windows[len(windows)-1]
}

func HasOpen() bool {
	mu.Lock()
	defer mu.Unlock()
	return len(windows) > 0
}

// CloseTopmost closes the topmost window. Returns true if one was closed.
func CloseTopmost() bool {
	mu.Lock()
	if len(windows) == 0 {
		mu.Unlock()
		return false
	}
	w := windows[len(windows)-1]
	windows = windows[:len(windows)-1]
	mu.Unlock()

	w.mu.Lock()
	w.Opened = false
	w.mu.Unlock()
	return true
}

// CloseAll closes all overlay windows.
func CloseAll() {
	mu.Lock()
	ws := windows
	windows = nil
	mu.Unlock()
	for _, w := range ws {
		w.mu.Lock()
		w.Opened = false
		w.mu.Unlock()
	}
}

// CloseByOwner closes all windows owned by the given plugin name.
func CloseByOwner(owner string) {
	if owner == "" {
		return
	}
	mu.Lock()
	kept := make([]*Window, 0, len(windows))
	var closed []*Window
	for _, w := range windows {
		if w.Owner == owner {
			closed = append(closed, w)
		} else {
			kept = append(kept, w)
		}
	}
	windows = kept
	mu.Unlock()
	for _, w := range closed {
		w.mu.Lock()
		w.Opened = false
		w.mu.Unlock()
	}
}

// DrawAll draws all open overlays in order. Errors/panics from callbacks
// should be handled by callers (Lua wrapper).
func (w *Window) Draw() {
	w.mu.Lock()
	fn := w.onDraw
	opened := w.Opened
	w.mu.Unlock()
	if !opened || fn == nil {
		return
	}
	fn(w)
}

func (w *Window) HandleKey(key string) bool {
	w.mu.Lock()
	fn := w.onKey
	opened := w.Opened
	w.mu.Unlock()
	if !opened || fn == nil {
		return false
	}
	return fn(key)
}

func (w *Window) HandleMouse(x, y int, button, action string) bool {
	w.mu.Lock()
	fn := w.onMouse
	opened := w.Opened
	w.mu.Unlock()
	if !opened || fn == nil {
		return false
	}
	return fn(x, y, button, action)
}
