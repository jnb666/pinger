// SDL3 wrapper for simple GUI app
package gui

import (
	"fmt"
	"image/color"
	"path/filepath"
	"runtime"

	"github.com/Zyko0/go-sdl3/sdl"
	"github.com/Zyko0/go-sdl3/ttf"
)

const (
	FontFile        = "Roboto-Regular.ttf"
	DefaultFontSize = 12
)

const (
	AlignLeft Alignment = iota
	AlignRight
	AlignCenter
)

type Alignment int

type GUI struct {
	win   *sdl.Window
	r     *sdl.Renderer
	fonts map[float32]*Font
	font  *Font
	keys  map[sdl.Keycode]func()
}

type Font struct {
	font  *ttf.Font
	cache map[string]*sdl.Texture
}

func New(title string, width, height int) (g *GUI, err error) {
	if err = sdl.LoadLibrary(libraryPath(sdl.Path())); err != nil {
		return
	}
	if err = sdl.SetHint(sdl.HINT_VIDEO_ALLOW_SCREENSAVER, "1"); err != nil {
		return
	}
	if err = sdl.Init(sdl.INIT_VIDEO); err != nil {
		return
	}
	if err = ttf.LoadLibrary(libraryPath(ttf.Path())); err != nil {
		return
	}
	if err = ttf.Init(); err != nil {
		return
	}
	scale := 1
	if runtime.GOOS != "darwin" {
		scale = 2
	}
	g = &GUI{fonts: map[float32]*Font{}, keys: map[sdl.Keycode]func(){}}
	g.win, g.r, err = sdl.CreateWindowAndRenderer(title, width*scale, height*scale, 0)
	if err != nil {
		return
	}
	g.r.SetScale(float32(scale), float32(scale))
	err = g.r.SetVSync(1)
	if err != nil {
		return
	}
	g.SetFont(DefaultFontSize)
	return
}

func (g *GUI) Destroy() {
	for _, font := range g.fonts {
		font.destroy()
	}
	g.r.Destroy()
	g.win.Destroy()
	ttf.Quit()
	sdl.Quit()
}

func (g *GUI) OnKey(key sdl.Keycode, fn func()) {
	g.keys[key] = fn
}

func (g *GUI) PollEvents() bool {
	var ev sdl.Event
	for sdl.PollEvent(&ev) {
		switch ev.Type {
		case sdl.EVENT_QUIT:
			return false
		case sdl.EVENT_KEY_DOWN:
			e := ev.KeyboardEvent()
			if handler, ok := g.keys[e.Key]; ok && !e.Repeat {
				handler()
			}
			if e.Key == sdl.K_ESCAPE {
				return false
			}
		}
	}
	return true
}

func (g *GUI) SetColor(col color.RGBA) {
	g.r.SetDrawColor(col.R, col.G, col.B, col.A)
}

func (g *GUI) Clear() {
	g.r.Clear()
}

func (g *GUI) Present() {
	g.r.Present()
}

func (g *GUI) DrawLine(x1, y1, x2, y2 float32) {
	g.r.RenderLine(x1, y1, x2, y2)
}

func (g *GUI) DrawRect(x, y, w, h float32) {
	g.r.RenderRect(&sdl.FRect{X: x, Y: y, W: w, H: h})
}

func (g *GUI) FillRect(x, y, w, h float32) {
	g.r.RenderFillRect(&sdl.FRect{X: x, Y: y, W: w, H: h})
}

func (g *GUI) DrawText(x, y float32, align Alignment, format string, args ...any) {
	tex, err := g.font.render(g.r, format, args...)
	if err != nil {
		panic(err)
	}
	if align == AlignRight {
		x -= float32(tex.W)
	} else if align == AlignCenter {
		x -= float32(tex.W) / 2
	}
	g.r.RenderTexture(tex, nil, &sdl.FRect{X: x, Y: y, W: float32(tex.W), H: float32(tex.H)})
}

func (g *GUI) SetFont(size float32) {
	if font, ok := g.fonts[size]; ok {
		g.font = font
		return
	}
	_, cfile, _, _ := runtime.Caller(0)
	file := filepath.Join(filepath.Dir(cfile), FontFile)
	f, err := ttf.OpenFont(file, size)
	if err != nil {
		panic(err)
	}
	g.fonts[size] = &Font{font: f, cache: map[string]*sdl.Texture{}}
	g.font = g.fonts[size]
}

func (f *Font) render(r *sdl.Renderer, format string, args ...any) (tex *sdl.Texture, err error) {
	str := fmt.Sprintf(format, args...)
	if tex, ok := f.cache[str]; ok {
		return tex, nil
	}
	surface, err := f.font.RenderTextBlended(str, sdl.Color{R: 255, G: 255, B: 255, A: 255})
	if err != nil {
		return nil, err
	}
	defer surface.Destroy()
	tex, err = r.CreateTextureFromSurface(surface)
	if err != nil {
		return nil, err
	}
	f.cache[str] = tex
	return tex, nil
}

func (f *Font) destroy() {
	for _, tex := range f.cache {
		tex.Destroy()
	}
	f.font.Close()
}

func libraryPath(lib string) string {
	if runtime.GOOS == "darwin" {
		lib = "/usr/local/lib/" + lib
	}
	return lib
}
