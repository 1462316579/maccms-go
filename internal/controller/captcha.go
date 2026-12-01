package controller

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/rand"
	"strings"
	"time"

	"github.com/gogf/gf/v2/net/ghttp"
)

// CaptchaController handles captcha image generation and verification.
type CaptchaController struct{}

// NewCaptchaController creates a new CaptchaController instance.
func NewCaptchaController() *CaptchaController {
	return &CaptchaController{}
}

// Index generates and returns a captcha PNG image (4-digit numeric).
// The captcha code is stored in session under "captcha_code" key.
func (c *CaptchaController) Index(r *ghttp.Request) {
	// Generate 4-digit numeric captcha code
	rng := rand.New(rand.NewSource(time.Now().UnixNano()))
	code := fmt.Sprintf("%04d", rng.Intn(10000))
	// A refresh may land in the same clock tick as the previous image. Avoid
	// presenting the same value again, otherwise the old image looks cached.
	if previous := r.Session.MustGet("captcha_code").String(); code == previous {
		code = fmt.Sprintf("%04d", (rng.Intn(9999)+1)%10000)
	}

	// Store captcha code in session
	r.Session.Set("captcha_code", code)

	// Generate captcha image (130x40)
	img := generateCaptchaImage(code, 130, 40)

	// Write PNG to response
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		r.Response.WriteStatus(500, "captcha encode error")
		return
	}

	r.Response.Header().Set("Content-Type", "image/png")
	r.Response.Header().Set("Cache-Control", "no-cache, no-store, must-revalidate")
	r.Response.Header().Set("Pragma", "no-cache")
	r.Response.Header().Set("Expires", "0")
	r.Response.Write(buf.Bytes())
}

// VerifyCaptcha checks if the user input matches the stored captcha code.
// The stored code is cleared after verification (one-time use).
func VerifyCaptcha(r *ghttp.Request, input string) bool {
	stored := r.Session.MustGet("captcha_code").String()
	if stored == "" || strings.TrimSpace(input) == "" {
		return false
	}
	// Clear captcha after verification (one-time use)
	r.Session.Remove("captcha_code")
	return stored == strings.TrimSpace(input)
}

// generateCaptchaImage creates a PNG image with the given captcha code.
func generateCaptchaImage(code string, width, height int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Background color (light)
	bgColor := color.RGBA{R: 245, G: 245, B: 245, A: 255}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.Set(x, y, bgColor)
		}
	}

	rng := rand.New(rand.NewSource(time.Now().UnixNano()))

	// Draw noise lines (interference)
	for i := 0; i < 4; i++ {
		x1 := rng.Intn(width)
		y1 := rng.Intn(height)
		x2 := rng.Intn(width)
		y2 := rng.Intn(height)
		lineColor := color.RGBA{
			R: uint8(rng.Intn(128)),
			G: uint8(rng.Intn(128)),
			B: uint8(rng.Intn(128)),
			A: 255,
		}
		drawLine(img, x1, y1, x2, y2, lineColor)
	}

	// Draw noise dots
	for i := 0; i < 80; i++ {
		x := rng.Intn(width)
		y := rng.Intn(height)
		dotColor := color.RGBA{
			R: uint8(rng.Intn(200)),
			G: uint8(rng.Intn(200)),
			B: uint8(rng.Intn(200)),
			A: 255,
		}
		img.Set(x, y, dotColor)
	}

	// Draw each digit of the captcha code
	digitWidth := width / (len(code) + 1)
	for i, ch := range code {
		x := digitWidth*(i+1) - 8
		y := height/2 - 6 + rng.Intn(6) - 3
		// Random dark color for each digit
		textColor := color.RGBA{
			R: uint8(20 + rng.Intn(80)),
			G: uint8(20 + rng.Intn(80)),
			B: uint8(20 + rng.Intn(80)),
			A: 255,
		}
		drawDigit(img, x, y, byte(ch), textColor)
	}

	return img
}

// drawLine draws a line between two points.
func drawLine(img *image.RGBA, x1, y1, x2, y2 int, c color.RGBA) {
	dx := abs(x2 - x1)
	dy := abs(y2 - y1)
	sx := 1
	sy := 1
	if x1 > x2 {
		sx = -1
	}
	if y1 > y2 {
		sy = -1
	}
	err := dx - dy
	for {
		img.Set(x1, y1, c)
		if x1 == x2 && y1 == y2 {
			break
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x1 += sx
		}
		if e2 < dx {
			err += dx
			y1 += sy
		}
	}
}

// abs returns absolute value of x.
func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// drawDigit draws a digit character using a simple 5x7 bitmap font.
func drawDigit(img *image.RGBA, x, y int, ch byte, c color.RGBA) {
	// 5x7 bitmap font for digits 0-9
	font := map[byte][7]string{
		'0': {
			"01110",
			"10001",
			"10011",
			"10101",
			"11001",
			"10001",
			"01110",
		},
		'1': {
			"00100",
			"01100",
			"00100",
			"00100",
			"00100",
			"00100",
			"01110",
		},
		'2': {
			"01110",
			"10001",
			"00001",
			"00010",
			"00100",
			"01000",
			"11111",
		},
		'3': {
			"01110",
			"10001",
			"00001",
			"00110",
			"00001",
			"10001",
			"01110",
		},
		'4': {
			"00010",
			"00110",
			"01010",
			"10010",
			"11111",
			"00010",
			"00010",
		},
		'5': {
			"11111",
			"10000",
			"11110",
			"00001",
			"00001",
			"10001",
			"01110",
		},
		'6': {
			"00110",
			"01000",
			"10000",
			"11110",
			"10001",
			"10001",
			"01110",
		},
		'7': {
			"11111",
			"00001",
			"00010",
			"00100",
			"00100",
			"00100",
			"00100",
		},
		'8': {
			"01110",
			"10001",
			"10001",
			"01110",
			"10001",
			"10001",
			"01110",
		},
		'9': {
			"01110",
			"10001",
			"10001",
			"01111",
			"00001",
			"00010",
			"01100",
		},
	}

	digits, ok := font[ch]
	if !ok {
		return
	}

	for row, line := range digits {
		for col, px := range line {
			if px == '1' {
				img.Set(x+col, y+row, c)
			}
		}
	}
}
