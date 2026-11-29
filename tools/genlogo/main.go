// Command genlogo renders the MeowFlixEmby logo styles into the raster
// assets the program embeds. Shapes are signed distance fields in a 512x512
// design space, so every size gets exact anti-aliasing.
//
//	go run ./tools/genlogo
//
// Outputs, for each style in styles.go:
//
//	internal/tray/icons/<style>.ico   multi-size ICO for the Windows tray
//	internal/ui/web/icons/<style>.png 128x128 PNG for the settings page
//	assets/logo-<style>.png           512x512 PNG (docs)
//
// plus assets/logo.png, the default style at 512x512 (README).
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

const design = 512.0

func main() {
	root := "."
	if len(os.Args) > 1 {
		root = os.Args[1]
	}
	for _, dir := range []string{"assets", "internal/tray/icons", "internal/ui/web/icons"} {
		must(os.MkdirAll(filepath.Join(root, dir), 0o755))
	}
	for _, s := range styles {
		must(writePNG(filepath.Join(root, "assets", "logo-"+s.name+".png"), render(s.logo, 512)))
		must(writePNG(filepath.Join(root, "internal", "ui", "web", "icons", s.name+".png"), render(s.logo, 128)))
		must(writeICO(filepath.Join(root, "internal", "tray", "icons", s.name+".ico"), s.logo, []int{16, 20, 24, 32, 40, 48, 64, 256}))
	}
	must(writePNG(filepath.Join(root, "assets", "logo.png"), render(styles[0].logo, 512)))
	must(writeSheet(filepath.Join(root, "assets", "logo-styles.png")))
	fmt.Printf("%d logo styles written\n", len(styles))
}

func must(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// ---- model --------------------------------------------------------------------

type vec struct{ x, y float64 }

func v(x, y float64) vec              { return vec{x, y} }
func (a vec) sub(b vec) vec           { return vec{a.x - b.x, a.y - b.y} }
func (a vec) add(b vec) vec           { return vec{a.x + b.x, a.y + b.y} }
func (a vec) mul(k float64) vec       { return vec{a.x * k, a.y * k} }
func (a vec) dot(b vec) float64       { return a.x*b.x + a.y*b.y }
func (a vec) cross(b vec) float64     { return a.x*b.y - a.y*b.x }
func (a vec) length() float64         { return math.Hypot(a.x, a.y) }
func clamp(x, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, x)) }

// rgba is a straight-alpha colour with components in 0..1.
type rgba struct{ r, g, b, a float64 }

func hex(s string) rgba {
	var r, g, b uint8
	fmt.Sscanf(s, "#%02x%02x%02x", &r, &g, &b)
	return rgba{float64(r) / 255, float64(g) / 255, float64(b) / 255, 1}
}

func (c rgba) alpha(a float64) rgba { c.a *= a; return c }

func mix(a, b rgba, t float64) rgba {
	return rgba{a.r + (b.r-a.r)*t, a.g + (b.g-a.g)*t, a.b + (b.b-a.b)*t, a.a + (b.a-a.a)*t}
}

// shape is a signed distance (design px): negative inside.
type shape func(p vec) float64

// paint colours a point.
type paint func(p vec) rgba

// layer is a shape filled with a paint; blur > 0 softens the edge (shadows).
type layer struct {
	shape shape
	paint paint
	blur  float64
}

type logo []layer

// ---- shapes -------------------------------------------------------------------

func circle(c vec, r float64) shape {
	return func(p vec) float64 { return p.sub(c).length() - r }
}

// ellipse is an approximate SDF, exact enough for edge anti-aliasing.
func ellipse(c vec, rx, ry float64) shape {
	return func(p vec) float64 {
		q := p.sub(c)
		k := math.Hypot(q.x/rx, q.y/ry)
		return (k - 1) * math.Min(rx, ry)
	}
}

