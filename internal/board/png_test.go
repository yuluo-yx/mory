package board

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func testPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	img.Set(1, 1, color.NRGBA{255, 0, 0, 128})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
func assemble(chunks ...[]byte) []byte {
	out := append([]byte{}, pngSignature...)
	for _, c := range chunks {
		out = append(out, c...)
	}
	return out
}
func compress(data []byte) []byte {
	var b bytes.Buffer
	z := zlib.NewWriter(&b)
	_, _ = z.Write(data)
	_ = z.Close()
	return b.Bytes()
}
func addMetadata(t *testing.T, pngData, payload []byte) []byte {
	t.Helper()
	chunks, err := scanPNG(pngData)
	if err != nil {
		t.Fatal(err)
	}
	out := append([]byte{}, pngSignature...)
	for _, c := range chunks {
		if c.kind == "IEND" {
			out = append(out, chunkBytes("iTXt", payload)...)
		}
		out = append(out, c.raw...)
	}
	return out
}

func TestPNGSceneRoundTripAndPreservation(t *testing.T) {
	original := testPNG(t)
	_, err := DecodePNG(original)
	if !errors.Is(err, ErrNotBoard) {
		t.Fatal(err)
	}
	_, err = DecodePNG([]byte("not png"))
	if !errors.Is(err, ErrNotBoard) {
		t.Fatal(err)
	}
	original = addMetadata(t, original, []byte("Author\x00\x00\x00\x00\x00Example"))
	s := sceneOf(shape("rectangle"))
	data, err := EncodePNG(original, s)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodePNG(data)
	if err != nil {
		t.Fatal(err)
	}
	if !sameScene(s, got) {
		t.Fatal("embedded scene changed")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds() != image.Rect(0, 0, 3, 2) {
		t.Fatal("output is not a readable PNG", err)
	}
	chunks, err := scanPNG(data)
	if err != nil {
		t.Fatal(err)
	}
	restored := append([]byte{}, pngSignature...)
	count := 0
	for _, c := range chunks {
		if sceneChunk(c) {
			count++
			if !bytes.HasPrefix(c.data, []byte("mory.board\x00\x00\x00\x00\x00")) {
				t.Fatal("not uncompressed UTF-8 iTXt")
			}
			continue
		}
		restored = append(restored, c.raw...)
	}
	if count != 1 || !bytes.Equal(restored, original) {
		t.Fatal("original image or metadata changed")
	}
	s.Background = "red"
	replacement, err := EncodePNG(data, s)
	if err != nil {
		t.Fatal(err)
	}
	got, err = DecodePNG(replacement)
	if err != nil || got.Background != "red" {
		t.Fatal("replacement failed", err)
	}
	if len(replacement) > len(data)+20 {
		t.Fatal("metadata accumulated")
	}
	_, err = EncodePNG(original, Scene{})
	requireError(t, err)
	_, err = EncodePNG([]byte("bad"), s)
	requireError(t, err)
}

func TestPNGMetadataErrors(t *testing.T) {
	original := testPNG(t)
	scene, _ := Marshal(New())
	prefix := []byte("mory.board\x00\x00\x00\x00\x00")
	for name, payload := range map[string][]byte{
		"missing fields":          []byte("mory.board"),
		"short fields":            []byte("mory.board\x00\x00"),
		"compression flag":        []byte("mory.board\x00\x02\x00\x00\x00{}"),
		"compression method":      []byte("mory.board\x00\x00\x01\x00\x00{}"),
		"missing language end":    []byte("mory.board\x00\x00\x00en"),
		"missing translation end": []byte("mory.board\x00\x00\x00en\x00title"),
		"invalid language UTF8":   []byte("mory.board\x00\x00\x00\xff\x00\x00{}"),
		"bad JSON":                append(append([]byte{}, prefix...), []byte("{")...),
		"bad zlib":                []byte("mory.board\x00\x01\x00\x00\x00wrong"),
		"bad UTF8":                append(append([]byte{}, prefix...), 255),
	} {
		t.Run(name, func(t *testing.T) {
			_, err := DecodePNG(addMetadata(t, original, payload))
			requireError(t, err)
			if errors.Is(err, ErrNotBoard) {
				t.Fatal("corruption confused with missing metadata")
			}
		})
	}
	compressed := append([]byte("mory.board\x00\x01\x00en\x00Board\x00"), compress(scene)...)
	if _, err := DecodePNG(addMetadata(t, original, compressed)); err != nil {
		t.Fatal(err)
	}
	compressed[len(compressed)-1] ^= 1
	_, err := DecodePNG(addMetadata(t, original, compressed))
	requireError(t, err)
	bomb := append([]byte("mory.board\x00\x01\x00\x00\x00"), compress(bytes.Repeat([]byte(" "), MaxSceneBytes+1))...)
	_, err = DecodePNG(addMetadata(t, original, bomb))
	requireError(t, err)
	payload := append(prefix, scene...)
	duplicate := addMetadata(t, addMetadata(t, original, payload), payload)
	_, err = DecodePNG(duplicate)
	requireError(t, err)
}

func TestPNGStructuralErrors(t *testing.T) {
	original := testPNG(t)
	chunks, err := scanPNG(original)
	if err != nil {
		t.Fatal(err)
	}
	header := chunks[0].raw
	var idat []byte
	for _, c := range chunks {
		if c.kind == "IDAT" {
			idat = append(idat, c.data...)
		}
	}
	data := chunkBytes("IDAT", idat)
	end := chunkBytes("IEND", nil)
	badCRC := append([]byte{}, original...)
	badCRC[29] ^= 1
	badLength := append([]byte{}, original...)
	binary.BigEndian.PutUint32(badLength[8:], 0xffffffff)
	largeHeader := append([]byte{}, chunks[0].data...)
	binary.BigEndian.PutUint32(largeHeader, 100000)
	badConfig := append([]byte{}, chunks[0].data...)
	badConfig[8] = 3
	invalidRaster := chunkBytes("IDAT", compress([]byte{5, 0, 0, 0, 0}))
	for name, input := range map[string][]byte{
		"truncated chunk":  original[:len(original)-2],
		"length overflow":  badLength,
		"crc":              badCRC,
		"missing header":   assemble(data, end),
		"duplicate header": assemble(header, header, data, end),
		"short header":     assemble(chunkBytes("IHDR", []byte{1}), data, end),
		"unknown critical": assemble(header, chunkBytes("ABCD", nil), data, end),
		"bad type":         assemble(header, chunkBytes("a1CD", nil), data, end),
		"reserved bit":     assemble(header, chunkBytes("abcd", nil), data, end),
		"bad palette":      assemble(header, chunkBytes("PLTE", []byte{1}), data, end),
		"late palette":     assemble(header, data, chunkBytes("PLTE", []byte{0, 0, 0}), end),
		"split IDAT":       assemble(header, data, chunkBytes("tEXt", []byte("a\x00b")), data, end),
		"missing data":     assemble(header, end),
		"bad end":          assemble(header, data, chunkBytes("IEND", []byte{1})),
		"trailing bytes":   append(append([]byte{}, original...), 1),
		"missing end":      assemble(header, data),
		"signature only":   append([]byte{}, pngSignature...),
		"large dimensions": assemble(chunkBytes("IHDR", largeHeader), data, end),
		"invalid config":   assemble(chunkBytes("IHDR", badConfig), data, end),
		"invalid zlib":     assemble(header, chunkBytes("IDAT", []byte("bad")), end),
		"bad filter":       assemble(header, invalidRaster, end),
		"truncated raster": assemble(header, chunkBytes("IDAT", compress(nil)), end),
		"truncated row":    assemble(header, chunkBytes("IDAT", compress([]byte{0, 1})), end),
		"long raster":      assemble(header, chunkBytes("IDAT", compress(make([]byte, 100))), end),
	} {
		t.Run(name, func(t *testing.T) { _, err := DecodePNG(input); requireError(t, err) })
	}
	_, err = DecodePNG(make([]byte, MaxPNGBytes+1))
	requireError(t, err)
}

func TestPNGRasterLimitsAndAdam7(t *testing.T) {
	// A 1x1 Adam7 image contains only the first pass.
	header := make([]byte, 13)
	binary.BigEndian.PutUint32(header, 1)
	binary.BigEndian.PutUint32(header[4:], 1)
	header[8] = 8
	header[9] = 6
	header[12] = 1
	data := assemble(chunkBytes("IHDR", header), chunkBytes("IDAT", compress([]byte{0, 255, 0, 0, 255})), chunkBytes("IEND", nil))
	if _, err := EncodePNG(data, New()); err != nil {
		t.Fatal(err)
	}
	// Indexed PNG exercises palette handling and sub-byte scanline widths.
	img := image.NewPaletted(image.Rect(0, 0, 7, 3), color.Palette{color.Black, color.White})
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	if _, err := EncodePNG(b.Bytes(), New()); err != nil {
		t.Fatal(err)
	}
	// The maximum pixel count can still exceed the inflated-byte budget at 16 bits.
	binary.BigEndian.PutUint32(header, 4096)
	binary.BigEndian.PutUint32(header[4:], 4096)
	header[8] = 16
	header[12] = 0
	data = assemble(chunkBytes("IHDR", header), chunkBytes("IDAT", compress(nil)), chunkBytes("IEND", nil))
	_, err := DecodePNG(data)
	requireError(t, err)
}

func FuzzDecodePNG(f *testing.F) {
	f.Add([]byte("not a png"))
	f.Add(append([]byte{}, pngSignature...))
	f.Fuzz(func(t *testing.T, data []byte) { _, _ = DecodePNG(data) })
}
func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"version":1,"elements":[],"background":"#fff"}`))
	f.Add([]byte("null"))
	f.Fuzz(func(t *testing.T, data []byte) {
		s, err := Parse(data)
		if err == nil {
			if _, err := Marshal(s); err != nil {
				t.Fatalf("accepted scene cannot marshal: %v", err)
			}
		}
	})
}
