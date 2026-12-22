package render

import (
	"bytes"
	"image"
	"image/jpeg"
	"os"
	"testing"

	"github.com/arthurhrc/kardec"
	"github.com/arthurhrc/kardec/internal/layout"
	"github.com/arthurhrc/kardec/internal/pdf"
)

func TestGrayscaleJPEGDeclaresItsColorSpace(t *testing.T) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	doc := kardec.New(kardec.PageA4, kardec.MarginsNormal).Image(buf.Bytes()).Build()
	if out := mustBytes(t, doc); !bytes.Contains(out, []byte("/ColorSpace /DeviceGray")) {
		t.Error("a one-channel JPEG must not be declared as RGB")
	}
}

func TestCMYKJPEGIsConvertedToRGB(t *testing.T) {
	data, err := os.ReadFile("testdata/cmyk-red.jpg")
	if err != nil {
		t.Fatal(err)
	}
	img, err := encodeImage(&layout.PlacedImage{Data: data, Format: kardec.ImageFormatJPEG})
	if err != nil {
		t.Fatal(err)
	}
	if img.Encoding != pdf.ImageRawRGB || img.Data[0] < 200 || img.Data[1] > 60 || img.Data[2] > 60 {
		t.Errorf("first pixel is %v, want red", img.Data[:3])
	}
}
