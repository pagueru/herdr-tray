package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"
)

// Desenho do badge de pendências e serialização do ícone.
//
// Por que desenhar em Go: no Windows não existe badge nativo na bandeja nem
// texto em ícone -- a única forma de mostrar "quantos" é gerar o bitmap. O
// número sai de uma fonte 3x5 na mão (cabe em 16x16, e duas casas também) e a
// arte base vem do PNG que já versionamos em winres/.
//
// O ICO gerado usa entradas PNG, o mesmo formato que o icon.ico do app tinha
// (10 entradas PNG, 16..256, medido) -- que o LoadImage aceita. O `9+` limita as
// variantes a 11, então o churn de arquivo temporário do systray (um por
// conteúdo distinto, cache por md5) não cresce com o número de pendências.

//go:embed winres/icon-256.png
var iconPNG []byte

// badgeSizes são os tamanhos que o ICO carrega. A bandeja pede a métrica de
// sistema (SM_CXICON, que escala com o DPI) com LR_DEFAULTSIZE, e o LoadImage
// escolhe a entrada mais próxima -- sem elas, o Windows reduz a arte sozinho.
var badgeSizes = []int{16, 20, 24, 32, 48}

// badgeSize é o tamanho de referência do desenho: a geometria é definida aqui
// e escalada para os outros tamanhos, e é o tamanho do overlay.
const badgeSize = 16

var (
	// Fundo #B20101 com dígito BRANCO (escolha do operador em 2026-09-16,ajustada
	// no mesmo dia): o vermelho escuro aguenta branco por cima e não compete com
	// o verde da arte.
	badgeRed   = color.NRGBA{0xB2, 0x01, 0x01, 0xff}
	badgeDigit = color.NRGBA{0xff, 0xff, 0xff, 0xff}
)

// Fonte 3x5, um bit por pixel, bit 2 = coluna da esquerda. Desenhada à mão: a
// alternativa seria arrastar golang.org/x/image/font para escrever dois
// caracteres.
var digitGlyphs = [10][5]uint8{
	{0b111, 0b101, 0b101, 0b101, 0b111}, // 0
	{0b010, 0b110, 0b010, 0b010, 0b111}, // 1
	{0b111, 0b001, 0b111, 0b100, 0b111}, // 2
	{0b111, 0b001, 0b111, 0b001, 0b111}, // 3
	{0b101, 0b101, 0b111, 0b001, 0b001}, // 4
	{0b111, 0b100, 0b111, 0b001, 0b111}, // 5
	{0b111, 0b100, 0b111, 0b101, 0b111}, // 6
	{0b111, 0b001, 0b001, 0b001, 0b001}, // 7
	{0b111, 0b101, 0b111, 0b101, 0b111}, // 8
	{0b111, 0b101, 0b111, 0b001, 0b111}, // 9
}

var plusGlyph = [5]uint8{0b010, 0b010, 0b111, 0b010, 0b010}

var (
	baseIconOnce sync.Once
	baseIconImg  image.Image
	baseIconErr  error
)

// decodeBaseIcon decodifica a arte base uma vez e a recorta na caixa do canal
// alfa. O recorte é o único jeito de o ícone ficar maior na bandeja: o TAMANHO do
// slot é do shell (16px em DPI 100%, SM_CXICON acima), mas os 12px de margem
// transparente que o PNG de 256 traz em cada lado viram ~0,75px por lado nos
// 16px -- e o ícone passa a ocupar o slot inteiro em vez de 90% dele.
func decodeBaseIcon() (image.Image, error) {
	baseIconOnce.Do(func() {
		img, err := png.Decode(bytes.NewReader(iconPNG))
		if err != nil {
			baseIconErr = err
			return
		}
		baseIconImg = trimTransparent(img)
	})
	return baseIconImg, baseIconErr
}

// trimTransparent devolve a arte sem a margem transparente (alfa <= 8/255).
// Arte sem nenhum pixel visível, ou imagem que não saiba se recortar, voltam
// inteiras: recorte é enfeite, não pode ser o motivo de não haver ícone.
func trimTransparent(src image.Image) image.Image {
	b := src.Bounds()
	minX, minY, maxX, maxY := b.Max.X, b.Max.Y, b.Min.X-1, b.Min.Y-1
	const limite = 8 << 8 // alfa 8/255 na escala 0..65535 do RGBA()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if _, _, _, a := src.At(x, y).RGBA(); a <= limite {
				continue
			}
			if x < minX {
				minX = x
			}
			if y < minY {
				minY = y
			}
			if x > maxX {
				maxX = x
			}
			if y > maxY {
				maxY = y
			}
		}
	}
	if maxX < minX || maxY < minY {
		return src
	}
	sub, ok := src.(interface {
		SubImage(image.Rectangle) image.Image
	})
	if !ok {
		return src
	}
	return sub.SubImage(image.Rect(minX, minY, maxX+1, maxY+1))
}

