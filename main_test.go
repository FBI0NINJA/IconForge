package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{uint8(x * 255 / w), uint8(y * 255 / h), 200, 255})
		}
	}
	return img
}

func TestEncodeICOStructure(t *testing.T) {
	sizes := []int{16, 32, 256}
	data, err := makeIcon(testImage(300, 300), sizes)
	if err != nil {
		t.Fatalf("makeIcon: %v", err)
	}
	if len(data) < 6 || data[0] != 0 || data[1] != 0 || data[2] != 1 || data[3] != 0 {
		t.Fatalf("bad header: % x", data[:6])
	}
	back, err := decodeICO(data)
	if err != nil {
		t.Fatalf("decodeICO: %v", err)
	}
	if len(back) != len(sizes) {
		t.Fatalf("want %d entries, got %d", len(sizes), len(back))
	}
	for i, im := range back {
		if im.Size != sizes[i] {
			t.Fatalf("entry %d: want size %d, got %d", i, sizes[i], im.Size)
		}
		img, err := png.Decode(bytes.NewReader(im.PNG))
		if err != nil {
			t.Fatalf("entry %d is not a png: %v", i, err)
		}
		if img.Bounds().Dx() != sizes[i] || img.Bounds().Dy() != sizes[i] {
			t.Fatalf("entry %d: image is %v", i, img.Bounds())
		}
	}
}

func TestParseSizes(t *testing.T) {
	got, err := parseSizes("48, 16,32px,16")
	if err != nil {
		t.Fatalf("parseSizes: %v", err)
	}
	want := []int{16, 32, 48}
	if len(got) != len(want) {
		t.Fatalf("want %v, got %v", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("want %v, got %v", want, got)
		}
	}
	for _, bad := range []string{"", "abc", "4", "512"} {
		if _, err := parseSizes(bad); err == nil {
			t.Fatalf("%q should be refused", bad)
		}
	}
}

func TestFitKeepsAspectRatio(t *testing.T) {
	img := fit(testImage(200, 100), 64)
	if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
		t.Fatalf("icon canvas is %v, want 64x64", img.Bounds())
	}
	if a := img.NRGBAAt(32, 2).A; a != 0 {
		t.Fatalf("top edge should stay transparent, alpha %d", a)
	}
	if a := img.NRGBAAt(32, 32).A; a != 255 {
		t.Fatalf("centre should be solid, alpha %d", a)
	}
}

func TestResampleSize(t *testing.T) {
	out := resample(testImage(400, 400), 17, 9)
	if out.Bounds().Dx() != 17 || out.Bounds().Dy() != 9 {
		t.Fatalf("got %v", out.Bounds())
	}
}

func TestConvertFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "logo.png")
	f, err := os.Create(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, testImage(256, 256)); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := convertFile(src, "", []int{16, 32}); err != nil {
		t.Fatalf("convertFile: %v", err)
	}
	got := filepath.Join(dir, "logo.ico")
	data, err := os.ReadFile(got)
	if err != nil {
		t.Fatalf("no icon written: %v", err)
	}
	if len(data) < 100 {
		t.Fatalf("icon is only %d bytes", len(data))
	}
}

func TestIconEndpoint(t *testing.T) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, testImage(128, 128)); err != nil {
		t.Fatal(err)
	}
	body := &bytes.Buffer{}
	boundary := "testboundary"
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString("Content-Disposition: form-data; name=\"sizes\"\r\n\r\n16,48\r\n")
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString("Content-Disposition: form-data; name=\"file\"; filename=\"mark.png\"\r\n")
	body.WriteString("Content-Type: image/png\r\n\r\n")
	body.Write(buf.Bytes())
	body.WriteString("\r\n--" + boundary + "--\r\n")

	req := httptest.NewRequest(http.MethodPost, "/api/icon", body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if got := rec.Header().Get("X-Icon-Sizes"); got != "16,48" {
		t.Fatalf("sizes header %q", got)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.Contains(cd, "mark.ico") {
		t.Fatalf("download name %q", cd)
	}
	imgs, err := decodeICO(rec.Body.Bytes())
	if err != nil || len(imgs) != 2 {
		t.Fatalf("response is not a two size icon: %v %d", err, len(imgs))
	}
}

func TestIconEndpointRejectsText(t *testing.T) {
	body := &bytes.Buffer{}
	boundary := "b2"
	body.WriteString("--" + boundary + "\r\n")
	body.WriteString("Content-Disposition: form-data; name=\"file\"; filename=\"notes.txt\"\r\n\r\n")
	body.WriteString("hello")
	body.WriteString("\r\n--" + boundary + "--\r\n")
	req := httptest.NewRequest(http.MethodPost, "/api/icon", body)
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", rec.Code)
	}
}

func TestHealth(t *testing.T) {
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/health", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "1.0.0") {
		t.Fatalf("health: %d %s", rec.Code, rec.Body.String())
	}
}

func TestPageMentionsByline(t *testing.T) {
	rec := httptest.NewRecorder()
	newMux().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	page := rec.Body.String()
	if !strings.Contains(page, "إنشاء أحمد سيد") {
		t.Fatal("the page should carry the byline")
	}
	if !strings.Contains(page, "IconForge") {
		t.Fatal("the page should carry the name")
	}
}
