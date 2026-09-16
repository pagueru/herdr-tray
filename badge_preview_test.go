package main

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// Ferramenta local de olho: dumpa o badge ampliado (nearest) sobre fundo
// escuro, claro e cor de barra de tarefas, para julgar legibilidade em 16px.
// Zoom em BADGE_PREVIEW_ZOOM (default 8) e destino em BADGE_PREVIEW_DIR.
// Roda só com BADGE_PREVIEW_DIR definido. Não faz parte do gate.
func TestDumpBadgePreview(t *testing.T) {
	dir := os.Getenv("BADGE_PREVIEW_DIR")
	if dir == "" {
		t.Skip("BADGE_PREVIEW_DIR nao definido")
	}
	casos := []struct {
		nome string
		att  Attention
	}{
		{"1b", Attention{Blocked: 1}},
		{"3b", Attention{Blocked: 3}},
		{"9b", Attention{Blocked: 9}},
		{"12b", Attention{Blocked: 12}},
		{"2u", Attention{Unseen: 2}},
	}
	const gap = 10
	zoom := 8
	if v := os.Getenv("BADGE_PREVIEW_ZOOM"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			zoom = n
		}
	}
	cell := 16 * zoom
	larg := len(casos)*(cell+gap) + gap
	alt := 3*(cell+gap) + gap
	out := image.NewNRGBA(image.Rect(0, 0, larg, alt))

	fundos := []color.NRGBA{
		{0x20, 0x20, 0x20, 0xff}, // barra escura
		{0xf0, 0xf0, 0xf0, 0xff}, // barra clara
		{0x1f, 0x3a, 0x5f, 0xff}, // azul de barra do Windows
	}
	for i, bg := range fundos {
		y0 := gap + i*(cell+gap)
		draw.Draw(out, image.Rect(0, y0, larg, y0+cell), &image.Uniform{bg}, image.Point{}, draw.Src)
		for j, c := range casos {
			var img image.Image
			if i == 2 {
				raw := overlayPNG(c.att)
				dec, err := png.Decode(bytes.NewReader(raw))
				if err != nil {
					t.Fatalf("overlay %s: %v", c.nome, err)
				}
				img = dec
			} else {
				img = badgeImage(t, c.att, 16)
			}
			x0 := gap + j*(cell+gap)
			for y := 0; y < 16; y++ {
				for x := 0; x < 16; x++ {
					rect := image.Rect(x0+x*zoom, y0+y*zoom, x0+(x+1)*zoom, y0+(y+1)*zoom)
					draw.Draw(out, rect, image.NewUniform(img.At(x, y)), image.Point{}, draw.Src)
				}
			}
		}
	}

	f, err := os.Create(filepath.Join(dir, "badge-preview-"+strconv.Itoa(zoom)+"x.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, out); err != nil {
		t.Fatal(err)
	}
	t.Logf("preview: %s", f.Name())
}
