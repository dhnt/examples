package main

import (
	"bytes"
	"encoding/binary"
	"image"
)

// Keep EXIF orientation handling aligned with the posting sheet encoder.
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

func resizePhoto(src image.Image) image.Image {
	const limit = 1600
	bounds := src.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	long := max(w, h)
	if long <= limit {
		return src
	}
	width, height := max(1, w*limit/long), max(1, h*limit/long)
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(x, y, src.At(bounds.Min.X+x*w/width, bounds.Min.Y+y*h/height))
		}
	}
	return dst
}
