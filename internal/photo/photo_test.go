package photo

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"slices"
	"testing"
)

const secret = "GPS 48.2437 N"

// picture is red in the upper left corner, green in the upper right one, blue in the
// lower left one and otherwise white.
func picture(w, h int) image.Image {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			c := color.NRGBA{255, 255, 255, 255}
			switch left, top := x < w/3, y < h/3; {
			case left && top:
				c = color.NRGBA{255, 0, 0, 255}
			case x >= w-w/3 && top:
				c = color.NRGBA{0, 255, 0, 255}
			case left && y >= h-h/3:
				c = color.NRGBA{0, 0, 255, 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func encoded(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func segment(marker byte, content string) []byte {
	return append(binary.BigEndian.AppendUint16([]byte{0xff, marker}, uint16(len(content)+2)), content...)
}

// exif returns little-endian Exif data with an orientation and a location.
func exif(orientation byte) string {
	return exifHeader + "II\x2a\x00\x08\x00\x00\x00" + "\x02\x00" +
		"\x0f\x01\x02\x00\x04\x00\x00\x00ABC\x00" + // some other field first
		"\x12\x01\x03\x00\x01\x00\x00\x00" + string([]byte{orientation, 0, 0, 0}) + "\x00\x00\x00\x00" + secret
}

func process(t *testing.T, data []byte) Photo {
	t.Helper()
	p, err := Process(data)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(p.Data, []byte("GPS")) || bytes.Contains(p.Thumbnail, []byte("GPS")) {
		t.Error("the location is still there")
	}
	again, err := Process(p.Data)
	if err != nil || !bytes.Equal(again.Data, p.Data) {
		t.Errorf("processing the result again changed it (%v)", err)
	}
	return p
}

func TestJPEG(t *testing.T) {
	plain := encoded(t, picture(60, 30))
	icc := segment(0xe2, "ICC_PROFILE\x00\x01\x01colours")
	data := slices.Concat(plain[:2],
		segment(0xe1, exif(1)), segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00"+secret), segment(0xe2, "MPF\x00"+secret), icc,
		segment(0xed, secret), segment(0xfe, secret), plain[2:],
		plain[:2], segment(0xe1, exif(1)), plain[2:], []byte(secret)) // a second picture and other data after the end
	p := process(t, data)
	if want := slices.Concat(plain[:2], icc, plain[2:]); !bytes.Equal(p.Data, want) || p.ContentType != "image/jpeg" {
		t.Errorf("got %d bytes, want %d", len(p.Data), len(want))
	}
}

func TestOrientation(t *testing.T) {
	plain := encoded(t, picture(60, 30))
	// Where the corners red, green, blue and white end up: upper left, upper right, lower left, lower right.
	for orientation, want := range map[byte]string{
		0: "RGBW", 1: "RGBW", 2: "GRWB", 3: "WBGR", 4: "BWRG", 5: "RBGW", 6: "BRWG", 7: "WGBR", 8: "GWRB", 9: "RGBW",
	} {
		p := process(t, slices.Concat(plain[:2], segment(0xe1, exif(orientation)), plain[2:]))
		valid := max(1, int(orientation))
		if orientation == 9 {
			valid = 1
		}
		if got := orientationOf(p.Data); got != valid {
			t.Errorf("orientation %d became %d", orientation, got)
		}
		thumb, err := jpeg.Decode(bytes.NewReader(p.Thumbnail))
		if err != nil {
			t.Fatal(err)
		}
		w, h := thumb.Bounds().Dx(), thumb.Bounds().Dy()
		if upright := valid >= 5; upright != (h > w) {
			t.Errorf("orientation %d: thumbnail has %dx%d pixels", orientation, w, h)
		}
		got := ""
		for _, at := range []image.Point{{3, 3}, {w - 4, 3}, {3, h - 4}, {w - 4, h - 4}} {
			r, g, b, _ := thumb.At(at.X, at.Y).RGBA()
			switch red, green, blue := r > 0x8000, g > 0x8000, b > 0x8000; {
			case red && green && blue:
				got += "W"
			case red:
				got += "R"
			case green:
				got += "G"
			case blue:
				got += "B"
			}
		}
		if got != want {
			t.Errorf("orientation %d: corners are %s, want %s", orientation, got, want)
		}
	}
}

func chunk(name, content string) []byte {
	b := append(binary.BigEndian.AppendUint32(nil, uint32(len(content))), name+content...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE(b[4:]))
}

func TestPNG(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, picture(1000, 20)); err != nil {
		t.Fatal(err)
	}
	plain := b.Bytes()
	const afterHeader = 8 + 25
	p := process(t, slices.Concat(plain[:afterHeader], chunk("eXIf", secret), chunk("tEXt", "Comment\x00"+secret), chunk("prVt", secret), plain[afterHeader:], []byte(secret)))
	if !bytes.Equal(p.Data, plain) || p.ContentType != "image/png" {
		t.Error("the picture changed")
	}
	thumb, err := jpeg.DecodeConfig(bytes.NewReader(p.Thumbnail))
	if err != nil || thumb.Width != 480 || thumb.Height != 9 {
		t.Errorf("thumbnail: %+v, %v", thumb, err)
	}
}

func TestWebP(t *testing.T) {
	plain, err := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	if err != nil {
		t.Fatal(err)
	}
	build := func(chunks ...string) []byte {
		b := []byte("RIFF\x00\x00\x00\x00WEBP")
		for i := 0; i < len(chunks); i += 2 {
			b = append(binary.LittleEndian.AppendUint32(append(b, chunks[i]...), uint32(len(chunks[i+1]))), chunks[i+1]...)
			b = append(b, make([]byte, len(chunks[i+1])%2)...)
		}
		binary.LittleEndian.PutUint32(b[4:], uint32(len(b)-8))
		return b
	}
	picture := string(plain[20 : 20+binary.LittleEndian.Uint32(plain[16:])])
	const size = "\x00\x00\x00\x00\x00\x00\x00\x00\x00" // reserved, width-1, height-1
	p := process(t, append(build("VP8X", "\x0c"+size, "VP8L", picture, "EXIF", secret, "XMP ", secret), secret...))
	if want := build("VP8X", "\x00"+size, "VP8L", picture); !bytes.Equal(p.Data, want) || p.ContentType != "image/webp" {
		t.Errorf("got %q, want %q", p.Data, want)
	}
}

func TestRejected(t *testing.T) {
	plain := encoded(t, picture(60, 30))
	var b bytes.Buffer
	if err := png.Encode(&b, picture(60, 30)); err != nil {
		t.Fatal(err)
	}
	pngImage := b.Bytes()
	huge := bytes.Clone(plain)
	i := bytes.Index(huge, []byte{0xff, 0xc0})
	binary.BigEndian.PutUint16(huge[i+5:], 60000)
	binary.BigEndian.PutUint16(huge[i+7:], 60000)
	for name, test := range map[string]struct {
		data []byte
		want error
	}{
		"empty": {nil, ErrUnsupported}, "text": {[]byte("<svg onload=alert(1)>"), ErrUnsupported},
		"gif": {[]byte("GIF89a\x01\x00\x01\x00"), ErrUnsupported}, "webp header": {[]byte("RIFF\x00\x00\x00\x00WEBP"), ErrInvalid},
		"huge": {huge, ErrTooLarge},
	} {
		if _, err := Process(test.data); !errors.Is(err, test.want) {
			t.Errorf("%s: got %v, want %v", name, err, test.want)
		}
	}
	// An upload that broke off is recognised, wherever that happened.
	for _, whole := range [][]byte{plain, pngImage} {
		for n := range whole {
			if _, err := Process(whole[:n]); err == nil {
				t.Fatalf("accepted %d of %d bytes", n, len(whole))
			}
		}
	}
}

func FuzzProcess(f *testing.F) {
	var b bytes.Buffer
	_ = png.Encode(&b, picture(9, 9))
	f.Add(b.Bytes())
	b = bytes.Buffer{}
	_ = jpeg.Encode(&b, picture(9, 9), nil)
	f.Add(slices.Concat(b.Bytes()[:2], segment(0xe1, exif(6)), b.Bytes()[2:]))
	webp, _ := base64.StdEncoding.DecodeString("UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA==")
	f.Add(webp)
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := Process(data)
		if err != nil {
			return
		}
		if again, err := Process(p.Data); err != nil || !bytes.Equal(again.Data, p.Data) {
			t.Errorf("processing the result again changed it (%v)", err)
		}
	})
}
