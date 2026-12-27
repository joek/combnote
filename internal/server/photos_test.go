package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joek/combnote/internal/api"
)

func testImage(t *testing.T, shade uint8) []byte {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 600, 300))
	for i := range img.Pix {
		img.Pix[i] = shade
	}
	img.SetGray(0, 0, color.Gray{Y: 255 - shade})
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// send sends a request with an image or an additional header and returns the response.
func (c *client) send(method, path string, data []byte, header ...string) (int, http.Header, []byte) {
	req, err := http.NewRequest(method, c.e.url+path, bytes.NewReader(data))
	if err != nil {
		c.e.t.Error(err)
		return 0, nil, nil
	}
	req.Header.Set("Origin", c.origin)
	if data != nil {
		req.Header.Set("Content-Type", "image/jpeg")
	}
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.e.t.Error(err)
		return 0, nil, nil
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		c.e.t.Error(err)
	}
	return res.StatusCode, res.Header, body
}

func (c *client) upload(path string, data []byte, status int, code string) api.Photo {
	c.e.t.Helper()
	got, _, body := c.send("PUT", path+"/content", data)
	var result struct {
		api.Photo
		Code string `json:"code"`
	}
	if err := json.Unmarshal(body, &result); err != nil || got != status || result.Code != code {
		c.e.t.Errorf("upload: got %d %s, want %d %s", got, body, status, code)
	}
	return result.Photo
}

func (c *client) photo(tenant, ownerType string, owner any) string {
	c.e.t.Helper()
	var p api.Photo
	c.expect(http.StatusCreated, "POST", tenant+"/photos", M{"ownerType": ownerType, "ownerId": owner}, &p)
	return tenant + "/photos/" + p.Id.String()
}

// files returns the names of all stored photo files.
func (e *testEnv) files() []string {
	e.t.Helper()
	var names []string
	err := filepath.WalkDir(e.blobs, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			names = append(names, filepath.Base(path))
		}
		return err
	})
	if err != nil {
		e.t.Error(err)
	}
	return names
}

func TestPhotoFields(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive := c.hive(tenant, "Z006", apiary, nil)
	c.checkFields(tenant, "/photos", "photos",
		M{"ownerType": "hive", "ownerId": hive.Id.String(), "takenAt": "2026-05-01T10:00:00Z", "caption": "Bees"},
		M{"ownerType": "apiary", "ownerId": apiary}, 1)

	other, otto := e.tenant("Other", "otto")
	for _, body := range []M{
		{"ownerType": "apiary", "ownerId": hive.Id}, {"ownerType": "hive", "ownerId": "00000000-0000-4000-8000-000000000000"},
		{"ownerType": "apiary", "ownerId": otto.apiary(other, "X")},
	} {
		if p := c.fails(http.StatusUnprocessableEntity, "invalid", "POST", tenant+"/photos", body); (*p.Errors)[0].Pointer != "/ownerId" {
			t.Errorf("got %+v", *p.Errors)
		}
	}
	c.photo(tenant, "apiary", apiary)
	for query, want := range map[string]int{"": 2, "?ownerType=hive": 1, "?ownerId=" + apiary: 1, "?ownerType=treatment": 0} {
		var page api.PhotoPage
		c.expect(http.StatusOK, "GET", tenant+"/photos"+query, nil, &page)
		if len(page.Items) != want {
			t.Errorf("%q: got %d photos, want %d", query, len(page.Items), want)
		}
	}
}

func TestPhotoContent(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	path := c.photo(tenant, "apiary", c.apiary(tenant, "Garden"))
	c.fails(http.StatusNotFound, "not_found", "GET", path+"/content", nil)
	cursor := c.changes(tenant, "").NextCursor

	img := testImage(t, 40)
	sum := sha256.Sum256(img)
	hash := hex.EncodeToString(sum[:])
	secret := []byte("\xff\xe1\x00\x0aLOCATION")
	p := c.upload(path, slices.Concat(img[:2], secret, img[2:]), http.StatusOK, "")
	if *p.State != api.Uploaded || *p.ContentType != "image/jpeg" || *p.Size != int64(len(img)) || *p.Sha256 != hash || p.Version != 1 {
		t.Errorf("unexpected photo: %+v", p)
	}
	if ch := c.changes(tenant, "?cursor="+cursor); len(ch.Photos) != 1 || *ch.Photos[0].State != api.Uploaded {
		t.Errorf("the upload was not synchronised: %+v", ch)
	}
	c.upload(path, img, http.StatusOK, "") // repeated
	c.upload(path, testImage(t, 90), http.StatusConflict, "image_exists")

	status, header, body := c.send("GET", path+"/content", nil)
	if status != http.StatusOK || !bytes.Equal(body, img) || header.Get("Content-Type") != "image/jpeg" || header.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("download: %d %v", status, header)
	}
	if status, _, body = c.send("GET", path+"/content", nil, "If-None-Match", header.Get("ETag")); status != http.StatusNotModified || len(body) != 0 {
		t.Errorf("got %d for an unchanged image", status)
	}
	status, small, body := c.send("GET", path+"/content?variant=thumbnail", nil)
	if thumb, err := jpeg.DecodeConfig(bytes.NewReader(body)); status != http.StatusOK || err != nil || thumb.Width != 480 || thumb.Height != 240 || small.Get("ETag") == header.Get("ETag") {
		t.Errorf("thumbnail: %d %v %+v %v", status, small, thumb, err)
	}

	// Changing the caption keeps the image.
	var changed api.Photo
	c.at("1").expect(http.StatusOK, "PUT", path, M{"ownerType": "apiary", "ownerId": p.OwnerId, "caption": "New"}, &changed)
	if *changed.State != api.Uploaded || changed.Version != 2 {
		t.Errorf("unexpected photo: %+v", changed)
	}

	viewer := e.member(tenant, c, "vera", api.Viewer)
	if status, _, _ := viewer.send("GET", path+"/content", nil); status != http.StatusOK {
		t.Errorf("viewer: got %d", status)
	}
	viewer.upload(path, img, http.StatusForbidden, "forbidden")
	other, otto := e.tenant("Other", "otto")
	foreign := strings.Replace(path, tenant, other, 1)
	otto.fails(http.StatusNotFound, "not_found", "GET", foreign+"/content", nil)
	otto.upload(foreign, img, http.StatusNotFound, "not_found")
	c.origin = "https://evil.example"
	c.upload(path, img, http.StatusForbidden, "wrong_origin")
}

