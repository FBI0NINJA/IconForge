// IconForge - turn any PNG or JPG into a proper multi-size Windows .ico.
// إنشاء أحمد سيد
package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/jpeg"
	"image/png"
	"io"
	"math"
	"mime"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const version = "1.0.0"

//go:embed index.html
var indexHTML []byte

var defaultSizes = []int{16, 24, 32, 48, 64, 128, 256}

type iconImage struct {
	Size int
	PNG  []byte
}

func writeU16(b *bytes.Buffer, v uint16) {
	var t [2]byte
	binary.LittleEndian.PutUint16(t[:], v)
	b.Write(t[:])
}

func writeU32(b *bytes.Buffer, v uint32) {
	var t [4]byte
	binary.LittleEndian.PutUint32(t[:], v)
	b.Write(t[:])
}

// encodeICO packs the given PNG payloads into a Windows icon file.
func encodeICO(images []iconImage) ([]byte, error) {
	if len(images) == 0 {
		return nil, fmt.Errorf("nothing to encode")
	}
	if len(images) > 64 {
		return nil, fmt.Errorf("too many sizes")
	}
	var head bytes.Buffer
	head.Write([]byte{0, 0, 1, 0})
	writeU16(&head, uint16(len(images)))

	offset := 6 + 16*len(images)
	var dir, data bytes.Buffer
	for _, im := range images {
		dim := byte(im.Size)
		if im.Size >= 256 {
			dim = 0
		}
		dir.WriteByte(dim)
		dir.WriteByte(dim)
		dir.WriteByte(0)
		dir.WriteByte(0)
		writeU16(&dir, 1)
		writeU16(&dir, 32)
		writeU32(&dir, uint32(len(im.PNG)))
		writeU32(&dir, uint32(offset+data.Len()))
		data.Write(im.PNG)
	}
	out := make([]byte, 0, head.Len()+dir.Len()+data.Len())
	out = append(out, head.Bytes()...)
	out = append(out, dir.Bytes()...)
	out = append(out, data.Bytes()...)
	return out, nil
}

// decodeICO reads back a PNG based icon file, used by the tests.
func decodeICO(b []byte) ([]iconImage, error) {
	if len(b) < 6 {
		return nil, fmt.Errorf("short file")
	}
	if binary.LittleEndian.Uint16(b[0:2]) != 0 || binary.LittleEndian.Uint16(b[2:4]) != 1 {
		return nil, fmt.Errorf("not an icon file")
	}
	n := int(binary.LittleEndian.Uint16(b[4:6]))
	if len(b) < 6+16*n {
		return nil, fmt.Errorf("truncated directory")
	}
	out := make([]iconImage, 0, n)
	for i := 0; i < n; i++ {
		e := b[6+16*i : 6+16*(i+1)]
		size := int(e[0])
		if size == 0 {
			size = 256
		}
		length := int(binary.LittleEndian.Uint32(e[8:12]))
		start := int(binary.LittleEndian.Uint32(e[12:16]))
		if start < 0 || length < 0 || start+length > len(b) {
			return nil, fmt.Errorf("bad entry %d", i)
		}
		out = append(out, iconImage{Size: size, PNG: b[start : start+length]})
	}
	return out, nil
}

func parseSizes(s string) ([]int, error) {
	parts := strings.Split(s, ",")
	seen := map[int]bool{}
	var out []int
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		n, err := strconv.Atoi(strings.TrimSuffix(strings.ToLower(p), "px"))
		if err != nil {
			return nil, fmt.Errorf("%q is not a size", p)
		}
		if n < 8 || n > 256 {
			return nil, fmt.Errorf("%d is outside 8 to 256", n)
		}
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	if len(out) > 16 {
		return nil, fmt.Errorf("choose at most 16 sizes")
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no sizes given")
	}
	sortInts(out)
	return out, nil
}

func sortInts(v []int) {
	for i := 1; i < len(v); i++ {
		for j := i; j > 0 && v[j] < v[j-1]; j-- {
			v[j], v[j-1] = v[j-1], v[j]
		}
	}
}

func toNRGBA(src image.Image) *image.NRGBA {
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	return dst
}

func clamp(v float64) uint8 {
	if v <= 0 {
		return 0
	}
	if v >= 255 {
		return 255
	}
	return uint8(v + 0.5)
}

