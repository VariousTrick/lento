package ui

import (
	"encoding/base64"
	"fmt"
	"image"
	"os"
	"strings"
)

const kittyChunkSize = 4096

// drawKittyCover 在指定终端 1-based 行列坐标处通过 Kitty Graphics Protocol 绘制高清封面。
// 使用 q=2 静默模式抑制终端应答，避免干扰 Bubble Tea 标准输入事件循环。
func drawKittyCover(img image.Image, row, col, cols, rows int) {
	if img == nil || cols <= 0 || rows <= 0 {
		return
	}
	// 按常见终端单元格 1:2 比例采样为高清正方形像素图（例如 24列×12行 -> 240×240）。
	pxW := cols * 10
	pxH := rows * 20
	if pxW > 320 {
		pxW = 320
	}
	if pxH > 320 {
		pxH = 320
	}

	rgb := sampleRGB24(img, pxW, pxH)
	if len(rgb) == 0 {
		return
	}

	encoded := base64.StdEncoding.EncodeToString(rgb)
	var sb strings.Builder
	// 保存光标 -> 清除旧图 -> 定位到目标左上角 -> 分片传输。
	fmt.Fprintf(&sb, "\x1b7\x1b_Ga=d,d=A,q=2\x1b\\\x1b[%d;%dH", row, col)

	for offset := 0; offset < len(encoded); offset += kittyChunkSize {
		end := offset + kittyChunkSize
		more := 1
		if end >= len(encoded) {
			end = len(encoded)
			more = 0
		}
		chunk := encoded[offset:end]
		if offset == 0 {
			fmt.Fprintf(&sb, "\x1b_Ga=T,f=24,s=%d,v=%d,c=%d,r=%d,q=2,m=%d;%s\x1b\\",
				pxW, pxH, cols, rows, more, chunk)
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