// badgeGeom devolve centro e raio da bolha para um ícone de lado `s`.
//
// A bolha ocupa o canto inferior direito encostando na borda do ícone (é o
// canto de leitura natural, como nos apps de mensagem) e SEM anel de contorno:
// o contorno anterior existia para separar a bolha da arte em qualquer fundo,
// mas o dígito escuro sobre cor cheia já dá o contraste, e o anel comia 1px de
// raio justamente onde o número precisa de espaço.
func badgeGeom(s int) (cx, cy, r float64) {
	k := float64(s) / badgeSize
	r = badgeRadius * k
	return float64(s) - r, float64(s) - r, r
}

// appIconSizes são os tamanhos do ícone do EXE (botão da barra, Alt+Tab, atalho
// do Menu Iniciar, Explorer) — a mesma lista que o antigo icon.ico trazia.
//
// Mais entradas que o ícone da bandeja de propósito: com UMA entrada (o PNG
// grande), quem escala para 16/32px é o shell, e a borda do círculo sai em
// degraus duros. Pré-renderizado aqui, com o mesmo box filter da bandeja, cada
// tamanho já sai com a borda suavizada.
var appIconSizes = []int{16, 20, 24, 32, 40, 48, 64, 96, 128, 256}

// badgeRadius é o raio da bolha no tamanho de referência: 11px de diâmetro no
// ícone de 16px (era 9px com anel). Maior deixa o dígito legível e é o que faz o
// badge da bandeja e o overlay da barra parecerem a mesma coisa -- o ancoramento
// do overlay é decisão do shell, então bolha maior sofre menos com a diferença.
const badgeRadius = 5.5

// glyphsFor devolve os glifos do rótulo: até 9 o próprio número, 10 ou mais
// vira "9+" (é o que cabe legível em 16px, e limita as variantes do ícone).
func glyphsFor(count int) [][5]uint8 {
	if count > 9 {
		return [][5]uint8{digitGlyphs[9], plusGlyph}
	}
	if count < 0 {
		count = 0
	}
	return [][5]uint8{digitGlyphs[count]}
}

// drawBubble desenha a bolha (cor cheia, sem contorno) e o número por cima, com
// o glifo centrado. Só escreve dentro do círculo: o que estava fora dele é
// preservado, byte a byte -- é o que permite compor sobre a arte base sem apagar
// o ícone.
func drawBubble(img *image.NRGBA, count int) {
	s := img.Bounds().Dx()
	k := float64(s) / badgeSize
	cx, cy, r := badgeGeom(s)

	for y := 0; y < s; y++ {
		for x := 0; x < s; x++ {
			if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) <= r {
				img.SetNRGBA(x, y, badgeRed)
			}
		}
	}

	label := glyphsFor(count)
	// 3 colunas por glifo + 1 de espaço entre eles; 5 linhas de altura.
	w := float64(3*len(label)+len(label)-1) * k
	h := 5 * k
	x0 := int(math.Round(cx - w/2))
	y0 := int(math.Round(cy - h/2))
	for i, glyph := range label {
		gx := float64(x0) + float64(i)*4*k
		for row := 0; row < 5; row++ {
			for col := 0; col < 3; col++ {
				if glyph[row]&(1<<uint(2-col)) == 0 {
					continue
				}
				px := int(math.Round(gx + float64(col)*k))
				py := int(math.Round(float64(y0) + float64(row)*k))
				for dy := 0; dy < int(k); dy++ {
					for dx := 0; dx < int(k); dx++ {
						if px+dx < 0 || py+dy < 0 || px+dx >= s || py+dy >= s {
							continue
						}
						img.SetNRGBA(px+dx, py+dy, badgeDigit)
					}
				}
			}
		}
	}
}

