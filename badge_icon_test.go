package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/png"
	"math"
	"testing"
)

// icoEntry devolve os bytes da entrada de tamanho pedido do ICO gerado, já
// validando o índice: offset e tamanho têm de caber no arquivo.
func icoEntry(t *testing.T, data []byte, size int) []byte {
	t.Helper()
	if len(data) < 6 {
		t.Fatalf("ICO curto demais: %d bytes", len(data))
	}
	if got := binary.LittleEndian.Uint16(data[2:4]); got != 1 {
		t.Fatalf("tipo do ICO = %d, want 1 (ícone)", got)
	}
	n := int(binary.LittleEndian.Uint16(data[4:6]))
	if n != len(badgeSizes) {
		t.Fatalf("entradas do ICO = %d, want %d", n, len(badgeSizes))
	}
	for i := 0; i < n; i++ {
		off := 6 + 16*i
		if off+16 > len(data) {
			t.Fatalf("entrada %d fora do arquivo", i)
		}
		w := int(data[off])
		sz := int(binary.LittleEndian.Uint32(data[off+8 : off+12]))
		imgOff := int(binary.LittleEndian.Uint32(data[off+12 : off+16]))
		if imgOff+sz > len(data) {
			t.Fatalf("entrada %d aponta para fora do arquivo (off=%d size=%d total=%d)", i, imgOff, sz, len(data))
		}
		if w == size {
			return data[imgOff : imgOff+sz]
		}
	}
	t.Fatalf("entrada de %dx%d não encontrada no ICO", size, size)
	return nil
}

func badgeImage(t *testing.T, att Attention, size int) image.Image {
	t.Helper()
	return badgeImageFrom(t, badgeICO(att), size)
}

func badgeImageFrom(t *testing.T, ico []byte, size int) image.Image {
	t.Helper()
	raw := icoEntry(t, ico, size)
	if !bytes.HasPrefix(raw, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("entrada de %d não é PNG (é o formato que o LoadImage aceita)", size)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decodificar PNG do badge: %v", err)
	}
	if b := img.Bounds(); b.Dx() != size || b.Dy() != size {
		t.Fatalf("tamanho = %dx%d, want %dx%d", b.Dx(), b.Dy(), size, size)
	}
	return img
}

// TestBadgeICOHasTheSizesTheShellAsksFor: a bandeja pede SM_CXICON (que escala
// com o DPI) e o LoadImage escolhe a entrada mais próxima -- sem as entradas de
// tamanho, o Windows reduz/amplia a arte por conta própria.
func TestBadgeICOHasTheSizesTheShellAsksFor(t *testing.T) {
	for _, s := range badgeSizes {
		badgeImage(t, Attention{Blocked: 1}, s)
	}
}

// Sem pendência o ícone é a mesma arte, sem bolha -- e sem NENHUM pixel da cor
// da bolha. Mesmo caminho de código, então o ícone não muda de tamanho quando o
// primeiro pendente chega.
func TestBadgeICOSemPendenciaNaoTemBolha(t *testing.T) {
	ico := badgeICO(Attention{})
	if len(ico) == 0 {
		t.Fatal("sem pendência ainda tem de haver ícone")
	}
	for _, s := range badgeSizes {
		img := badgeImageFrom(t, ico, s)
		for y := 0; y < s; y++ {
			for x := 0; x < s; x++ {
				if pixelHex(img, x, y) == "b20101ff" {
					t.Fatalf("arte sem pendência tem pixel da bolha em (%d,%d)", x, y)
				}
			}
		}
	}
	if got := overlayPNG(Attention{}); got != nil {
		t.Fatalf("sem pendência não deveria haver overlay (%d bytes)", len(got))
	}
}

