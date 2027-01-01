package posting_test

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"
)

type object = map[string]any
type trial struct {
	*testing.T
	dir, recipe, place, owner string
	draft                     object
}

func setup(t *testing.T) *trial {
	x := &trial{t, t.TempDir(), "recipes/marketplace.json", "item", "true", object{"title": "Desk", "text": "Solid oak", "price": "$30", "link": "https://example.org/p/1", "photos": []string{"front.jpg", "side.png"}}}
	x.write("front.jpg", photo(true))
	x.write("side.png", photo(false))
	return x
}

func (x *trial) path(name string) string { return filepath.Join(x.dir, name) }
func (x *trial) write(name string, b []byte) {
	x.Helper()
	if err := os.WriteFile(x.path(name), b, 0600); err != nil {
		x.Fatal(err)
	}
}

func (x *trial) read(name string) string {
	x.Helper()
	b, e := os.ReadFile(x.path(name))
	if e != nil {
		x.Fatal(e)
	}
	return string(b)
}

func (x *trial) run(verb, reply string, ok bool, opts ...string) string {
	x.Helper()
	b, _ := json.Marshal(x.draft)
	x.write("draft.json", b)
	return x.invoke(verb, reply, ok, opts...)
}

func (x *trial) invoke(verb, reply string, ok bool, opts ...string) string {
	x.Helper()
	x.Setenv("POSTING_OWNER", x.owner)
	cmd := exec.Command("bashy", append([]string{"posting.bsh", verb, x.recipe, x.place, x.path("draft.json"), filepath.ToSlash(x.path("My page"))}, opts...)...)
	cmd.Stdin = strings.NewReader(reply + "\n")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if (err == nil) != ok {
		x.Fatalf("%s: %v %s %s", verb, err, out, stderr.String())
	}
	if !ok {
		return string(out) + stderr.String()
	}
	return string(out)
}

func (x *trial) page() string { return x.read("My page/sheet.html") }
func (x *trial) has(s string, parts ...string) {
	x.Helper()
	for _, p := range parts {
		if !strings.Contains(s, p) {
			x.Errorf("missing %q", p)
		}
	}
}

// A little-endian TIFF with orientation 6 and a GPS IFD pointing to latitude.
func photo(jpg bool) []byte {
	im := image.NewRGBA(image.Rect(0, 0, 40, 20))
	for y := 0; y < 20; y++ {
		for x := 0; x < 40; x++ {
			im.SetRGBA(x, y, color.RGBA{uint8(x / 20 * 255), uint8(y / 10 * 255), 0, 255})
		}
	}
	var raw, meta bytes.Buffer
	meta.WriteString("II")
	for _, v := range []any{uint16(42), uint32(8), uint16(2), uint16(274), uint16(3), uint32(1), uint32(6), uint16(34853), uint16(4), uint32(1), uint32(38), uint32(0), uint16(1), uint16(2), uint16(5), uint32(3), uint32(56), uint32(0), []uint32{12, 1, 34, 1, 56, 1}} {
		binary.Write(&meta, binary.LittleEndian, v)
	}
	meta.WriteString("GPS-private")
	if jpg {
		jpeg.Encode(&raw, im, nil)
		return bytes.Join([][]byte{{255, 216, 255, 225, 0, byte(meta.Len() + 8)}, []byte("Exif\x00\x00"), meta.Bytes(), raw.Bytes()[2:]}, nil)
	}
	png.Encode(&raw, im)
	chunk := append([]byte("eXIf"), meta.Bytes()...)
	return bytes.Join([][]byte{raw.Bytes()[:33], binary.BigEndian.AppendUint32(nil, uint32(meta.Len())), chunk, binary.BigEndian.AppendUint32(nil, crc32.ChecksumIEEE(chunk)), raw.Bytes()[33:]}, nil)
}