func TestRejectedImages(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	path := c.photo(tenant, "apiary", c.apiary(tenant, "Garden"))
	img := testImage(t, 40)
	c.upload(path, []byte("<svg/>"), http.StatusUnsupportedMediaType, "unsupported_image")
	c.upload(path, img[:len(img)/2], http.StatusUnprocessableEntity, "invalid_image")
	c.upload(tenant+"/photos/00000000-0000-4000-8000-000000000000", make([]byte, maxImageSize+1), http.StatusNotFound, "not_found")
	c.upload(path, make([]byte, maxImageSize+1), http.StatusRequestEntityTooLarge, "too_large")
	if files := e.files(); len(files) != 0 {
		t.Errorf("files were stored: %v", files)
	}
	// Images may be larger than other requests.
	c.upload(path, append(img, make([]byte, 2*maxBodySize)...), http.StatusOK, "")
}

func TestConcurrentUploads(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	path := c.photo(tenant, "apiary", c.apiary(tenant, "Garden"))
	var wg sync.WaitGroup
	statuses := make([]int, 6)
	for i := range statuses {
		img := testImage(t, uint8(i*20))
		wg.Go(func() { statuses[i], _, _ = c.send("PUT", path+"/content", img) })
	}
	wg.Wait()
	slices.Sort(statuses)
	if statuses[0] != http.StatusOK || statuses[1] != http.StatusConflict {
		t.Errorf("got %v", statuses)
	}
	var p api.Photo
	c.expect(http.StatusOK, "GET", path, nil, &p)
	_, _, body := c.send("GET", path+"/content", nil)
	if sum := sha256.Sum256(body); *p.Sha256 != hex.EncodeToString(sum[:]) {
		t.Error("image and checksum do not match")
	}
}

func TestPhotoDeletion(t *testing.T) {
	e := newEnv(t)
	tenant, c := e.tenant("Bees", "olga")
	apiary := c.apiary(tenant, "Garden")
	hive := c.hive(tenant, "Z006", apiary, nil)
	inspection, other := c.inspect(tenant, hive, "2026-05-01", nil), c.inspect(tenant, hive, "2026-05-02", nil)
	treatment := c.treat(tenant, treatmentBody(hive, c.product(tenant, "Acid"), "single", 0, "2026-08-01"))
	img := testImage(t, 40)
	var paths []string
	for _, owner := range []struct {
		kind string
		id   any
	}{
		{"apiary", apiary}, {"hive", hive.Id}, {"inspection", inspection.Id}, {"inspection", other.Id},
		{"varroa_count", c.sample(tenant, hive, "2026-08-01", 3).Id}, {"treatment", treatment.Id},
	} {
		path := c.photo(tenant, owner.kind, owner.id)
		c.upload(path, img, http.StatusOK, "")
		paths = append(paths, path)
	}
	cursor := c.changes(tenant, "").NextCursor
	gone := func(want int) {
		t.Helper()
		ch := c.changes(tenant, "?cursor="+cursor)
		cursor = ch.NextCursor
		n := 0
		for _, d := range ch.Deleted {
			if d.Type == api.RecordTypePhoto {
				n++
			}
		}
		if n != want {
			t.Errorf("got %d deleted photos, want %d", n, want)
		}
	}
	c.at("1").expect(http.StatusNoContent, "DELETE", paths[2], nil, nil)
	gone(1)
	c.fails(http.StatusNotFound, "not_found", "GET", paths[2]+"/content", nil)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/treatments/"+treatment.Id.String(), nil, nil)
	gone(1)
	c.at("1").expect(http.StatusNoContent, "DELETE", tenant+"/hives/"+hive.Id.String(), nil, nil)
	gone(3) // of the hive, the other inspection and the count
	c.expect(http.StatusOK, "GET", paths[0], nil, nil)

	// The files stay until the grace period is over.
	clean := func(age time.Duration, want int) {
		t.Helper()
		e.app.now = func() time.Time { return time.Now().Add(age) }
		if err := e.app.deletePhotoFiles(t.Context()); err != nil {
			t.Error(err)
		}
		if files := e.files(); len(files) != want {
			t.Errorf("after %v: %d files, want %d", age, len(files), want)
		}
	}
	clean(photoGracePeriod-time.Hour, 12)
	clean(photoGracePeriod+time.Hour, 2)
	e.app.now = time.Now
	if status, _, _ := c.send("GET", paths[0]+"/content", nil); status != http.StatusOK {
		t.Errorf("the remaining photo: got %d", status)
	}
	if _, err := os.Stat(e.blobs); err != nil {
		t.Error(err)
	}
}