func roundRect(c vec, hw, hh, r float64) shape {
	return func(p vec) float64 {
		q := p.sub(c)
		dx := math.Abs(q.x) - hw + r
		dy := math.Abs(q.y) - hh + r
		out := math.Hypot(math.Max(dx, 0), math.Max(dy, 0))
		return out + math.Min(math.Max(dx, dy), 0) - r
	}
}

// triangle is the exact SDF of triangle abc.
func triangle(a, b, c vec) shape {
	return func(p vec) float64 {
		e0, e1, e2 := b.sub(a), c.sub(b), a.sub(c)
		v0, v1, v2 := p.sub(a), p.sub(b), p.sub(c)
		seg := func(e, w vec) vec { return w.sub(e.mul(clamp(w.dot(e)/e.dot(e), 0, 1))) }
		pq0, pq1, pq2 := seg(e0, v0), seg(e1, v1), seg(e2, v2)
		s := math.Copysign(1, e0.cross(e2.mul(-1)))
		d := math.Min(math.Min(pq0.dot(pq0), pq1.dot(pq1)), pq2.dot(pq2))
		sg := math.Min(math.Min(s*e0.cross(v0), s*e1.cross(v1)), s*e2.cross(v2))
		return -math.Sqrt(d) * math.Copysign(1, sg)
	}
}

// roundTriangle keeps the outline of abc but rounds its corners by r.
func roundTriangle(a, b, c vec, r float64) shape {
	ia, ib, ic := inset(a, b, c, r)
	t := triangle(ia, ib, ic)
	return func(p vec) float64 { return t(p) - r }
}

// inset shrinks a triangle towards its incentre so its edges move in by r.
func inset(a, b, c vec, r float64) (vec, vec, vec) {
	la, lb, lc := b.sub(c).length(), a.sub(c).length(), a.sub(b).length()
	per := la + lb + lc
	in := a.mul(la / per).add(b.mul(lb / per)).add(c.mul(lc / per))
	s := per / 2
	inr := math.Sqrt(s*(s-la)*(s-lb)*(s-lc)) / s
	k := (inr - r) / inr
	f := func(p vec) vec { return in.add(p.sub(in).mul(k)) }
	return f(a), f(b), f(c)
}

func union(shapes ...shape) shape {
	return func(p vec) float64 {
		d := math.Inf(1)
		for _, s := range shapes {
			d = math.Min(d, s(p))
		}
		return d
	}
}

// smoothUnion blends shapes with a fillet of size k.
func smoothUnion(k float64, shapes ...shape) shape {
	return func(p vec) float64 {
		d := shapes[0](p)
		for _, s := range shapes[1:] {
			b := s(p)
			h := clamp(0.5+0.5*(b-d)/k, 0, 1)
			d = b + (d-b)*h - k*h*(1-h)
		}
		return d
	}
}

func subtract(a shape, cut ...shape) shape {
	return func(p vec) float64 {
		d := a(p)
		for _, c := range cut {
			d = math.Max(d, -c(p))
		}
		return d
	}
}

// stroke turns a shape into its outline of width w, centred on the edge.
func stroke(s shape, w float64) shape {
	return func(p vec) float64 { return math.Abs(s(p)) - w/2 }
}

func translate(s shape, d vec) shape {
	return func(p vec) float64 { return s(p.sub(d)) }
}

// mirror reflects shape s across the vertical centre line.
func mirror(s shape) shape {
	return func(p vec) float64 { return s(v(design-p.x, p.y)) }
}

// ---- paints -------------------------------------------------------------------

func solid(c rgba) paint { return func(vec) rgba { return c } }

// linear interpolates from c0 at point a to c1 at point b.
func linear(a, b vec, c0, c1 rgba) paint {
	d := b.sub(a)
	l2 := d.dot(d)
	return func(p vec) rgba { return mix(c0, c1, clamp(p.sub(a).dot(d)/l2, 0, 1)) }
}

// ---- rendering ----------------------------------------------------------------