// sample reads the source at a fractional position, averaging colour by alpha so
// transparent edges do not darken the icon.
func sample(src *image.NRGBA, fx, fy float64) (r, g, b, a float64) {
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if fx < 0 {
		fx = 0
	}
	if fy < 0 {
		fy = 0
	}
	if fx > float64(w-1) {
		fx = float64(w - 1)
	}
	if fy > float64(h-1) {
		fy = float64(h - 1)
	}
	x0 := int(math.Floor(fx))
	y0 := int(math.Floor(fy))
	x1 := x0 + 1
	if x1 >= w {
		x1 = w - 1
	}
	y1 := y0 + 1
	if y1 >= h {
		y1 = h - 1
	}
	tx := fx - float64(x0)
	ty := fy - float64(y0)
	c00 := src.NRGBAAt(x0, y0)
	c10 := src.NRGBAAt(x1, y0)
	c01 := src.NRGBAAt(x0, y1)
	c11 := src.NRGBAAt(x1, y1)
	w00 := (1 - tx) * (1 - ty)
	w10 := tx * (1 - ty)
	w01 := (1 - tx) * ty
	w11 := tx * ty
	pa := w00*float64(c00.A) + w10*float64(c10.A) + w01*float64(c01.A) + w11*float64(c11.A)
	pr := w00*float64(c00.R)*float64(c00.A) + w10*float64(c10.R)*float64(c10.A) +
		w01*float64(c01.R)*float64(c01.A) + w11*float64(c11.R)*float64(c11.A)
	pg := w00*float64(c00.G)*float64(c00.A) + w10*float64(c10.G)*float64(c10.A) +
		w01*float64(c01.G)*float64(c01.A) + w11*float64(c11.G)*float64(c11.A)
	pb := w00*float64(c00.B)*float64(c00.A) + w10*float64(c10.B)*float64(c10.A) +
		w01*float64(c01.B)*float64(c01.A) + w11*float64(c11.B)*float64(c11.A)
	if pa > 0 {
		r = pr / pa
		g = pg / pa
		b = pb / pa
	}
	a = pa
	return
}

// resample scales the source to dw x dh with a small supersampled filter.
func resample(src *image.NRGBA, dw, dh int) *image.NRGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	steps := 4
	if dw >= sw && dh >= sh {
		steps = 2
	}
	total := float64(steps * steps)
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var pr, pg, pb, pa float64
			for sy := 0; sy < steps; sy++ {
				for sx := 0; sx < steps; sx++ {
					fx := (float64(x)+(float64(sx)+0.5)/float64(steps))*float64(sw)/float64(dw) - 0.5
					fy := (float64(y)+(float64(sy)+0.5)/float64(steps))*float64(sh)/float64(dh) - 0.5
					r, g, b, a := sample(src, fx, fy)
					pr += r * a
					pg += g * a
					pb += b * a
					pa += a
				}
			}
			c := color.NRGBA{}
			if pa > 0 {
				c.R = clamp(pr / pa)
				c.G = clamp(pg / pa)
				c.B = clamp(pb / pa)
			}
			c.A = clamp(pa / total)
			dst.SetNRGBA(x, y, c)
		}
	}
	return dst
}

// fit draws the source centred on a transparent square of the given size,
// keeping its aspect ratio.
func fit(src image.Image, size int) *image.NRGBA {
	n := toNRGBA(src)
	sw, sh := n.Bounds().Dx(), n.Bounds().Dy()
	scale := math.Min(float64(size)/float64(sw), float64(size)/float64(sh))
	dw := int(math.Round(float64(sw) * scale))
	dh := int(math.Round(float64(sh) * scale))
	if dw < 1 {
		dw = 1
	}
	if dh < 1 {
		dh = 1
	}
	small := resample(n, dw, dh)
	out := image.NewNRGBA(image.Rect(0, 0, size, size))
	offX := (size - dw) / 2
	offY := (size - dh) / 2
	draw.Draw(out, image.Rect(offX, offY, offX+dw, offY+dh), small, image.Point{}, draw.Over)
	return out
}

func makeIcon(src image.Image, sizes []int) ([]byte, error) {
	images := make([]iconImage, 0, len(sizes))
	for _, s := range sizes {
		img := fit(src, s)
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		images = append(images, iconImage{Size: s, PNG: buf.Bytes()})
	}
	return encodeICO(images)
}