func TestPhotos(t *testing.T) {
	x := setup(t)
	x.run("sheet", "", true)
	for _, name := range []string{"photo-1.jpg", "photo-2.png"} {
		b := x.read("My page/" + name)
		for _, s := range []string{"Exif", "eXIf", "GPS-private", "II*"} {
			if strings.Contains(b, s) {
				t.Fatal("metadata retained")
			}
		}
		im, _, err := image.Decode(strings.NewReader(b))
		if err != nil || im.Bounds() != image.Rect(0, 0, 20, 40) {
			t.Fatal("orientation", err)
		}
		r, g, _, _ := im.At(3, 3).RGBA()
		if g < 50000 || r > 10000 {
			t.Fatal("wrong rotation")
		}
	}
	x.has(x.read("front.jpg"), "GPS-private")
}

func TestHTML(t *testing.T) {
	x := setup(t)
	x.draft["title"] = "Desk </script><img>"
	x.draft["text"] = "A & B"
	x.draft["price"] = "<30"
	out := x.run("sheet", "", true)
	x.has(strings.ToLower(out), "my page/sheet.html", "double-click")
	page := x.page()
	x.has(page, "Desk &lt;/script&gt;&lt;img&gt;", "A &amp; B", "&lt;30", "<ol>", "navigator.clipboard", "photo-1.jpg", "photo-2.png", "default-src 'none'")
	if strings.Count(page, ">Copy</button>") != 3 || strings.Count(page, "href=") != 1 || strings.Contains(page, "<script src") || strings.Contains(page, "front.jpg") || strings.Index(page, "photo-1.jpg") > strings.Index(page, "photo-2.png") {
		t.Fatal("unsafe or incomplete page")
	}
}

func decode(t *testing.T, s string) object {
	t.Helper()
	var obj object
	if err := json.Unmarshal([]byte(s), &obj); err != nil {
		t.Fatal(err, s)
	}
	return obj
}

func (x *trial) record() object { return decode(x.T, x.read("My page/approval.json")) }
func (x *trial) nextdoor()      { x.recipe = "recipes/nextdoor.json"; x.place = "event" }
func (x *trial) noRecord() {
	if _, err := os.Stat(x.path("My page/approval.json")); !os.IsNotExist(err) {
		x.Fatal("unexpected approval")
	}
}

func TestFirstTime(t *testing.T) {
	x := setup(t)
	result := decode(t, x.run("sheet", "", true, "--json"))
	path := strings.Replace(result["page"].(string), "$HOME/", filepath.ToSlash(os.Getenv("HOME"))+"/", 1)
	if path != filepath.ToSlash(x.path("My page/sheet.html")) || result["approved"] != false {
		t.Fatal(result)
	}
	page := x.page()
	x.has(page, "Facebook Marketplace", "Desk", "$30", "Solid oak", "photo-1.jpg", "photo-2.png", x.draft["link"].(string), "https://www.facebook.com/marketplace/", "Create", "home address", "phone", "not checked")
	if strings.Contains(page, "Post for me") {
		t.Fatal("automatic posting")
	}
	x.noRecord()
	x.run("approve", "APPROVE", true)
	rec := x.record()
	x.has(page, rec["text"].(string))
	if rec["photos"].([]any)[0] != "photo-1.jpg" {
		t.Fatal(rec)
	}
	info, err := os.Stat(x.path("My page/approval.json"))
	if err != nil || runtime.GOOS != "windows" && info.Mode().Perm()&0077 != 0 {
		t.Fatal("record permissions")
	}
	x.run("check", "", true)
}

func TestCancel(t *testing.T) {
	x := setup(t)
	x.nextdoor()
	out := x.run("sheet", "", true) + x.page() + x.run("approve", "", true)
	x.noRecord()
	x.has(out, "Solid oak")
	if strings.Contains(out, "?source=") {
		t.Fatal("early share")
	}
}

func TestShare(t *testing.T) {
	x := setup(t)
	x.nextdoor()
	x.draft["text"] = strings.Repeat("& café 🪑", 900)
	x.run("sheet", "", true)
	out := decode(t, x.run("approve", "APPROVE", true, "--json"))
	link := out["share_url"].(string)
	u, err := url.Parse(link)
	if err != nil || !strings.HasPrefix(link, "https://nextdoor.com/sharekit/?source=bashy&body=") || len(strings.Split(link, "&body=")[1]) > 3500 {
		t.Fatal(link)
	}
	body := u.Query().Get("body")
	if body != x.record()["text"] || !strings.HasSuffix(body, x.draft["link"].(string)) {
		t.Fatal("incorrect body")
	}
	x.has(x.page(), strings.ReplaceAll(body, "&", "&amp;"), "shortened")
}

