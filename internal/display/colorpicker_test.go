package display

import (
	"testing"

	"github.com/micro-editor/micro/v2/internal/buffer"
	"github.com/micro-editor/micro/v2/internal/config"
	ulua "github.com/micro-editor/micro/v2/internal/lua"
	"github.com/micro-editor/tcell/v2"
	lua "github.com/yuin/gopher-lua"
)

func init() {
	ulua.L = lua.NewState()
	config.InitRuntimeFiles(false)
	config.InitGlobalSettings()
	config.GlobalSettings["backup"] = false
	config.GlobalSettings["fastdirty"] = true
}

func TestColorPickerReplaceTarget(t *testing.T) {
	b := buffer.NewBufferFromString("color: #ff0000;", "", buffer.BTDefault)

	cp := &ColorPicker{}
	// Cursor is on the first hex digit of the token.
	cp.SetTargetFromBuffer(b, buffer.Loc{X: 8, Y: 0})
	if !cp.HasTarget {
		t.Fatal("expected a hex target to be detected")
	}
	if cp.TargetText != "#ff0000" {
		t.Fatalf("unexpected target text %q", cp.TargetText)
	}

	// Simulate the highlight being gone by the time Enter is pressed.
	c := b.GetActiveCursor()
	c.ResetSelection()
	c.Loc = buffer.Loc{X: 0, Y: 0}

	if !cp.ReplaceTarget(b, "#00ff00") {
		t.Fatal("expected target replacement to succeed without a selection")
	}
	if got := string(b.LineBytes(0)); got != "color: #00ff00;" {
		t.Fatalf("unexpected line after replace: %q", got)
	}
}

func TestColorPickerEnterReplacesCapturedToken(t *testing.T) {
	b := buffer.NewBufferFromString("color: #ff0000;", "", buffer.BTDefault)
	cp := &ColorPicker{Open: true}
	c := b.GetActiveCursor()

	cp.SetTargetFromBuffer(b, buffer.Loc{X: 8, Y: 0})
	if !cp.HasTarget {
		t.Fatal("expected a hex target to be detected")
	}
	cp.ReplaceOnConfirm = true
	c.SetSelectionStart(cp.TargetStart)
	c.SetSelectionEnd(cp.TargetEnd)
	c.Loc = cp.TargetEnd

	// Interacting with the picker must not affect the replacement target.
	if consumed, _ := cp.HandleEvent(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModNone, "")); !consumed {
		t.Fatal("expected arrow key to be consumed")
	}

	consumed, hex := cp.HandleEvent(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone, ""))
	if !consumed || hex == "" {
		t.Fatalf("unexpected confirm result: consumed=%v hex=%q", consumed, hex)
	}
	if !cp.ReplaceOnConfirm {
		t.Fatal("replace flag lost on confirm")
	}
	if !cp.ReplaceTarget(b, hex) {
		t.Fatal("expected captured token to be deleted and replaced")
	}
	if got := string(b.LineBytes(0)); got != "color: "+hex+";" {
		t.Fatalf("unexpected line after confirm: %q", got)
	}
}

func TestColorPickerReplaceTargetStaleRange(t *testing.T) {
	b := buffer.NewBufferFromString("color: #ff0000;", "", buffer.BTDefault)

	cp := &ColorPicker{}
	cp.SetTargetFromBuffer(b, buffer.Loc{X: 8, Y: 0})
	if !cp.HasTarget {
		t.Fatal("expected a hex target to be detected")
	}

	// Shift the token within its line so the stored range is stale.
	b.Insert(buffer.Loc{X: 0, Y: 0}, "  ")
	if got := string(b.LineBytes(0)); got != "  color: #ff0000;" {
		t.Fatalf("unexpected line after shift: %q", got)
	}

	if !cp.ReplaceTarget(b, "#0000ff") {
		t.Fatal("expected stale range to be recovered by token text")
	}
	if got := string(b.LineBytes(0)); got != "  color: #0000ff;" {
		t.Fatalf("unexpected line after replace: %q", got)
	}
}
