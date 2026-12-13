package assets

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/jpeg"
)

const (
	exifOrientationTag = 0x0112
	exifShortType      = 3
)

func normalizeJPEG(data []byte, ext string) ([]byte, error) {
	if ext != ".jpg" { return data, nil }
	orientation := jpegOrientation(data)
	if orientation < 2 || orientation > 8 { return data, nil }
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil { return nil, fmt.Errorf("assets: decode jpeg: %w", err) }
	var out bytes.Buffer
	if err := jpeg.Encode(&out, orientImage(img, orientation), &jpeg.Options{Quality: 92}); err != nil {
		return nil, fmt.Errorf("assets: encode jpeg: %w", err)
	}
	return out.Bytes(), nil
}

func jpegOrientation(data []byte) int {
	if len(data) < 4 || data[0] != 0xff || data[1] != 0xd8 { return 1 }
	for i := 2; i < len(data); {
		if data[i] != 0xff { return 1 }
		for i < len(data) && data[i] == 0xff { i++ }
		if i >= len(data) { return 1 }
		marker := data[i]; i++
		switch {
		case marker == 0xd8 || marker == 0x01 || marker >= 0xd0 && marker <= 0xd7:
			continue
		case marker == 0xda || marker == 0xd9:
			return 1
		}
		if i+2 > len(data) { return 1 }
		length := int(binary.BigEndian.Uint16(data[i : i+2]))
		if length < 2 || i+length > len(data) { return 1 }
		payload := data[i+2 : i+length]
		if marker == 0xe1 && len(payload) >= 6 && string(payload[:6]) == "Exif\x00\x00" {
			if orientation := tiffOrientation(payload[6:]); orientation != 1 { return orientation }
		}
		i += length
	}
	return 1
}

func tiffOrientation(data []byte) int {
	if len(data) < 8 { return 1 }
	var order binary.ByteOrder
	switch string(data[:2]) {
	case "II":
		order = binary.LittleEndian
	case "MM":
		order = binary.BigEndian
	default:
		return 1
	}
	if order.Uint16(data[2:4]) != 42 { return 1 }
	ifd := int(order.Uint32(data[4:8]))
	if ifd < 8 || ifd+2 > len(data) { return 1 }
	count := int(order.Uint16(data[ifd : ifd+2]))
	for i := 0; i < count; i++ {
		entry := ifd + 2 + i*12
		if entry+12 > len(data) { return 1 }
		if order.Uint16(data[entry:entry+2]) != exifOrientationTag { continue }
		if order.Uint16(data[entry+2:entry+4]) != exifShortType || order.Uint32(data[entry+4:entry+8]) < 1 { return 1 }
		value := int(order.Uint16(data[entry+8 : entry+10]))
		if value >= 1 && value <= 8 { return value }
		return 1
	}
	return 1
}

func orientImage(src image.Image, orientation int) image.Image {
	bounds := src.Bounds(); width, height := bounds.Dx(), bounds.Dy()
	outWidth, outHeight := width, height
	if orientation >= 5 { outWidth, outHeight = height, width }
	dst := image.NewRGBA(image.Rect(0, 0, outWidth, outHeight))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			var dx, dy int
			switch orientation {
			case 2: dx, dy = width-1-x, y
			case 3: dx, dy = width-1-x, height-1-y
			case 4: dx, dy = x, height-1-y
			case 5: dx, dy = y, x
			case 6: dx, dy = height-1-y, x
			case 7: dx, dy = height-1-y, width-1-x
			case 8: dx, dy = y, width-1-x
			default: dx, dy = x, y
			}
			dst.Set(dx, dy, src.At(bounds.Min.X+x, bounds.Min.Y+y))
		}
	}
	return dst
}
