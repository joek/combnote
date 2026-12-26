package photo

import (
	"bytes"
	"encoding/binary"
)

// The functions in this file copy only those parts of an image file that are needed
// to show the picture. Everything else is left out, known or not, because location
// data can be in several places. This includes data after the end of the image, where
// some phones store further pictures or a video.

const (
	pngHeader  = "\x89PNG\r\n\x1a\n"
	exifHeader = "Exif\x00\x00"
	// JPEG markers
	markerSOI  = 0xd8
	markerEOI  = 0xd9
	markerSOS  = 0xda
	markerAPP0 = 0xe0
	markerAPPF = 0xef
	markerCOM  = 0xfe
	// tagOrientation is the Exif field that says how to turn the picture.
	tagOrientation = 0x0112
)

func stripJPEG(data []byte) ([]byte, error) {
	out := append(make([]byte, 0, len(data)+64), 0xff, markerSOI)
	if o := orientationOf(data); o > 1 {
		out = append(out, orientationSegment(o)...)
	}
	for i := 2; ; {
		marker, segment, next := nextSegment(data, i)
		if next < 0 {
			return nil, ErrInvalid
		}
		if marker == markerEOI {
			return append(out, 0xff, markerEOI), nil
		}
		if neededInJPEG(marker, segment) {
			out = append(out, 0xff, marker)
			out = append(out, segment...)
		}
		i = next
		if marker == markerSOS { // followed by the compressed picture up to the next marker
			for ; ; i++ {
				if i+1 >= len(data) {
					return nil, ErrInvalid
				}
				if data[i] == 0xff && data[i+1] != 0 && data[i+1] != 0xff && (data[i+1] < 0xd0 || data[i+1] > 0xd7) {
					break
				}
			}
			out = append(out, data[next:i]...)
		}
	}
}

// nextSegment reads the segment at position i. The segment starts with its length and
// is empty for the end of the image. next is negative if the data is damaged.
func nextSegment(data []byte, i int) (marker byte, segment []byte, next int) {
	if i >= len(data) || data[i] != 0xff {
		return 0, nil, -1
	}
	for i < len(data) && data[i] == 0xff { // may be repeated
		i++
	}
	if i >= len(data) {
		return 0, nil, -1
	}
	marker = data[i]
	i++
	if marker == markerEOI {
		return marker, nil, i
	}
	if i+2 > len(data) {
		return 0, nil, -1
	}
	end := i + int(binary.BigEndian.Uint16(data[i:]))
	if end < i+2 || end > len(data) {
		return 0, nil, -1
	}
	return marker, data[i:end], end
}

func neededInJPEG(marker byte, segment []byte) bool {
	content := segment[2:]
	switch {
	case marker == markerAPP0:
		return bytes.HasPrefix(content, []byte("JFIF\x00"))
	case marker == markerAPP0+2:
		return bytes.HasPrefix(content, []byte("ICC_PROFILE\x00")) // colours
	case marker == markerAPP0+14:
		return bytes.HasPrefix(content, []byte("Adobe")) // colours
	}
	return marker != markerCOM && (marker < markerAPP0 || marker > markerAPPF)
}

// orientationOf returns the Exif orientation of a JPEG image, or 1 if there is none.
func orientationOf(data []byte) int {
	for i := 2; ; {
		marker, segment, next := nextSegment(data, i)
		if next < 0 || marker == markerSOS || marker == markerEOI {
			return 1
		}
		if marker == markerAPP0+1 && bytes.HasPrefix(segment[2:], []byte(exifHeader)) {
			return orientationIn(segment[2+len(exifHeader):])
		}
		i = next
	}
}

func orientationIn(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder = binary.BigEndian
	if string(tiff[:2]) == "II" {
		order = binary.LittleEndian
	}
	start := uint64(order.Uint32(tiff[4:]))
	if start+2 > uint64(len(tiff)) {
		return 1
	}
	fields := tiff[start+2:]
	for range order.Uint16(tiff[start:]) {
		if len(fields) < 12 {
			return 1
		}
		if order.Uint16(fields) == tagOrientation {
			if o := order.Uint16(fields[8:]); o >= 1 && o <= 8 {
				return int(o)
			}
			return 1
		}
		fields = fields[12:]
	}
	return 1
}

// orientationSegment returns an Exif segment that contains nothing but the orientation.
func orientationSegment(orientation int) []byte {
	content := exifHeader + "MM\x00\x2a\x00\x00\x00\x08" + // big endian, fields start at 8
		"\x00\x01" + "\x01\x12\x00\x03\x00\x00\x00\x01\x00" + string(rune(orientation)) + "\x00\x00" + // one field
		"\x00\x00\x00\x00" // no more fields
	return append([]byte{0xff, markerAPP0 + 1, 0, byte(len(content) + 2)}, content...)
}

func stripPNG(data []byte) ([]byte, error) {
	out := append(make([]byte, 0, len(data)), pngHeader...)
	for i := len(pngHeader); ; {
		if len(data)-i < 12 { // length, name and checksum
			return nil, ErrInvalid
		}
		size := uint64(binary.BigEndian.Uint32(data[i:])) + 12
		if size > uint64(len(data)-i) {
			return nil, ErrInvalid
		}
		chunk := data[i : i+int(size)]
		name := string(chunk[4:8])
		switch name {
		case "IHDR", "PLTE", "IDAT", "IEND", "tRNS", "cHRM", "gAMA", "iCCP", "sBIT", "sRGB", "cICP", "pHYs":
			out = append(out, chunk...)
		}
		if name == "IEND" {
			return out, nil
		}
		i += int(size)
	}
}

func stripWebP(data []byte) ([]byte, error) {
	const flagsExifAndXMP = 0x08 | 0x04
	size := uint64(binary.LittleEndian.Uint32(data[4:])) + 8
	if size > uint64(len(data)) {
		return nil, ErrInvalid
	}
	out := append(make([]byte, 0, size), data[:12]...)
	for rest := data[12:max(size, 12)]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil, ErrInvalid
		}
		length := uint64(binary.LittleEndian.Uint32(rest[4:])) + 8
		length += length % 2
		if length > uint64(len(rest)) {
			return nil, ErrInvalid
		}
		switch name := string(rest[:4]); name {
		case "VP8 ", "VP8L", "VP8X", "ALPH", "ICCP":
			start := len(out)
			out = append(out, rest[:length]...)
			if name == "VP8X" && length > 8 {
				out[start+8] &^= flagsExifAndXMP
			}
		}
		rest = rest[length:]
	}
	binary.LittleEndian.PutUint32(out[4:], uint32(len(out)-8))
	return out, nil
}
