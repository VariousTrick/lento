package ui

import (
	"context"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"strings"
	"time"
)

// renderCoverHalfBlock 下载并解码专辑封面，渲染为 24-bit TrueColor Unicode 半块字符（▀）。
// 每个字符格垂直编码上下 2 个像素，保证在 Bubble Tea 差量文本刷新下零闪烁、不挑终端。
func renderCoverHalfBlock(ctx context.Context, imageURL string, cols, rows int) (string, error) {
	if imageURL == "" || cols <= 0 || rows <= 0 {
		return "", nil
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("cover HTTP %d", resp.StatusCode)
	}

	img, _, err := image.Decode(resp.Body)
	if err != nil {
		return "", err
	}

	return encodeHalfBlock(img, cols, rows*2), nil
}

func encodeHalfBlock(img image.Image, targetW, targetH int) string {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW == 0 || srcH == 0 {
		return ""
	}

	var sb strings.Builder
	for y := 0; y+1 < targetH; y += 2 {
		if y > 0 {
			sb.WriteByte('\n')
		}
		for x := 0; x < targetW; x++ {
			sx := bounds.Min.X + x*srcW/targetW
			syTop := bounds.Min.Y + y*srcH/targetH
			syBot := bounds.Min.Y + (y+1)*srcH/targetH

			r1, g1, b1, _ := img.At(sx, syTop).RGBA()
			r2, g2, b2, _ := img.At(sx, syBot).RGBA()

			// 前景色绘制上半像素（▀），背景色绘制下半像素。
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
				r1>>8, g1>>8, b1>>8,
				r2>>8, g2>>8, b2>>8,
			)
		}
		sb.WriteString("\x1b[0m")
	}
	return sb.String()
}