func render(l logo, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	scale := design / float64(size) // design px per output px
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			p := v((float64(px)+0.5)*scale, (float64(py)+0.5)*scale)
			var r, g, b, a float64 // premultiplied
			for _, ly := range l {
				d := ly.shape(p)
				edge := math.Max(scale, ly.blur)
				cov := clamp(0.5-d/edge, 0, 1)
				if cov == 0 {
					continue
				}
				c := ly.paint(p)
				ca := c.a * cov
				r = c.r*ca + r*(1-ca)
				g = c.g*ca + g*(1-ca)
				b = c.b*ca + b*(1-ca)
				a = ca + a*(1-ca)
			}
			if a <= 0 {
				continue
			}
			img.SetNRGBA(px, py, color.NRGBA{
				R: uint8(math.Round(clamp(r/a, 0, 1) * 255)),
				G: uint8(math.Round(clamp(g/a, 0, 1) * 255)),
				B: uint8(math.Round(clamp(b/a, 0, 1) * 255)),
				A: uint8(math.Round(clamp(a, 0, 1) * 255)),
			})
		}
	}
	return img
}

// writeSheet renders every style side by side at 160px and 32px, on light
// and dark backgrounds, for reviewing the designs.
func writeSheet(path string) error {
	const big, small, pad = 160, 32, 24
	w := pad + len(styles)*(big+pad)
	h := 2 * (pad + big + pad + small + pad)
	sheet := image.NewNRGBA(image.Rect(0, 0, w, h))
	bgs := []color.NRGBA{{0xF3, 0xF3, 0xF3, 0xFF}, {0x20, 0x20, 0x20, 0xFF}}
	for row, bg := range bgs {
		y0 := row * h / 2
		for y := y0; y < y0+h/2; y++ {
			for x := 0; x < w; x++ {
				sheet.SetNRGBA(x, y, bg)
			}
		}
		for i, s := range styles {
			x := pad + i*(big+pad)
			over(sheet, render(s.logo, big), x, y0+pad)
			over(sheet, render(s.logo, small), x+(big-small)/2, y0+pad+big+pad)
		}
	}
	return writePNG(path, sheet)
}

func over(dst *image.NRGBA, src *image.NRGBA, ox, oy int) {
	b := src.Bounds()
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			s := src.NRGBAAt(x, y)
			d := dst.NRGBAAt(ox+x, oy+y)
			a := float64(s.A) / 255
			bl := func(sc, dc uint8) uint8 { return uint8(math.Round(float64(sc)*a + float64(dc)*(1-a))) }
			dst.SetNRGBA(ox+x, oy+y, color.NRGBA{bl(s.R, d.R), bl(s.G, d.G), bl(s.B, d.B), 0xFF})
		}
	}
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func writePNG(path string, img image.Image) error {
	data, err := encodePNG(img)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// writeICO writes an ICO whose entries are PNG-compressed (supported since
// Windows Vista and by LoadImage, which the tray uses).
func writeICO(path string, l logo, sizes []int) error {
	images := make([][]byte, len(sizes))
	for i, s := range sizes {
		data, err := encodePNG(render(l, s))
		if err != nil {
			return err
		}
		images[i] = data
	}
	var buf bytes.Buffer
	le := binary.LittleEndian
	_ = binary.Write(&buf, le, [3]uint16{0, 1, uint16(len(sizes))}) // reserved, type=icon, count
	offset := 6 + 16*len(sizes)
	for i, s := range sizes {
		dim := uint8(s)
		if s >= 256 {
			dim = 0 // 0 means 256
		}
		buf.Write([]byte{dim, dim, 0, 0})                  // width, height, palette, reserved
		_ = binary.Write(&buf, le, [2]uint16{1, 32})       // planes, bpp
		_ = binary.Write(&buf, le, uint32(len(images[i]))) // size
		_ = binary.Write(&buf, le, uint32(offset))         // offset
		offset += len(images[i])
	}
	for _, data := range images {
		buf.Write(data)
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
