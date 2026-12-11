package media

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"github.com/eventflow/eventflow/services/event/internal/domain"
)

// StdImageResizer resize anh bang Go stdlib (bilinear) ra dung 3 bien the CDN (EVF-26).
type StdImageResizer struct{}

func NewStdImageResizer() *StdImageResizer {
	return &StdImageResizer{}
}

func (r *StdImageResizer) ResizeVariants(data []byte, contentType string) (map[domain.VariantName][]byte, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", domain.ErrUnsupportedMediaType, err)
	}

	out := make(map[domain.VariantName][]byte, len(domain.EventImageVariants))
	for _, spec := range domain.EventImageVariants {
		resized := resizeBilinear(src, spec.Width, spec.Height)
		var buf bytes.Buffer
		switch contentType {
		case "image/png":
			if err := png.Encode(&buf, resized); err != nil {
				return nil, err
			}
		case "image/jpeg":
			if err := jpeg.Encode(&buf, resized, &jpeg.Options{Quality: 85}); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("unsupported output format")
		}
		out[spec.Name] = buf.Bytes()
	}
	return out, nil
}

func resizeBilinear(src image.Image, w, h int) *image.NRGBA {
	sb := src.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	if sw <= 0 || sh <= 0 {
		return dst
	}

	xRatio := float64(sw-1) / float64(max(1, w-1))
	yRatio := float64(sh-1) / float64(max(1, h-1))

	for y := 0; y < h; y++ {
		sy := yRatio * float64(y)
		y0 := int(sy)
		y1 := min(y0+1, sh-1)
		fy := sy - float64(y0)
		for x := 0; x < w; x++ {
			sx := xRatio * float64(x)
			x0 := int(sx)
			x1 := min(x0+1, sw-1)
			fx := sx - float64(x0)

			c00 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y0)).(color.NRGBA)
			c10 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y0)).(color.NRGBA)
			c01 := color.NRGBAModel.Convert(src.At(sb.Min.X+x0, sb.Min.Y+y1)).(color.NRGBA)
			c11 := color.NRGBAModel.Convert(src.At(sb.Min.X+x1, sb.Min.Y+y1)).(color.NRGBA)

			r := lerp2D(c00.R, c10.R, c01.R, c11.R, fx, fy)
			g := lerp2D(c00.G, c10.G, c01.G, c11.G, fx, fy)
			b := lerp2D(c00.B, c10.B, c01.B, c11.B, fx, fy)
			a := lerp2D(c00.A, c10.A, c01.A, c11.A, fx, fy)
			dst.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return dst
}

func lerp2D(c00, c10, c01, c11 uint8, fx, fy float64) uint8 {
	top := float64(c00)*(1-fx) + float64(c10)*fx
	bot := float64(c01)*(1-fx) + float64(c11)*fx
	v := top*(1-fy) + bot*fy
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return uint8(v + 0.5)
}
