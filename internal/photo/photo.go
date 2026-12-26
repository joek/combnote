// Package photo checks uploaded images, removes embedded data such as the location,
// and creates thumbnails.
package photo

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	maxPixels        = 50_000_000 // decoding takes several bytes per pixel
	thumbnailSize    = 480        // longer side in pixels
	thumbnailQuality = 80
	// ThumbnailType is the content type of all thumbnails.
	ThumbnailType = "image/jpeg"
)

var (
	ErrUnsupported = errors.New("not a JPEG, PNG or WebP image")
	ErrInvalid     = errors.New("the image is damaged")
	ErrTooLarge    = errors.New("the image has too many pixels")
)

type Photo struct {
	ContentType string
	Data        []byte // the image without embedded data; the picture itself is not changed
	Thumbnail   []byte
}

// Process checks an uploaded image. Processing its result again changes nothing.
func Process(data []byte) (Photo, error) {
	var strip func([]byte) ([]byte, error)
	var p Photo
	switch {
	case bytes.HasPrefix(data, []byte("\xff\xd8\xff")):
		p.ContentType, strip = "image/jpeg", stripJPEG
	case bytes.HasPrefix(data, []byte(pngHeader)):
		p.ContentType, strip = "image/png", stripPNG
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		p.ContentType, strip = "image/webp", stripWebP
	default:
		return Photo{}, ErrUnsupported
	}
	var err error
	if p.Data, err = strip(data); err != nil {
		return Photo{}, err
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(p.Data))
	if err != nil || config.Width <= 0 || config.Height <= 0 {
		return Photo{}, ErrInvalid
	}
	if int64(config.Width)*int64(config.Height) > maxPixels {
		return Photo{}, ErrTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(p.Data))
	if err != nil {
		return Photo{}, ErrInvalid
	}
	turned := 1
	if p.ContentType == "image/jpeg" {
		turned = orientationOf(p.Data)
	}
	p.Thumbnail, err = thumbnail(img, turned)
	return p, err
}

// thumbnail scales the image down and turns it upright.
func thumbnail(img image.Image, orientation int) ([]byte, error) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if longer := max(w, h); longer > thumbnailSize {
		w, h = max(1, w*thumbnailSize/longer), max(1, h*thumbnailSize/longer)
	}
	small := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(small, small.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src) // JPEG has no transparency
	draw.CatmullRom.Scale(small, small.Bounds(), img, img.Bounds(), draw.Over, nil)

	upright := small
	if orientation > 1 {
		if orientation >= 5 {
			upright = image.NewRGBA(image.Rect(0, 0, h, w))
		} else {
			upright = image.NewRGBA(small.Bounds())
		}
		for y := range h {
			for x := range w {
				// The eight orientations as defined by Exif.
				tx, ty := x, y
				switch orientation {
				case 2:
					tx = w - 1 - x
				case 3:
					tx, ty = w-1-x, h-1-y
				case 4:
					ty = h - 1 - y
				case 5:
					tx, ty = y, x
				case 6:
					tx, ty = h-1-y, x
				case 7:
					tx, ty = h-1-y, w-1-x
				case 8:
					tx, ty = y, w-1-x
				}
				upright.SetRGBA(tx, ty, small.RGBAAt(x, y))
			}
		}
	}
	var out bytes.Buffer
	err := jpeg.Encode(&out, upright, &jpeg.Options{Quality: thumbnailQuality})
	return out.Bytes(), err
}
