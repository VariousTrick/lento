package ui

import (
	"context"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"net/http"
	"os"
	"strings"
	"time"
)

// CoverProtocol 表示专辑封面渲染协议。
type CoverProtocol string

const (
	ProtoKitty     CoverProtocol = "kitty"
	ProtoSixel     CoverProtocol = "sixel"
	ProtoHalfBlock CoverProtocol = "halfblock"
	ProtoNone      CoverProtocol = "none"
)

// resolveCoverProtocol 根据用户配置与终端环境变量决定实际使用的图像协议。
func resolveCoverProtocol(mode string) CoverProtocol {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "kitty":
		return ProtoKitty
	case "sixel":
		return ProtoSixel
	case "halfblock":
		return ProtoHalfBlock
	case "none":
		return ProtoNone
	}

	// auto 模式优先检测 Kitty 与 Sixel；都不支持时不显示低分辨率马赛克，直接回退为纯文本无封面。
	term := strings.ToLower(os.Getenv("TERM"))
	termProg := strings.ToLower(os.Getenv("TERM_PROGRAM"))
	if os.Getenv("KITTY_WINDOW_ID") != "" ||
		strings.Contains(term, "kitty") ||
		os.Getenv("GHOSTTY_RESOURCES_DIR") != "" ||
		strings.Contains(termProg, "wezterm") ||
		strings.Contains(termProg, "ghostty") {
		return ProtoKitty
	}

	if strings.Contains(term, "foot") || strings.Contains(term, "mlterm") || os.Getenv("SIXEL") != "" {
		return ProtoSixel
	}

	return ProtoNone
}

// fetchCoverImage 下载并解码专辑封面原图。
func fetchCoverImage(ctx context.Context, imageURL string) (image.Image, error) {
	if imageURL == "" {
		return nil, nil
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, imageURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("cover HTTP %d", resp.StatusCode)
	}
	img, _, err := image.Decode(resp.Body)
	return img, err
}

// sampleRGB24 将原图双线性/近邻采样为目标像素宽高，返回紧凑 RGB24 字节切片。
func sampleRGB24(img image.Image, targetW, targetH int) []byte {
	bounds := img.Bounds()
	srcW := bounds.Dx()
	srcH := bounds.Dy()
	if srcW <= 0 || srcH <= 0 || targetW <= 0 || targetH <= 0 {
		return nil
	}

	buf := make([]byte, targetW*targetH*3)
	for y := 0; y < targetH; y++ {
		sy := bounds.Min.Y + y*srcH/targetH
		for x := 0; x < targetW; x++ {
			sx := bounds.Min.X + x*srcW/targetW
			r, g, b, _ := color.NRGBAModel.Convert(img.At(sx, sy)).(color.NRGBA).RGBA()
			off := (y*targetW + x) * 3
			buf[off] = byte(r >> 8)
			buf[off+1] = byte(g >> 8)
			buf[off+2] = byte(b >> 8)
		}
	}
	return buf
}

// encodeHalfBlock 将原图渲染为 24-bit TrueColor Unicode 半块字符（▀）。
func encodeHalfBlock(img image.Image, cols, rows int) string {
	if img == nil || cols <= 0 || rows <= 0 {
		return ""
	}
	targetW := cols
	targetH := rows * 2
	rgb := sampleRGB24(img, targetW, targetH)
	if len(rgb) == 0 {
		return ""
	}

	var sb strings.Builder
	for y := 0; y+1 < targetH; y += 2 {
		if y > 0 {
			sb.WriteByte('\n')
		}
		for x := 0; x < targetW; x++ {
			top := (y*targetW + x) * 3
			bot := ((y+1)*targetW + x) * 3
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm▀",
				rgb[top], rgb[top+1], rgb[top+2],
				rgb[bot], rgb[bot+1], rgb[bot+2],
			)
		}
		sb.WriteString("\x1b[0m")
	}
	return sb.String()
}

// emptyPlaceholder 生成指定行列数的空白占位块，供 Kitty/Sixel 图形覆盖而不破坏文本布局。
func emptyPlaceholder(cols, rows int) string {
	if cols <= 0 || rows <= 0 {
		return ""
	}
	line := strings.Repeat(" ", cols)
	lines := make([]string, rows)
	for i := range lines {
		lines[i] = line
	}
	return strings.Join(lines, "\n")
}
