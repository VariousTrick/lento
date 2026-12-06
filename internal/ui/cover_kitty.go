package ui

import (
	"encoding/base64"
	"fmt"
	"image"
	"os"
	"strings"

	"golang.org/x/sys/unix"
)

const kittyChunkSize = 4096

// drawKittyCover 在指定终端 1-based 行列坐标处通过 Kitty Graphics Protocol 绘制高清封面。
// imageID 用于区分右栏大图（1）与底栏小图（2），避免彼此覆盖。
func drawKittyCover(img image.Image, imageID, row, col, cols, rows int) {
	drawKittyRGB(img, imageID, row, col, cols, rows, 0, 320)
}

// drawKittyRGB 支持指定 z-index 与最大采样像素，用于全屏歌词模糊背景（z=-1）与封面。
func drawKittyRGB(img image.Image, imageID, row, col, cols, rows, z, maxDim int) {
	if img == nil || cols <= 0 || rows <= 0 {
		return
	}
	pxW := minInt(maxDim, cols*10)
	pxH := minInt(maxDim, rows*20)
	rgb := sampleRGB24(img, pxW, pxH)
	if len(rgb) == 0 {
		return
	}
	sendKittyPayload(24, rgb, imageID, pxW, pxH, row, col, cols, rows, z)
}

// drawKittyRGBA 将带透明通道的 RGBA 画布直接通过 f=32 协议贴到终端（用于全屏大字歌词）。
func drawKittyRGBA(img *image.RGBA, imageID, row, col, cols, rows, z int) {
	if img == nil || cols <= 0 || rows <= 0 {
		return
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return
	}
	var payload []byte
	if img.Stride == w*4 {
		payload = img.Pix
	} else {
		payload = make([]byte, w*h*4)
		for y := 0; y < h; y++ {
			copy(payload[y*w*4:(y+1)*w*4], img.Pix[y*img.Stride:y*img.Stride+w*4])
		}
	}
	sendKittyPayload(32, payload, imageID, w, h, row, col, cols, rows, z)
}

func sendKittyPayload(format int, raw []byte, imageID, pxW, pxH, row, col, cols, rows, z int) {
	encoded := base64.StdEncoding.EncodeToString(raw)
	var sb strings.Builder
	fmt.Fprintf(&sb, "\x1b7\x1b_Ga=d,d=I,i=%d,q=2\x1b\\\x1b[%d;%dH", imageID, row, col)

	for offset := 0; offset < len(encoded); offset += kittyChunkSize {
		end := offset + kittyChunkSize
		more := 1
		if end >= len(encoded) {
			end = len(encoded)
			more = 0
		}
		chunk := encoded[offset:end]
		if offset == 0 {
			// C=1 禁止 Kitty 在贴图后移动光标，防止全屏背景/歌词图层触发终端自动滚屏残影。
			fmt.Fprintf(&sb, "\x1b_Ga=T,f=%d,i=%d,s=%d,v=%d,c=%d,r=%d,z=%d,C=1,q=2,m=%d;%s\x1b\\",
				format, imageID, pxW, pxH, cols, rows, z, more, chunk)
		} else {
			fmt.Fprintf(&sb, "\x1b_Gm=%d;%s\x1b\\", more, chunk)
		}
	}
	sb.WriteString("\x1b8")
	_, _ = os.Stdout.WriteString(sb.String())
}

// clearKittyCover 清除终端中所有 Kitty 图形图层。
func clearKittyCover() {
	_, _ = os.Stdout.WriteString("\x1b_Ga=d,d=A,q=2\x1b\\")
}

// deleteKittyCoverByID 删除指定 ID 的 Kitty 图形图层。
func deleteKittyCoverByID(imageID int) {
	_, _ = os.Stdout.WriteString(fmt.Sprintf("\x1b_Ga=d,d=I,i=%d,q=2\x1b\\", imageID))
}

// terminalCellPixelSize 查询终端单个单元格的真实物理像素尺寸（若不支持则返回常见高分屏比例 14x28）。
func terminalCellPixelSize(cols, rows int) (float64, float64) {
	if cols <= 0 || rows <= 0 {
		return 14, 28
	}
	if ws, err := unix.IoctlGetWinsize(int(os.Stdout.Fd()), unix.TIOCGWINSZ); err == nil && ws.Xpixel > 0 && ws.Ypixel > 0 {
		cw := float64(ws.Xpixel) / float64(cols)
		ch := float64(ws.Ypixel) / float64(rows)
		if cw >= 6 && ch >= 12 {
			return cw, ch
		}
	}
	return 14, 28
}

// deleteKittyCoverRange 批量删除指定 ID 区间（含首尾）的 Kitty 图形图层。
func deleteKittyCoverRange(fromID, toID int) {
	_, _ = os.Stdout.WriteString(fmt.Sprintf("\x1b_Ga=d,d=R,x=%d,y=%d,q=2\x1b\\", fromID, toID))
}