func TestPrivate(t *testing.T) {
	x := setup(t)
	for _, s := range []string{"555-0100", "42 Sample Road", "x@example.org", "PayPal: demo", "ＰａｙＰａｌ"} {
		x.draft["text"] = s
		out := x.run("sheet", "APPROVE", false)
		x.noRecord()
		x.has(out, "Remove")
		if strings.Contains(out, s) {
			t.Fatal("leaked private data")
		}
	}
}

func TestRejectPrivateFieldsAndInvalidLinks(t *testing.T) {
	for k, v := range (object{"phone": "hidden", "photos": []string{"../photo.jpg"}, "link": "https://example.org/?key=hidden", "text": "See https://example.org/pay?secret=hidden", "title": "Call 555.0100", "price": "123 Example Parkway"}) {
		x := setup(t)
		x.draft[k] = v
		x.run("sheet", "", false)
	}
}

func (x *trial) form(changes object) {
	r := decode(x.T, x.readRecipe())
	f := r["places"].(object)["item"].(object)
	for k, v := range changes {
		f[k] = v
	}
	r["site"] = "Notice board"
	r["places"] = object{"job": f}
	b, _ := json.Marshal(r)
	x.write("site.json", b)
	x.recipe = x.path("site.json")
	x.place = "job"
}

func (x *trial) readRecipe() string {
	b, err := os.ReadFile("recipes/nextdoor.json")
	if err != nil {
		x.Fatal(err)
	}
	return string(b)
}

func TestPlainLimit(t *testing.T) {
	x := setup(t)
	link := x.draft["link"].(string)
	x.form(object{"limit": len(link) + 5})
	x.run("sheet", "", true)
	x.has(x.page(), "Sol\n\n"+link)
	y := setup(t)
	y.form(object{"limit": 1})
	y.run("sheet", "", false)
}

func TestOwner(t *testing.T) {
	x := setup(t)
	for _, role := range []string{"", "false", "helper", "buyer", "stranger"} {
		x.owner = role
		x.has(x.run("sheet", "", false), "owner")
	}
	x.owner = "true"
	x.run("sheet", "", true)
	x.owner = "false"
	x.run("approve", "APPROVE", false)
	x.noRecord()
}

func TestBindingAndSaveFailure(t *testing.T) {
	x := setup(t)
	x.nextdoor()
	x.place = "item"
	x.run("sheet", "", true)
	x.run("approve", "APPROVE", true)
	x.run("check", "", true)
	for k, v := range (object{"text": "Oak", "price": "$31", "title": "Chair", "photos": []string{"side.png"}, "link": "https://example.org/p/2"}) {
		old := x.draft[k]
		x.draft[k] = v
		x.run("check", "", false)
		x.draft[k] = old
	}
	x.place = "event"
	x.run("check", "", false)
	x.place = "item"
	x.has(x.run("approve", "APPROVE", false), "new folder")
	x.run("check", "", true)
	x.write("My page/photo-1.jpg", photo(true))
	x.run("check", "", false)
}

func TestFormOnly(t *testing.T) {
	x := setup(t)
	x.form(object{"name": "Jobs", "page": "https://example.org/jobs"})
	x.draft = object{"title": "Help needed", "text": "Weekend shift", "link": "https://example.org/job"}
	x.run("sheet", "", true)
	x.has(x.page(), "Jobs", "Weekend shift", "<span>example.org</span>")
	for k, v := range (object{"browser": "click", "token": "secret", "page": "javascript:void(0)", "share": "unofficial", "source": ""}) {
		y := setup(t)
		y.form(object{k: v})
		y.run("sheet", "", false)
	}
}

func TestBadPhoto(t *testing.T) {
	for _, name := range []string{"missing.png", "bad.jpg", "other.webp"} {
		x := setup(t)
		x.draft["photos"] = []string{name}
		x.write("bad.jpg", []byte("broken"))
		x.has(x.run("sheet", "", false), "JPEG or PNG")
	}
}

