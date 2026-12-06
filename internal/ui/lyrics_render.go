package ui

import (
	"image"
	"image/color"
	"image/draw"
	"os"
	"os/exec"
	"strings"
	"sync"
	"unicode"

	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

var (
	lyricsFontOnce sync.Once
	lyricsFontObj  *opentype.Font
)

// getLyricsFont 懒加载系统 CJK/Sans 字体，优先 Noto Sans CJK，兜底使用 fc-match。
func getLyricsFont() *opentype.Font {
	lyricsFontOnce.Do(func() {
		candidates := []string{
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Medium.ttc",
			"/usr/share/fonts/noto-cjk/NotoSansCJK-Regular.ttc",
			"/usr/share/fonts/google-noto-cjk/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/opentype/noto/NotoSansCJK-Bold.ttc",
			"/usr/share/fonts/wenquanyi/wqy-zenhei/wqy-zenhei.ttc",
			"/usr/share/fonts/TTF/DejaVuSans-Bold.ttf",
		}
		if out, err := exec.Command("fc-match", "-f", "%{file}", ":lang=zh:weight=bold").Output(); err == nil {
			p := strings.TrimSpace(string(out))
			if p != "" {
				candidates = append([]string{p}, candidates...)
			}
		}
		for _, path := range candidates {
			raw, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			if col, err := opentype.ParseCollection(raw); err == nil {
				if f, err := col.Font(0); err == nil {
					lyricsFontObj = f
					return
				}
			}
			if f, err := opentype.Parse(raw); err == nil {
				lyricsFontObj = f
				return
			}
		}
	})
	return lyricsFontObj
}

// buildBlurredBackdrop 对原图做 Aspect-Fill 居中裁切、按 blurLevel (0-10) 近似高斯模糊及暗角压暗。
func buildBlurredBackdrop(src image.Image, dstW, dstH, blurLevel int) *image.RGBA {
	if src == nil || dstW <= 0 || dstH <= 0 {
		return nil
	}
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw <= 0 || sh <= 0 {
		return nil
	}

	// 计算 Aspect-Fill 源图裁切框，保证铺满终端不变形。
	cropW, cropH := sw, sh
	if sw*dstH > dstW*sh {
		cropW = sh * dstW / dstH
	} else {
		cropH = sw * dstH / dstW
	}
	ox := sb.Min.X + (sw-cropW)/2
	oy := sb.Min.Y + (sh-cropH)/2

	rgba, ok := src.(*image.RGBA)
	if !ok {
		rgba = image.NewRGBA(sb)
		draw.Draw(rgba, sb, src, sb.Min, draw.Src)
	}

	buf := make([]float64, dstW*dstH*3)
	for y := 0; y < dstH; y++ {
		sy := oy + y*cropH/dstH
		for x := 0; x < dstW; x++ {
			sx := ox + x*cropW/dstW
			p := rgba.PixOffset(sx, sy)
			idx := (y*dstW + x) * 3
			buf[idx] = float64(rgba.Pix[p])
			buf[idx+1] = float64(rgba.Pix[p+1])
			buf[idx+2] = float64(rgba.Pix[p+2])
		}
	}

	if blurLevel > 0 {
		// 三遍可分离盒式模糊近似高斯模糊，半径上限收紧到 min(W,H)/24，保证 1-4 档保留清晰轮廓。
		maxR := maxInt(6, minInt(dstW, dstH)/24)
		radius := maxInt(1, maxR*clamp(blurLevel, 1, 10)/10)
		tmp := make([]float64, len(buf))
		for pass := 0; pass < 3; pass++ {
			boxBlurH(buf, tmp, dstW, dstH, radius)
			boxBlurV(tmp, buf, dstW, dstH, radius)
		}
	}

	out := image.NewRGBA(image.Rect(0, 0, dstW, dstH))
	cx, cy := float64(dstW)/2, float64(dstH)/2
	for y := 0; y < dstH; y++ {
		dy := (float64(y) - cy) / cy
		for x := 0; x < dstW; x++ {
			dx := (float64(x) - cx) / cx
			// 四周轻微暗角 + 整体压暗到约 28% 亮度，突出前景大字。
			vignette := 1.0 - 0.35*(dx*dx+dy*dy)
			if vignette < 0.35 {
				vignette = 0.35
			}
			scale := 0.28 * vignette
			idx := (y*dstW + x) * 3
			r := clampByte(buf[idx] * scale)
			g := clampByte(buf[idx+1] * scale)
			b := clampByte(buf[idx+2] * scale)
			out.SetRGBA(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return out
}

func boxBlurH(src, dst []float64, w, h, r int) {
	div := float64(2*r + 1)
	for y := 0; y < h; y++ {
		row := y * w * 3
		var sr, sg, sb float64
		for k := -r; k <= r; k++ {
			cx := clamp(k, 0, w-1)
			idx := row + cx*3
			sr += src[idx]
			sg += src[idx+1]
			sb += src[idx+2]
		}
		for x := 0; x < w; x++ {
			d := row + x*3
			dst[d] = sr / div
			dst[d+1] = sg / div
			dst[d+2] = sb / div

			outX := clamp(x-r, 0, w-1)
			inX := clamp(x+r+1, 0, w-1)
			oIdx := row + outX*3
			iIdx := row + inX*3
			sr += src[iIdx] - src[oIdx]
			sg += src[iIdx+1] - src[oIdx+1]
			sb += src[iIdx+2] - src[oIdx+2]
		}
	}
}

func boxBlurV(src, dst []float64, w, h, r int) {
	div := float64(2*r + 1)
	for x := 0; x < w; x++ {
		var sr, sg, sb float64
		for k := -r; k <= r; k++ {
			cy := clamp(k, 0, h-1)
			idx := (cy*w + x) * 3
			sr += src[idx]
			sg += src[idx+1]
			sb += src[idx+2]
		}
		for y := 0; y < h; y++ {
			d := (y*w + x) * 3
			dst[d] = sr / div
			dst[d+1] = sg / div
			dst[d+2] = sb / div

			outY := clamp(y-r, 0, h-1)
			inY := clamp(y+r+1, 0, h-1)
			oIdx := (outY*w + x) * 3
			iIdx := (inY*w + x) * 3
			sr += src[iIdx] - src[oIdx]
			sg += src[iIdx+1] - src[oIdx+1]
			sb += src[iIdx+2] - src[oIdx+2]
		}
	}
}

func clampByte(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v)
}

type lyricsBlock struct {
	lines  []string
	face   font.Face
	color  color.RGBA
	shadow bool
	lineH  int
}

// renderLyricsLinesRGBA 在透明 RGBA 画布上 1:1 原生像素绘制多句居中大号歌词。
func renderLyricsLinesRGBA(prevLines []string, curLine string, nextLines []string, pxW, pxH int) *image.RGBA {
	f := getLyricsFont()
	if f == nil || pxW <= 40 || pxH <= 40 {
		return nil
	}

	totalCount := 1 + len(prevLines) + len(nextLines)
	// 根据画布宽度、高度与总句数自适应字号，在高分屏上直出 1:1 锐利文字，彻底消除拉伸模糊。
	mainPx := float64(clamp(pxW/16, 32, 72))
	maxByHeight := float64(pxH) / (float64(totalCount)*1.45 + 1.2)
	if maxByHeight < mainPx {
		mainPx = maxByHeight
	}
	if mainPx < 22 {
		mainPx = 22
	}
	subPx := mainPx * 0.64

	mainFace, err := opentype.NewFace(f, &opentype.FaceOptions{Size: mainPx, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	defer mainFace.Close()
	subFace, err := opentype.NewFace(f, &opentype.FaceOptions{Size: subPx, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil
	}
	defer subFace.Close()

	maxTextW := pxW - 60
	var blocks []lyricsBlock

	for i, prev := range prevLines {
		txt := strings.TrimSpace(prev)
		if txt == "" {
			txt = "♪"
		}
		dist := len(prevLines) - i
		alpha := uint8(maxInt(55, 130-dist*25))
		blocks = append(blocks, lyricsBlock{
			lines: wrapFaceText(subFace, txt, maxTextW),
			face:  subFace,
			color: color.RGBA{R: 255, G: 255, B: 255, A: alpha},
			lineH: int(subPx * 1.32),
		})
	}

	cur := strings.TrimSpace(curLine)
	if cur == "" {
		cur = "♪"
	}
	blocks = append(blocks, lyricsBlock{
		lines:  wrapFaceText(mainFace, cur, maxTextW),
		face:   mainFace,
		color:  color.RGBA{R: 255, G: 255, B: 255, A: 255},
		shadow: true,
		lineH:  int(mainPx * 1.28),
	})

	for i, next := range nextLines {
		txt := strings.TrimSpace(next)
		if txt == "" {
			txt = "♪"
		}
		alpha := uint8(maxInt(65, 155-i*28))
		blocks = append(blocks, lyricsBlock{
			lines: wrapFaceText(subFace, txt, maxTextW),
			face:  subFace,
			color: color.RGBA{R: 255, G: 255, B: 255, A: alpha},
			lineH: int(subPx * 1.32),
		})
	}

	gap := int(mainPx * 0.42)
	totalH := 0
	for i, blk := range blocks {
		totalH += len(blk.lines) * blk.lineH
		if i < len(blocks)-1 {
			totalH += gap
		}
	}

	canvas := image.NewRGBA(image.Rect(0, 0, pxW, pxH))
	draw.Draw(canvas, canvas.Bounds(), image.Transparent, image.Point{}, draw.Src)

	y := maxInt(20, (pxH-totalH)/2)
	for i, blk := range blocks {
		asc := blk.face.Metrics().Ascent.Ceil()
		for _, ln := range blk.lines {
			if y+blk.lineH > pxH {
				break
			}
			baseY := y + asc
			if blk.shadow {
				drawTextLine(canvas, blk.face, ln, 23, baseY+2, color.RGBA{R: 0, G: 0, B: 0, A: 135})
			}
			drawTextLine(canvas, blk.face, ln, 20, baseY, blk.color)
			y += blk.lineH
		}
		if i < len(blocks)-1 {
			y += gap
		}
	}
	return canvas
}

func drawTextLine(dst *image.RGBA, face font.Face, text string, x, y int, col color.RGBA) {
	d := &font.Drawer{
		Dst:  dst,
		Src:  image.NewUniform(col),
		Face: face,
		Dot:  fixed.P(x, y),
	}
	d.DrawString(text)
}

// wrapFaceText 按像素宽度自动断行，支持英文按单词空格换行与 CJK 单字折行。
func wrapFaceText(face font.Face, text string, maxW int) []string {
	if maxW <= 0 || text == "" {
		return []string{text}
	}
	runes := []rune(text)
	var out []string
	start := 0
	lastSpace := -1
	for i := 0; i < len(runes); i++ {
		if unicode.IsSpace(runes[i]) {
			lastSpace = i
		}
		seg := string(runes[start : i+1])
		if font.MeasureString(face, seg).Ceil() <= maxW {
			continue
		}
		cut := i
		if lastSpace > start {
			cut = lastSpace
		}
		if cut == start {
			cut = i + 1
		}
		line := strings.TrimSpace(string(runes[start:cut]))
		if line != "" {
			out = append(out, line)
		}
		start = cut
		for start < len(runes) && unicode.IsSpace(runes[start]) {
			start++
		}
		i = start - 1
		lastSpace = -1
	}
	if start < len(runes) {
		if tail := strings.TrimSpace(string(runes[start:])); tail != "" {
			out = append(out, tail)
		}
	}
	if len(out) == 0 {
		return []string{text}
	}
	return out
}
