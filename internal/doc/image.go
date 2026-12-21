package doc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // registers GIF with image.Decode
	"image/jpeg"
	"image/png"
	"slices"

	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/tiff"
	_ "golang.org/x/image/webp" // registers WebP with image.Decode
)

const (
	dpi       = 300
	maxPixels = 200e6
)

// picture is an image ready to be drawn: in grays or, with bw, in pure black
// and white, and no larger than needed for printing.
type picture struct {
	data       []byte
	kind       string // "JPG" or "PNG"
	w, h       int    // pixels of data
	natW, natH int    // pixels of the original, as displayed
}

// renderPicture decodes one image and prepares it for a box of the given size.
func renderPicture(decode decoder, bw bool, boxW, boxH float64) (picture, error) {
	img, orientation, err := decode()
	if err != nil {
		return picture{}, err
	}
	b := img.Bounds()
	natW, natH := b.Dx(), b.Dy()
	if orientation >= 5 && orientation <= 8 {
		natW, natH = natH, natW
	}
	gray := toGray(img, orientation, boxW/25.4*dpi, boxH/25.4*dpi)
	stretchContrast(gray)

	var buf bytes.Buffer
	kind := "JPG"
	if bw {
		kind = "PNG"
		err = png.Encode(&buf, threshold(gray))
	} else {
		err = jpeg.Encode(&buf, gray, &jpeg.Options{Quality: 90})
	}
	if err != nil {
		return picture{}, err
	}
	g := gray.Bounds()
	return picture{buf.Bytes(), kind, g.Dx(), g.Dy(), natW, natH}, nil
}

// imagePages puts each image (each page of a TIFF) on its own page.
func imagePages(data []byte, f *Font, lay Layout, bw bool) ([]byte, error) {
	s := newSheet(f, lay)
	boxW, boxH := s.width(), s.bottom()-lay.Top
	decoders, err := decodeImages(data)
	if err != nil {
		return nil, err
	}
	for i, decode := range decoders {
		pic, err := renderPicture(decode, bw, boxW, boxH)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			s.newPage()
		}
		scale := min(boxW/float64(pic.w), boxH/float64(pic.h))
		w, h := float64(pic.w)*scale, float64(pic.h)*scale
		s.drawPicture(pic, lay.Side+(boxW-w)/2, lay.Top+(boxH-h)/2, w, h)
	}
	return s.bytes()
}

// pictureFromBytes prepares the first picture of an image file.
func pictureFromBytes(data []byte, bw bool, boxW, boxH float64) (picture, error) {
	decoders, err := decodeImages(data)
	if err != nil {
		return picture{}, err
	}
	return renderPicture(decoders[0], bw, boxW, boxH)
}

type decoder func() (image.Image, int, error)

// decodeImages returns one decoder per picture in the file.
func decodeImages(data []byte) ([]decoder, error) {
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if float64(config.Width)*float64(config.Height) > maxPixels {
		return nil, errors.New("image is too large")
	}
	switch format {
	case "tiff":
		return tiffPages(data)
	case "jpeg":
		return []decoder{func() (image.Image, int, error) {
			img, err := jpeg.Decode(bytes.NewReader(data))
			return img, jpegOrientation(data), err
		}}, nil
	}
	return []decoder{func() (image.Image, int, error) {
		img, _, err := image.Decode(bytes.NewReader(data))
		return img, 1, err
	}}, nil
}

// tiffPages walks the directories of a TIFF. The decoder reads only the first
// one, so each page is presented to it as the first.
func tiffPages(data []byte) ([]decoder, error) {
	order := byteOrder(data)
	if order == nil || len(data) < 8 {
		return nil, errors.New("not a TIFF file")
	}
	var pages []decoder
	var seen []uint32
	for off := order.Uint32(data[4:]); off != 0 && int(off)+2 <= len(data) && !slices.Contains(seen, off); {
		seen = append(seen, off)
		entries := int(order.Uint16(data[off:]))
		next := int(off) + 2 + 12*entries
		kind, orientation := ifdTags(data, order, off)
		if kind&1 == 0 { // bit 0 marks a thumbnail
			at := off
			pages = append(pages, func() (image.Image, int, error) {
				page := slices.Clone(data)
				order.PutUint32(page[4:], at)
				config, err := tiff.DecodeConfig(bytes.NewReader(page))
				if err == nil && float64(config.Width)*float64(config.Height) > maxPixels {
					err = errors.New("image is too large")
				}
				if err != nil {
					return nil, 1, err
				}
				img, err := tiff.Decode(bytes.NewReader(page))
				return img, orientation, err
			})
		}
		if next+4 > len(data) || len(seen) > 2000 {
			break
		}
		off = order.Uint32(data[next:])
	}
	if len(pages) == 0 {
		return nil, errors.New("TIFF file without pages")
	}
	return pages, nil
}

func byteOrder(data []byte) binary.ByteOrder {
	switch {
	case bytes.HasPrefix(data, []byte("II")):
		return binary.LittleEndian
	case bytes.HasPrefix(data, []byte("MM")):
		return binary.BigEndian
	}
	return nil
}

