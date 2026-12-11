package domain

import "testing"

func TestDetectAndValidateImage(t *testing.T) {
	if _, _, err := DetectAndValidateImage(nil); err != ErrEmptyMedia {
		t.Fatalf("empty got %v, want ErrEmptyMedia", err)
	}
	oversize := make([]byte, MaxEventImageBytes+1)
	oversize[0], oversize[1], oversize[2] = 0xFF, 0xD8, 0xFF
	if _, _, err := DetectAndValidateImage(oversize); err != ErrMediaTooLarge {
		t.Fatalf("oversize got %v, want ErrMediaTooLarge", err)
	}
	if _, _, err := DetectAndValidateImage([]byte("<svg></svg>")); err == nil {
		t.Fatal("expected unsupported error for svg")
	}
	mime, ext, err := DetectAndValidateImage([]byte{0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00})
	if err != nil || mime != "image/png" || ext != "png" {
		t.Fatalf("png got mime=%s ext=%s err=%v", mime, ext, err)
	}
}