// A bolha é vermelha com dígito branco, sem contorno (escolha do operador em
// 2026-09-16) -- a mesma aparência para blocked e para done não visto.
//
// Pontos de prova: (13,13) é fundo da bolha (d=3.54 do centro 10.5,10.5 com raio
// 5.5) e fica fora da caixa do glifo (que no máximo ocupa x 7..13, y 8..12);
// (10,10) é o meio do glifo, branco em qualquer dígito da fonte.
func TestBadgeUsaVermelhoComDigitoBranco(t *testing.T) {
	for _, caso := range []struct {
		nome string
		att  Attention
	}{
		{"bloqueado", Attention{Blocked: 1}},
		{"done não visto", Attention{Unseen: 1}},
	} {
		img := badgeImage(t, caso.att, 16)
		if got := pixelHex(img, 13, 13); got != "b20101ff" {
			t.Errorf("%s: fundo da bolha = %s, want b20101ff", caso.nome, got)
		}
		if got := pixelHex(img, 10, 10); got != "ffffffff" {
			t.Errorf("%s: dígito = %s, want ffffffff (branco)", caso.nome, got)
		}
	}
}

// O número é desenhado: o centro da bolha tem tinta escura (o '1' da fonte
// 3x5), e nada fora do círculo é tocado -- o badge é o canto, não um ícone novo.
func TestBadgeDrawsTheNumberAndTouchesNothingElse(t *testing.T) {
	img := badgeImage(t, Attention{Blocked: 1}, 16)
	if got := pixelHex(img, 10, 10); got != "ffffffff" {
		t.Fatalf("centro do glifo = %s, want ffffffff (dígito branco)", got)
	}

	base := scaleIcon(mustBaseIcon(t), 16)
	cx, cy, r := badgeGeom(16)
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= r {
				continue // dentro da bolha: é onde o badge desenha
			}
			if pixelHex(img, x, y) != pixelHex(base, x, y) {
				t.Fatalf("pixel (%d,%d) fora da bolha mudou: %s -> %s", x, y, pixelHex(base, x, y), pixelHex(img, x, y))
			}
		}
	}
}

// 10 ou mais vira "9+": dois glifos, então mais dígito do que um só.
func TestBadgeTenOrMoreDrawsTwoGlyphs(t *testing.T) {
	um := digitPixels(badgeImage(t, Attention{Blocked: 1}, 16))
	dois := digitPixels(badgeImage(t, Attention{Blocked: 12}, 16))
	if dois <= um {
		t.Fatalf("'9+' deveria ter mais tinta que um dígito só (1: %d, 12: %d)", um, dois)
	}
}

// O overlay é desenhado POR CIMA do ícone do botão da barra: só a bolha, fundo
// transparente -- se levasse a arte base, taparia o ícone do app.
func TestOverlayIsBubbleOnly(t *testing.T) {
	raw := overlayPNG(Attention{Unseen: 3})
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decodificar overlay: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 16 || b.Dy() != 16 {
		t.Fatalf("overlay = %dx%d, want 16x16", b.Dx(), b.Dy())
	}
	if _, _, _, a := img.At(1, 1).RGBA(); a != 0 {
		t.Fatalf("canto do overlay deveria ser transparente, alpha = %d", a)
	}
	if got := pixelHex(img, 10, 10); got != "ffffffff" {
		t.Fatalf("centro do overlay = %s, want o dígito branco", got)
	}
	if got := pixelHex(img, 13, 13); got != "b20101ff" {
		t.Fatalf("bolha do overlay = %s, want b20101ff", got)
	}
}

func mustBaseIcon(t *testing.T) image.Image {
	t.Helper()
	img, err := decodeBaseIcon()
	if err != nil {
		t.Fatalf("decodificar winres/icon-256.png: %v", err)
	}
	return img
}

func pixelHex(img image.Image, x, y int) string {
	r, g, b, a := img.At(x, y).RGBA()
	return hex2(r>>8) + hex2(g>>8) + hex2(b>>8) + hex2(a>>8)
}

func hex2(v uint32) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[(v>>4)&0xf], digits[v&0xf]})
}

func digitPixels(img image.Image) int {
	n := 0
	for y := 0; y < 16; y++ {
		for x := 0; x < 16; x++ {
			if pixelHex(img, x, y) == "ffffffff" {
				n++
			}
		}
	}
	return n
}