func TestChangedPreviewCannotBeApproved(t *testing.T) {
	x := setup(t)
	x.run("sheet", "", true)
	original := x.page()
	x.draft["text"] = "A different description"
	x.run("approve", "APPROVE", false)
	x.noRecord()
	x.draft["text"] = "Solid oak"
	x.write("My page/sheet.html", []byte(strings.Replace(original, "Solid oak", "Oak veneer", 1)))
	x.run("approve", "APPROVE", false)
	x.noRecord()
	x.write("My page/sheet.html", []byte(original))
	var replacement bytes.Buffer
	jpeg.Encode(&replacement, image.NewGray(image.Rect(0, 0, 10, 10)), nil)
	x.write("front.jpg", replacement.Bytes())
	x.run("approve", "APPROVE", false)
	x.noRecord()
}

func TestNormalDraft(t *testing.T) {
	for _, tc := range []struct{ field, value string }{
		{"photo", "IMG_20261227_101500.jpg"},
		{"photo", "photo (1).jpg"},
		{"text", "Available 2026-12-27"},
		{"text", "Available 12/27/2026"},
		{"title", "Oak\tdesk"},
		{"title", "Family 👨‍👩‍👧‍👦"},
		{"link", "https://example.org/p/12345678"},
		{"link", "https://example.org?id=12345678&item=desk"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			x := setup(t)
			if tc.field == "photo" {
				x.write(tc.value, photo(true))
				x.draft["photos"] = []string{tc.value}
			} else {
				x.draft[tc.field] = tc.value
			}
			x.run("sheet", "", true)
			if tc.field == "photo" {
				x.has(x.page(), "photo-1.jpg")
				if strings.Contains(x.page(), tc.value) {
					t.Error("source name on page")
				}
			} else {
				x.has(x.page(), strings.ReplaceAll(tc.value, "&", "&amp;"))
			}
		})
	}
}

func (x *trial) refusal(words ...string) {
	x.Helper()
	x.checkError(x.run("sheet", "", false), words...)
}

func (x *trial) checkError(output string, words ...string) {
	x.Helper()
	msg := strings.TrimSpace(output)
	x.has(strings.ToLower(msg), words...)
	if strings.Contains(msg, "\n") || strings.Count(msg, ".") != 1 {
		x.Errorf("expected one plain sentence, got %q", msg)
	}
}

func TestFieldErrors(t *testing.T) {
	for _, tc := range []struct{ field, value, reason string }{
		{"text", "Call 555-0100", "phone"},
		{"text", "55512345", "phone"},
		{"text", "555-12\u200d3-4567", "phone"},
		{"text", "(555) 123-4567", "phone"},
		{"text", "555*123*4567", "phone"},
		{"text", "2026-12-27 or 5551234567", "phone"},
		{"title", "+1 555 123 4567", "phone"},
		{"price", "555.0100", "phone"},
		{"text", "12B Oak Street", "address"},
		{"text", "Lindenstrasse 12, 10115 Berlin", "address"},
		{"title", "x@example.org", "email"},
		{"text", "PayPal", "payment"},
		{"link", "http://example.org", "https"},
		{"link", "https://example.org/x@example.org", "email"},
		{"link", "https://example.org/?who=x%40example.org", "email"},
		{"link", "https://example.org/555-0100", "phone"},
		{"link", "https://example.org/?ref=5551234567", "phone"},
		{"place", "missing", "place"},
		{"photo", "missing.png", "jpeg"},
	} {
		t.Run(tc.value, func(t *testing.T) {
			x := setup(t)
			switch tc.field {
			case "place":
				x.place = tc.value
			case "photo":
				x.draft["photos"] = []string{tc.value}
			default:
				x.draft[tc.field] = tc.value
			}
			x.refusal(tc.field, tc.reason)
		})
	}
}