// scaleIcon reduz a arte base por box filter (média dos pixels de origem de
// cada célula de destino), ponderada por alpha para não formar halo nas bordas
// transparentes. Feito à mão para não arrastar dependência de imagem só por
// isso.
//
// O destino é NRGBA (cor não-premultiplicada), que é exatamente o que a média
// ponderada produz e o que o PNG espera: guardar em image.RGBA (premultiplicado)
// escureceria a cor dos pixels semitransparentes da borda no encode.
func scaleIcon(src image.Image, size int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		y0 := b.Min.Y + y*sh/size
		y1 := b.Min.Y + (y+1)*sh/size
		if y1 <= y0 {
			y1 = y0 + 1
		}
		for x := 0; x < size; x++ {
			x0 := b.Min.X + x*sw/size
			x1 := b.Min.X + (x+1)*sw/size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			var sumA, sumR, sumG, sumB, n uint64
			for yy := y0; yy < y1; yy++ {
				for xx := x0; xx < x1; xx++ {
					r, g, bl, a := src.At(xx, yy).RGBA()
					sumA += uint64(a)
					sumR += uint64(r) * uint64(a)
					sumG += uint64(g) * uint64(a)
					sumB += uint64(bl) * uint64(a)
					n++
				}
			}
			px := color.NRGBA{A: uint8((sumA / n) >> 8)}
			if sumA > 0 {
				px.R = uint8((sumR / sumA) >> 8)
				px.G = uint8((sumG / sumA) >> 8)
				px.B = uint8((sumB / sumA) >> 8)
			}
			if px.A == 0 {
				// Alpha arredondado para zero é pixel invisível: zerar o RGB
				// também evita um resíduo de cor que sobrevive ao encode PNG e
				// reaparece como pixel "pintado" em comparação byte a byte.
				px = color.NRGBA{}
			}
			dst.SetNRGBA(x, y, px)
		}
	}
	return dst
}

// badgeICO é o ícone da bandeja: a arte base com a bolha no canto. Sem
// pendência é a MESMA arte sem a bolha -- mesmo caminho de código, para o ícone
// não pular de tamanho quando o primeiro pendente chega (e para o aumento da
// arte, recortada na fonte, valer nos dois estados).
func badgeICO(att Attention) []byte {
	base, err := decodeBaseIcon()
	if err != nil {
		return nil // sem a arte base não há ícone: o systray mantém o anterior
	}
	type entry = icoEntryData
	entries := make([]entry, 0, len(badgeSizes))
	for _, s := range badgeSizes {
		img := scaleIcon(base, s)
		if att.Total() > 0 {
			drawBubble(img, att.Total())
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			continue
		}
		entries = append(entries, entry{buf.Bytes(), s})
	}
	if len(entries) == 0 {
		return nil
	}
	return encodeICO(entries)
}

// appIconPNG devolve a arte base (recortada) reduzida para um tamanho, em PNG.
// É o que o gerador de ícone do exe escreve em winres/sizes/ (ver
// badge_tools_test.go): uma imagem POR tamanho, porque o go-winres usa as
// dimensões de cada imagem como um quadro do ícone e NÃO reescala -- quem
// reescalasse sozinho seria o shell, e aí a borda sai serrilhada.
func appIconPNG(size int) []byte {
	base, err := decodeBaseIcon()
	if err != nil {
		return nil
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaleIcon(base, size)); err != nil {
		return nil
	}
	return buf.Bytes()
}

// overlayPNG é o overlay do botão da janela na barra de tarefas: SÓ a bolha,
// com fundo transparente -- ele é desenhado por cima do ícone do botão, então
// carregar a arte base taparia o ícone do app. Sem pendência devolve nil, que o
// chamador traduz em "limpa o overlay".
//
// Formato: PNG, como o ICO do ícone (o `CreateIconFromResourceEx` aceito com
// PNG foi medido no review do oracle; se a barra desenhar errado, o plano B é a
// entrada DIB).
func overlayPNG(att Attention) []byte {
	if att.Total() <= 0 {
		return nil
	}
	img := image.NewNRGBA(image.Rect(0, 0, badgeSize, badgeSize))
	drawBubble(img, att.Total())
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil
	}
	return buf.Bytes()
}

// icoEntryData é uma entrada do ICO: os bytes já codificados e o lado do
// quadrado, que vira a largura/altura do diretório.
type icoEntryData struct {
	data []byte
	size int
}

// encodeICO monta o arquivo ICO: ICONDIR + N entradas + os dados de cada uma
// (aqui, PNG inteiro, o formato que o LoadImage aceita).
func encodeICO(entries []icoEntryData) []byte {
	var buf bytes.Buffer
	binary.Write(&buf, binary.LittleEndian, uint16(0)) // reservado
	binary.Write(&buf, binary.LittleEndian, uint16(1)) // 1 = ícone
	binary.Write(&buf, binary.LittleEndian, uint16(len(entries)))
	offset := 6 + 16*len(entries)
	for _, e := range entries {
		buf.WriteByte(byte(e.size))                         // largura (256 seria 0)
		buf.WriteByte(byte(e.size))                         // altura
		buf.WriteByte(0)                                    // cores da paleta
		buf.WriteByte(0)                                    // reservado
		binary.Write(&buf, binary.LittleEndian, uint16(1))  // planos
		binary.Write(&buf, binary.LittleEndian, uint16(32)) // bpp
		binary.Write(&buf, binary.LittleEndian, uint32(len(e.data)))
		binary.Write(&buf, binary.LittleEndian, uint32(offset))
		offset += len(e.data)
	}
	for _, e := range entries {
		buf.Write(e.data)
	}
	return buf.Bytes()
}
