package ui

import (
	"fmt"
	"image"
	"os"
	"strings"
)

// drawSixelCover 在指定终端 1-based 行列坐标处通过 Sixel 协议绘制 216 色封面图。
func drawSixelCover(img image.Image, row, col, cols, rows, termCols, termRows int) {
	if img == nil || cols <= 0 || rows <= 0 {
		return
	}

	// 读取终端真实单元格像素比例，确保 Sixel 严丝合缝不溢出边框；高度对齐 6 的倍数以匹配 Sixel 六像素条带。
	cw, ch := terminalCellPixelSize(termCols, termRows)
	pxW := minInt(420, maxInt(24, int(float64(cols)*cw)))
	pxH := ((minInt(420, maxInt(24, int(float64(rows)*ch))) / 6) * 6)
	if pxH < 6 {
		pxH = 6
	}

	rgb := sampleRGB24(img, pxW, pxH)
	if len(rgb) == 0 {
		return
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, "\x1b7\x1b[%d;%dH\x1bPq", row, col)
	fmt.Fprintf(&sb, "\"1;1;%d;%d", pxW, pxH)

	// 量化为 6x6x6 = 216 色安全调色板。
	used := make([]bool, 216)
	indices := make([]uint8, pxW*pxH)
	for i := 0; i < pxW*pxH; i++ {
		r := int(rgb[i*3]) * 5 / 255
		g := int(rgb[i*3+1]) * 5 / 255
		b := int(rgb[i*3+2]) * 5 / 255
		idx := uint8(r*36 + g*6 + b)
		indices[i] = idx
		used[idx] = true
	}

	for idx := 0; idx < 216; idx++ {
		if !used[idx] {
			continue
		}
		r := (idx / 36) * 20
		g := ((idx / 6) % 6) * 20
		b := (idx % 6) * 20
		fmt.Fprintf(&sb, "#%d;2;%d;%d;%d", idx, r, g, b)
	}

	// 按 6 像素高的水平条带逐色输出 RLE 编码。
	for bandY := 0; bandY < pxH; bandY += 6 {
		if bandY > 0 {
			sb.WriteByte('-')
		}
		firstColorInBand := true
		for c := 0; c < 216; c++ {
			if !used[c] {
				continue
			}
			hasPixel := false
			band := make([]byte, pxW)
			for x := 0; x < pxW; x++ {
				var mask byte
				for bit := 0; bit < 6; bit++ {
					if int(indices[(bandY+bit)*pxW+x]) == c {
						mask |= 1 << bit
					}
				}
				if mask != 0 {
					hasPixel = true
				}
				band[x] = mask + 63
			}
			if !hasPixel {
				continue
			}
			if !firstColorInBand {
				sb.WriteByte('$')
			}
			firstColorInBand = false
			fmt.Fprintf(&sb, "#%d", c)
			writeSixelRLE(&sb, band)
		}
	}

	sb.WriteString("\x1b\\\x1b8")
	_, _ = os.Stdout.WriteString(sb.String())
}

func writeSixelRLE(sb *strings.Builder, band []byte) {
	n := len(band)
	for i := 0; i < n; {
		ch := band[i]
		run := 1
		for i+run < n && band[i+run] == ch {
			run++
		}
		if run >= 4 {
			fmt.Fprintf(sb, "!%d%c", run, ch)
		} else {
			for k := 0; k < run; k++ {
				sb.WriteByte(ch)
			}
		}
		i += run
	}
}
