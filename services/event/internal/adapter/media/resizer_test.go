package media_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/eventflow/eventflow/services/event/internal/adapter/media"
	"github.com/eventflow/eventflow/services/event/internal/domain"
)

func sampleImage() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 100, 50))
	for y := 0; y < 50; y++ {
		for x := 0; x < 100; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x * 2), G: uint8(y * 4), B: 180, A: 255})
		}
	}
	return img
}

func TestStdImageResizer_ProducesThreeVariants(t *testing.T) {
	resizer := media.NewStdImageResizer()

	t.Run("png", func(t *testing.T) {
		var buf bytes.Buffer
		if err := png.Encode(&buf, sampleImage()); err != nil {
			t.Fatal(err)
		}
		variants, err := resizer.ResizeVariants(buf.Bytes(), "image/png")
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range domain.EventImageVariants {
			decoded, err := png.Decode(bytes.NewReader(variants[spec.Name]))
			if err != nil {
				t.Fatalf("decode variant %s: %v", spec.Name, err)
			}
			b := decoded.Bounds()
			if b.Dx() != spec.Width || b.Dy() != spec.Height {
				t.Fatalf("variant %s dimensions = %dx%d, want %dx%d", spec.Name, b.Dx(), b.Dy(), spec.Width, spec.Height)
			}
		}
	})

	t.Run("jpeg", func(t *testing.T) {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, sampleImage(), nil); err != nil {
			t.Fatal(err)
		}
		variants, err := resizer.ResizeVariants(buf.Bytes(), "image/jpeg")
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range domain.EventImageVariants {
			decoded, err := jpeg.Decode(bytes.NewReader(variants[spec.Name]))
			if err != nil {
				t.Fatalf("decode variant %s: %v", spec.Name, err)
			}
			if decoded.Bounds().Dx() != spec.Width || decoded.Bounds().Dy() != spec.Height {
				t.Fatalf("variant %s wrong size", spec.Name)
			}
		}
	})
}

func TestCDNObjectStorage(t *testing.T) {
	st := media.NewCDNObjectStorage("https://cdn.test.local", "https://s3.test.local", []byte("secret"))
	cdn, err := st.PutObject(context.Background(), "events/e1/card.png", "image/png", []byte("ok"))
	if err != nil || cdn != "https://cdn.test.local/events/e1/card.png" {
		t.Fatalf("PutObject: cdn=%q err=%v", cdn, err)
	}
	got, ct, ok := st.GetObject("events/e1/card.png")
	if !ok || ct != "image/png" || string(got) != "ok" {
		t.Fatalf("GetObject mismatch: ok=%v ct=%q data=%q", ok, ct, string(got))
	}
	pre, err := st.PresignUpload(context.Background(), "events/e1/orig.png", "image/png", 1024)
	if err != nil || !strings.Contains(pre.UploadURL, "signature=") {
		t.Fatalf("PresignUpload: %+v err=%v", pre, err)
	}
}