// ifdTags returns NewSubfileType and Orientation of one TIFF directory.
func ifdTags(data []byte, order binary.ByteOrder, off uint32) (kind uint32, orientation int) {
	orientation = 1
	if int(off)+2 > len(data) {
		return
	}
	for i := range int(order.Uint16(data[off:])) {
		at := int(off) + 2 + 12*i
		if at+12 > len(data) {
			break
		}
		switch order.Uint16(data[at:]) {
		case 254:
			kind = order.Uint32(data[at+8:])
		case 274:
			orientation = int(order.Uint16(data[at+8:]))
		}
	}
	return
}

// jpegOrientation reads the EXIF orientation that phone cameras set.
func jpegOrientation(data []byte) int {
	for i := 2; i+4 <= len(data) && data[i] == 0xff; {
		marker, length := data[i+1], int(binary.BigEndian.Uint16(data[i+2:]))
		if marker == 0xda || length < 2 || i+2+length > len(data) {
			break
		}
		segment := data[i+4 : i+2+length]
		if tiffData, ok := bytes.CutPrefix(segment, []byte("Exif\x00\x00")); ok && marker == 0xe1 && len(tiffData) >= 8 {
			if order := byteOrder(tiffData); order != nil {
				_, orientation := ifdTags(tiffData, order, order.Uint32(tiffData[4:]))
				return orientation
			}
		}
		i += 2 + length
	}
	return 1
}

// toGray composites onto white, reduces to at most the print resolution and
// applies the orientation.
func toGray(img image.Image, orientation int, boxW, boxH float64) *image.Gray {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if orientation >= 5 && orientation <= 8 {
		boxW, boxH = boxH, boxW // the picture is stored on its side
	}
	if scale := min(boxW/float64(w), boxH/float64(h)); scale < 1 {
		w, h = max(1, int(float64(w)*scale)), max(1, int(float64(h)*scale))
	}
	flat := image.NewGray(image.Rect(0, 0, w, h))
	for i := range flat.Pix {
		flat.Pix[i] = 0xff
	}
	xdraw.ApproxBiLinear.Scale(flat, flat.Bounds(), img, b, xdraw.Over, nil)
	return orient(flat, orientation)
}

// orient undoes an EXIF orientation (1 to 8).
func orient(src *image.Gray, orientation int) *image.Gray {
	if orientation < 2 || orientation > 8 {
		return src
	}
	w, h := src.Rect.Dx(), src.Rect.Dy()
	dw, dh := w, h
	if orientation >= 5 {
		dw, dh = h, w
	}
	dst := image.NewGray(image.Rect(0, 0, dw, dh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch orientation {
			case 2:
				dx, dy = w-1-x, y
			case 3:
				dx, dy = w-1-x, h-1-y
			case 4:
				dx, dy = x, h-1-y
			case 5:
				dx, dy = y, x
			case 6:
				dx, dy = h-1-y, x
			case 7:
				dx, dy = h-1-y, w-1-x
			case 8:
				dx, dy = y, w-1-x
			}
			dst.Pix[dy*dst.Stride+dx] = src.Pix[y*src.Stride+x]
		}
	}
	return dst
}

func histogram(img *image.Gray) (h [256]int) {
	for _, v := range img.Pix {
		h[v]++
	}
	return h
}

// stretchContrast maps the darkest and lightest half percent to black and white.
// Nearly uniform pictures are left alone, so blank paper does not become noise.
func stretchContrast(img *image.Gray) {
	h := histogram(img)
	cut := len(img.Pix) / 200
	low, high := 0, 255
	for sum := 0; low < 255; low++ {
		if sum += h[low]; sum > cut {
			break
		}
	}
	for sum := 0; high > 0; high-- {
		if sum += h[high]; sum > cut {
			break
		}
	}
	if high-low < 64 {
		return
	}
	var lut [256]uint8
	for v := range lut {
		lut[v] = uint8(max(0, min(255, (v-low)*255/(high-low))))
	}
	for i, v := range img.Pix {
		img.Pix[i] = lut[v]
	}
}

// threshold makes a one-bit picture, choosing the cut with Otsu's method.
func threshold(img *image.Gray) *image.Paletted {
	h := histogram(img)
	total, sum := len(img.Pix), 0.0
	for v, n := range h {
		sum += float64(v * n)
	}
	best, cut := -1.0, 127
	count, below := 0, 0.0
	for v, n := range h {
		count += n
		below += float64(v * n)
		if count == 0 || count == total {
			continue
		}
		diff := below/float64(count) - (sum-below)/float64(total-count)
		if score := float64(count) * float64(total-count) * diff * diff; score > best {
			best, cut = score, v
		}
	}
	out := image.NewPaletted(img.Rect, color.Palette{color.Gray{0}, color.Gray{255}})
	for i, v := range img.Pix {
		if int(v) > cut {
			out.Pix[i] = 1
		}
	}
	return out
}