func TestWindowsDraft(t *testing.T) {
	for _, encoding := range []string{"utf8", "utf16le", "utf16be", "utf16le-unmarked", "utf16be-unmarked"} {
		t.Run(encoding, func(t *testing.T) {
			x := setup(t)
			x.draft["text"] = "Desk\t🪑\r\nOak"
			b, _ := json.MarshalIndent(x.draft, "", "\t")
			s := "\ufeff" + strings.ReplaceAll(string(b), "\n", "\r\n")
			if strings.HasSuffix(encoding, "-unmarked") {
				s = strings.TrimPrefix(s, "\ufeff")
			}
			b = []byte(s)
			if encoding != "utf8" {
				var order binary.AppendByteOrder = binary.LittleEndian
				if strings.HasPrefix(encoding, "utf16be") {
					order = binary.BigEndian
				}
				b = nil
				for _, v := range utf16.Encode([]rune(s)) {
					b = order.AppendUint16(b, v)
				}
			}
			x.write("draft.json", b)
			x.invoke("sheet", "", true)
			x.has(x.page(), "Desk\t🪑\nOak")
		})
	}
}

func TestBundledRecipeFromElsewhere(t *testing.T) {
	x := setup(t)
	script, err := filepath.Abs("posting.bsh")
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(x.dir)
	t.Setenv("POSTING_OWNER", "true")
	b, _ := json.Marshal(x.draft)
	x.write("draft.json", b)
	out, err := exec.Command("bashy", script, "sheet", x.recipe, x.place, "draft.json", "My page").CombinedOutput()
	if err != nil {
		t.Fatal(err, string(out))
	}
	x.has(x.page(), "</a> <span>www.facebook.com</span>")

	noLinkDraft, _ := json.Marshal(object{"title": "Go storefront badge", "price": "USD 15-25", "text": "Add a visible SOLD mark and unit test."})
	x.write("job-draft.json", noLinkDraft)
	for _, tc := range []struct{ recipe, host, outDir string }{
		{"recipes/upwork.json", "www.upwork.com", "Upwork page"},
		{"recipes/contra.json", "contra.com", "Contra page"},
		{"recipes/fiverr.json", "www.fiverr.com", "Fiverr page"},
		{"recipes/marketplace.json", "www.facebook.com", "Linkless item"},
	} {
		place := "job"
		if tc.recipe == "recipes/marketplace.json" {
			place = "item"
		}
		out, err := exec.Command("bashy", script, "sheet", tc.recipe, place, "job-draft.json", tc.outDir).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v %s", tc.recipe, err, out)
		}
		x.has(x.read(tc.outDir+"/sheet.html"), "<span>"+tc.host+"</span>", "Go storefront badge")
	}

	emptyLinkDraft, _ := json.Marshal(object{"title": "Desk", "text": "Solid oak", "link": ""})
	x.write("bad-link.json", emptyLinkDraft)
	if out, err := exec.Command("bashy", script, "sheet", "recipes/marketplace.json", "item", "bad-link.json", "Bad link").CombinedOutput(); err == nil || !strings.Contains(strings.ToLower(string(out)), "https") {
		t.Fatalf("expected invalid empty link refusal, got err=%v out=%s", err, out)
	}
}

func TestFolderError(t *testing.T) {
	x := setup(t)
	x.run("sheet", "", true)
	x.refusal("folder")
}

func TestMalformedFiles(t *testing.T) {
	x := setup(t)
	x.write("draft.json", []byte(`{"title":`))
	x.checkError(x.invoke("sheet", "", false), "draft")
	x.write("site.json", []byte("{"))
	x.recipe = x.path("site.json")
	x.refusal("site")
}

func TestTransparentPNG(t *testing.T) {
	x := setup(t)
	im := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	im.SetNRGBA(0, 0, color.NRGBA{210, 45, 22, 0})
	im.SetNRGBA(1, 0, color.NRGBA{120, 50, 60, 128})
	var b bytes.Buffer
	if err := png.Encode(&b, im); err != nil {
		t.Fatal(err)
	}
	x.write("side.png", b.Bytes())
	x.run("sheet", "", true)
	copyImage, err := png.Decode(strings.NewReader(x.read("My page/photo-2.png")))
	if err != nil {
		t.Fatal(err)
	}
	if copyImage.At(0, 0) != (color.NRGBA{}) || copyImage.At(1, 0) != im.At(1, 0) {
		t.Fatal("unexpected PNG colors", copyImage.At(0, 0), copyImage.At(1, 0))
	}
}
