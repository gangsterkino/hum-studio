package desk

import (
	"fmt"
	"github.com/egoist/mygo/ui"
	"humstudio/engine"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func editor(t *testing.T, w, h int) (*Studio, *ui.Tester) {
	t.Helper()
	d := New(engine.Demo(), "")
	d.silent = true
	view := ui.NewTester(d.View, float32(w), float32(h))
	view.Frame()
	return d, view
}
func savePNG(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	if dir := os.Getenv("HUM_TEST_SHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err = png.Encode(f, view.Image()); err != nil {
			t.Fatal(err)
		}
	}
}
func click(t *testing.T, d *Studio, v *ui.Tester, key string) {
	t.Helper()
	for _, z := range d.zones {
		if z.key == key {
			v.ClickAt(ui.Point{X: cx(z.r), Y: mid(z.r)})
			v.Frame()
			return
		}
	}
	t.Fatalf("no control %q", key)
}
func TestViews(t *testing.T) {
	d, v := editor(t, 1512, 936)
	savePNG(t, v, "main")
	click(t, d, v, "tab:2")
	if d.editorTab != 2 {
		t.Fatal("mixer did not open")
	}
	savePNG(t, v, "mixer")
	click(t, d, v, "tab:1")
	savePNG(t, v, "lyrics")
	click(t, d, v, "tab:0")
	click(t, d, v, "assist")
	v.Advance(time.Second / 2)
	savePNG(t, v, "assistant")
	if !v.HasText("编曲助手") {
		t.Fatal(v.Texts())
	}
}
func TestSizes(t *testing.T) {
	for _, size := range [][2]int{{1280, 720}, {1040, 670}, {1920, 1080}} {
		d, v := editor(t, size[0], size[1])
		savePNG(t, v, fmt.Sprintf("view-%d", size[0]))
		if len(d.zones) < 60 {
			t.Fatal(len(d.zones))
		}
	}
}