func decodeImage(f io.ReadSeeker) (image.Image, string, error) {
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, "", err
	}
	if cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 24000000 {
		return nil, "", fmt.Errorf("image exceeds 24 megapixels")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, "", err
	}
	return image.Decode(f)
}

func convertFile(in, out string, sizes []int) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	img, format, err := decodeImage(f)
	if err != nil {
		return fmt.Errorf("cannot read %s: %v", filepath.Base(in), err)
	}
	if format != "png" && format != "jpeg" {
		return fmt.Errorf("%s is a %s file, use a PNG or a JPG", filepath.Base(in), format)
	}
	data, err := makeIcon(img, sizes)
	if err != nil {
		return err
	}
	if out == "" {
		out = strings.TrimSuffix(in, filepath.Ext(in)) + ".ico"
	}
	return os.WriteFile(out, data, 0o644)
}

type apiError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func handleIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, apiError{"use POST"})
		return
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		http.Error(w, "open IconForge locally", http.StatusForbidden)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{"the upload was too large or incomplete"})
		return
	}
	defer r.MultipartForm.RemoveAll()
	sizes := defaultSizes
	if s := strings.TrimSpace(r.FormValue("sizes")); s != "" {
		parsed, err := parseSizes(s)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{err.Error()})
			return
		}
		sizes = parsed
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{"no image was sent"})
		return
	}
	defer file.Close()
	img, format, err := decodeImage(file)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, apiError{"that file is not a readable image"})
		return
	}
	if format != "png" && format != "jpeg" {
		writeJSON(w, http.StatusBadRequest, apiError{"use a PNG or a JPG, " + format + " is not supported"})
		return
	}
	data, err := makeIcon(img, sizes)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, apiError{"the icon could not be built"})
		return
	}
	name := strings.TrimSuffix(filepath.Base(header.Filename), filepath.Ext(header.Filename)) + ".ico"
	w.Header().Set("Content-Type", "image/x-icon")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("X-Icon-Sizes", joinInts(sizes))
	w.Write(data)
}

func joinInts(v []int) string {
	parts := make([]string, len(v))
	for i, n := range v {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",")
}

func openBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}

func newMux() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(indexHTML)
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": version, "sizes": defaultSizes})
	})
	mux.HandleFunc("/api/icon", handleIcon)
	return mux
}

func main() {
	port := flag.Int("port", 8765, "local port for the window")
	open := flag.Bool("open", true, "open the page in your browser")
	in := flag.String("in", "", "convert one file and exit, without the window")
	out := flag.String("out", "", "where to write the .ico for -in")
	sizesFlag := flag.String("sizes", "16,24,32,48,64,128,256", "sizes to put inside the icon")
	flag.Parse()

	sizes, err := parseSizes(*sizesFlag)
	if err != nil {
		fmt.Fprintln(os.Stderr, "sizes:", err)
		os.Exit(2)
	}
	if *in != "" {
		if err := convertFile(*in, *out, sizes); err != nil {
			fmt.Fprintln(os.Stderr, "error:", err)
			os.Exit(1)
		}
		dest := *out
		if dest == "" {
			dest = strings.TrimSuffix(*in, filepath.Ext(*in)) + ".ico"
		}
		fmt.Println("done:", dest)
		return
	}

	addr := fmt.Sprintf("127.0.0.1:%d", *port)
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		for p := *port + 1; p < *port+20; p++ {
			if l, e := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); e == nil {
				ln = l
				break
			}
		}
		if ln == nil {
			fmt.Fprintln(os.Stderr, "could not open a local port")
			os.Exit(1)
		}
	}
	url := "http://" + ln.Addr().String() + "/"
	fmt.Println("IconForge", version, "is running at", url)
	fmt.Println("close this window to stop it")
	if *open {
		time.Sleep(150 * time.Millisecond)
		if err := openBrowser(url); err != nil {
			fmt.Println("open this address yourself:", url)
		}
	}
	srv := &http.Server{Handler: newMux(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 45 * time.Second}
	if err := srv.Serve(ln); err != nil {
		fmt.Fprintln(os.Stderr, "stopped:", err)
	}
}
