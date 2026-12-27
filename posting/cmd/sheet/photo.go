package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var invalid = errors.New("invalid photo")

func copyPhoto(src, folder string, index int) (string, string, error) {
	info, err := os.Lstat(src)
	if err != nil || !info.Mode().IsRegular() || info.Size() > 64<<20 {
		return "", "", invalid
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return "", "", err
	}
	cfg, kind, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || int64(cfg.Width)*int64(cfg.Height) > 50000000 {
		return "", "", invalid
	}
	ext := strings.ToLower(filepath.Ext(src))
	if !(kind == "jpeg" && (ext == ".jpg" || ext == ".jpeg") || kind == "png" && ext == ".png") {
		return "", "", invalid
	}
	im, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", "", err
	}
	im = upright(im, orientation(data, kind))
	name := fmt.Sprintf("photo-%d%s", index, ext)
	out, err := os.OpenFile(filepath.Join(folder, name), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return "", "", err
	}
	hash := sha256.New()
	w := io.MultiWriter(out, hash)
	// Only encode pixels. No original segments or ancillary chunks are copied.
	if kind == "jpeg" {
		err = jpeg.Encode(w, im, &jpeg.Options{Quality: 94})
	} else {
		clearTransparent(im)
		err = png.Encode(w, im)
	}
	if closeErr := out.Close(); err == nil {
		err = closeErr
	}
	return name, fmt.Sprintf("%x", hash.Sum(nil)), err
}

// Read just TIFF IFD0's orientation from JPEG APP1 or PNG eXIf.
func orientation(b []byte, kind string) int {
	if kind == "png" {
		for b = b[8:]; len(b) >= 12; {
			n := int64(binary.BigEndian.Uint32(b))
			if n > int64(len(b)-12) {
				break
			}
			if string(b[4:8]) == "eXIf" {
				return tiffOrientation(b[8 : 8+n])
			}
			b = b[n+12:]
		}
	} else {
		for b = b[2:]; len(b) >= 4 && b[0] == 0xff; {
			if b[1] == 0xff {
				b = b[1:]
				continue
			}
			if b[1] == 0xda || b[1] == 0xd9 {
				break
			}
			n := int(binary.BigEndian.Uint16(b[2:]))
			if n < 2 || n > len(b)-2 {
				break
			}
			if b[1] == 0xe1 && bytes.HasPrefix(b[4:2+n], []byte("Exif\x00\x00")) {
				return tiffOrientation(b[10 : 2+n])
			}
			b = b[2+n:]
		}
	}
	return 1
}

func tiffOrientation(b []byte) int {
	if len(b) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(b[:4]) {
	case "II*\x00":
		order = binary.LittleEndian
	case "MM\x00*":
		order = binary.BigEndian
	default:
		return 1
	}
	off := int64(order.Uint32(b[4:]))
	if off > int64(len(b)-2) {
		return 1
	}
	count := order.Uint16(b[off:])
	for b = b[off+2:]; count > 0 && len(b) >= 12; b = b[12:] {
		if order.Uint16(b) == 274 && order.Uint16(b[2:]) == 3 && order.Uint32(b[4:]) == 1 {
			return int(order.Uint16(b[8:]))
		}
		count--
	}
	return 1
}

func upright(src image.Image, o int) image.Image {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	if o >= 5 {
		w, h = h, w
	}
	dst := image.NewNRGBA64(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			u, v := x, y
			if o == 2 || o == 3 || o == 6 || o == 7 {
				u = w - 1 - x
			}
			if o == 3 || o == 4 || o == 7 || o == 8 {
				v = h - 1 - y
			}
			if o >= 5 {
				u, v = v, u
			}
			dst.Set(x, y, src.At(u, v))
		}
	}
	return dst
}

// PNG stores straight alpha, so erasing a pixel need not erase its RGB.
// Handle both decoder depths and indexed colors, including unused entries.
func clearTransparent(im image.Image) {
	switch p := im.(type) {
	case *image.NRGBA:
		for i := 0; i < len(p.Pix); i += 4 {
			if p.Pix[i+3] == 0 {
				clear(p.Pix[i : i+3])
			}
		}
	case *image.NRGBA64:
		for i := 0; i < len(p.Pix); i += 8 {
			if p.Pix[i+6] == 0 && p.Pix[i+7] == 0 {
				clear(p.Pix[i : i+6])
			}
		}
	case *image.Paletted:
		for i, c := range p.Palette {
			if _, _, _, a := c.RGBA(); a == 0 {
				p.Palette[i] = color.NRGBA{}
			}
		}
	}
}
