package board

import (
	"bytes"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image/png"
	"io"
	"strings"
	"unicode/utf8"
)

const (
	MaxPNGBytes    = 128 << 20
	MaxImageBytes  = 8 << 20
	MaxImagePixels = 16 << 20
	maxDimension   = 32768
	boardKeyword   = "mory.board"
)

// ErrNotBoard identifies a valid PNG without a board scene, or non-PNG input.
// A malformed PNG or corrupt scene returns a distinct error.
var ErrNotBoard = errors.New("board: PNG does not contain a board scene")
var pngSignature = []byte("\x89PNG\r\n\x1a\n")

type pngChunk struct {
	kind      string
	data, raw []byte
}

// scanPNG checks every CRC and validates the bounded raster stream without
// allocating pixels. IDAT bytes and unrelated metadata are never re-encoded.
func scanPNG(data []byte) ([]pngChunk, error) {
	if len(data) > MaxPNGBytes {
		return nil, fmt.Errorf("board: PNG exceeds 128 MiB limit")
	}
	if !bytes.HasPrefix(data, pngSignature) {
		return nil, ErrNotBoard
	}
	var chunks []pngChunk
	var idat []io.Reader
	seenHeader, seenData, endedData, seenPalette := false, false, false, false
	for offset := 8; offset < len(data); {
		// Bound per-chunk bookkeeping even for streams full of empty chunks.
		if len(chunks) >= 65536 {
			return nil, fmt.Errorf("board: too many PNG chunks")
		}
		if len(data)-offset < 12 {
			return nil, fmt.Errorf("board: truncated PNG chunk")
		}
		n := uint64(binary.BigEndian.Uint32(data[offset:]))
		if n > uint64(len(data)-offset-12) {
			return nil, fmt.Errorf("board: invalid PNG chunk size")
		}
		end := offset + 12 + int(n)
		raw := data[offset:end]
		kind := string(raw[4:8])
		payload := raw[8 : len(raw)-4]
		for _, v := range raw[4:8] {
			if !(v >= 'a' && v <= 'z' || v >= 'A' && v <= 'Z') {
				return nil, fmt.Errorf("board: invalid PNG chunk type")
			}
		}
		if raw[6] >= 'a' {
			return nil, fmt.Errorf("board: invalid PNG reserved bit")
		}
		if crc32.ChecksumIEEE(raw[4:len(raw)-4]) != binary.BigEndian.Uint32(raw[len(raw)-4:]) {
			return nil, fmt.Errorf("board: PNG CRC mismatch")
		}
		if !seenHeader && kind != "IHDR" {
			return nil, fmt.Errorf("board: PNG must begin with IHDR")
		}
		switch kind {
		case "IHDR":
			if seenHeader || len(payload) != 13 {
				return nil, fmt.Errorf("board: invalid PNG header")
			}
			seenHeader = true
		case "PLTE":
			if seenPalette || seenData || len(payload) == 0 || len(payload) > 768 || len(payload)%3 != 0 {
				return nil, fmt.Errorf("board: invalid PNG palette")
			}
			seenPalette = true
		case "IDAT":
			if endedData {
				return nil, fmt.Errorf("board: noncontiguous PNG image data")
			}
			seenData = true
			idat = append(idat, bytes.NewReader(payload))
		case "IEND":
			if len(payload) != 0 || !seenData || end != len(data) {
				return nil, fmt.Errorf("board: invalid PNG end")
			}
		default:
			if raw[4] >= 'A' && raw[4] <= 'Z' {
				return nil, fmt.Errorf("board: unsupported critical PNG chunk %s", kind)
			}
		}
		if seenData && kind != "IDAT" {
			endedData = true
		}
		chunks = append(chunks, pngChunk{kind, payload, raw})
		offset = end
	}
	if len(chunks) == 0 || chunks[len(chunks)-1].kind != "IEND" {
		return nil, fmt.Errorf("board: missing PNG end")
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("board: invalid PNG configuration: %w", err)
	}
	if cfg.Width > maxDimension || cfg.Height > maxDimension || int64(cfg.Width)*int64(cfg.Height) > MaxImagePixels {
		return nil, fmt.Errorf("board: PNG dimensions exceed limit")
	}
	if err := checkRaster(chunks[0].data, idat, cfg.Width, cfg.Height); err != nil {
		return nil, err
	}
	return chunks, nil
}

func checkRaster(header []byte, parts []io.Reader, w, h int) error {
	channels := map[byte]int{0: 1, 2: 3, 3: 1, 4: 2, 6: 4}[header[9]]
	bits := int(header[8]) * channels
	passes := [][4]int{{0, 0, 1, 1}}
	if header[12] == 1 {
		passes = [][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}}
	}
	z, err := zlib.NewReader(io.MultiReader(parts...))
	if err != nil {
		return fmt.Errorf("board: invalid PNG compressed data: %w", err)
	}
	defer z.Close()
	var filter [1]byte
	var total int64
	for _, p := range passes {
		pw, ph := (w-p[0]+p[2]-1)/p[2], (h-p[1]+p[3]-1)/p[3]
		if pw <= 0 || ph <= 0 {
			continue
		}
		row := int64((pw*bits + 7) / 8)
		total += (row + 1) * int64(ph)
		if total > MaxPNGBytes {
			return fmt.Errorf("board: inflated PNG exceeds size limit")
		}
		for y := 0; y < ph; y++ {
			if _, err := io.ReadFull(z, filter[:]); err != nil {
				return fmt.Errorf("board: truncated PNG raster: %w", err)
			}
			if filter[0] > 4 {
				return fmt.Errorf("board: invalid PNG filter")
			}
			if _, err := io.CopyN(io.Discard, z, row); err != nil {
				return fmt.Errorf("board: truncated PNG row: %w", err)
			}
		}
	}
	if n, err := z.Read(filter[:]); n != 0 || err != io.EOF {
		return fmt.Errorf("board: invalid PNG raster length or checksum")
	}
	return nil
}

func sceneChunk(c pngChunk) bool {
	return c.kind == "iTXt" && (bytes.HasPrefix(c.data, []byte(boardKeyword+"\x00")) || string(c.data) == boardKeyword)
}

func readSceneChunk(data []byte) (Scene, error) {
	// keyword, compression flag/method, language tag, translated keyword, text.
	i := bytes.IndexByte(data, 0)
	if i < 0 || len(data) < i+3 {
		return Scene{}, fmt.Errorf("board: malformed scene iTXt")
	}
	flag, method := data[i+1], data[i+2]
	if flag > 1 || method != 0 {
		return Scene{}, fmt.Errorf("board: unsupported iTXt compression")
	}
	rest := data[i+3:]
	for field := 0; field < 2; field++ {
		i = bytes.IndexByte(rest, 0)
		if i < 0 || !utf8.Valid(rest[:i]) {
			return Scene{}, fmt.Errorf("board: malformed iTXt language fields")
		}
		rest = rest[i+1:]
	}
	if flag == 1 {
		z, err := zlib.NewReader(bytes.NewReader(rest))
		if err != nil {
			return Scene{}, fmt.Errorf("board: invalid compressed scene: %w", err)
		}
		defer z.Close()
		rest, err = io.ReadAll(io.LimitReader(z, MaxSceneBytes+1))
		if err != nil {
			return Scene{}, fmt.Errorf("board: invalid compressed scene: %w", err)
		}
	}
	return Parse(rest)
}

func chunkBytes(kind string, data []byte) []byte {
	b := make([]byte, len(data)+12)
	binary.BigEndian.PutUint32(b, uint32(len(data)))
	copy(b[4:8], kind)
	copy(b[8:], data)
	binary.BigEndian.PutUint32(b[len(b)-4:], crc32.ChecksumIEEE(b[4:len(b)-4]))
	return b
}

// EncodePNG embeds one uncompressed UTF-8 iTXt scene before IEND, replacing
// existing scene chunks while retaining every other original chunk byte.
func EncodePNG(pngBytes []byte, scene Scene) ([]byte, error) {
	data, err := Marshal(scene)
	if err != nil {
		return nil, err
	}
	chunks, err := scanPNG(pngBytes)
	if err != nil {
		return nil, err
	}
	payload := append([]byte(boardKeyword+"\x00\x00\x00\x00\x00"), data...)
	metadata := chunkBytes("iTXt", payload)
	size := 8 + len(metadata)
	for _, c := range chunks {
		if !sceneChunk(c) {
			size += len(c.raw)
		}
	}
	if size > MaxPNGBytes {
		return nil, fmt.Errorf("board: encoded PNG exceeds size limit")
	}
	out := make([]byte, 0, size)
	out = append(out, pngSignature...)
	for _, c := range chunks {
		if sceneChunk(c) {
			continue
		}
		if c.kind == "IEND" {
			out = append(out, metadata...)
		}
		out = append(out, c.raw...)
	}
	return out, nil
}

// DecodePNG extracts a checked scene without allocating or rendering the bitmap.
func DecodePNG(data []byte) (Scene, error) {
	chunks, err := scanPNG(data)
	if err != nil {
		return Scene{}, err
	}
	var scene Scene
	found := false
	for _, c := range chunks {
		if !sceneChunk(c) {
			continue
		}
		if found {
			return Scene{}, fmt.Errorf("board: duplicate scene metadata")
		}
		scene, err = readSceneChunk(c.data)
		if err != nil {
			return Scene{}, err
		}
		found = true
	}
	if !found {
		return Scene{}, ErrNotBoard
	}
	return scene, nil
}

func imageData(uri string) ([]byte, error) {
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(uri, prefix) || len(uri) > len(prefix)+base64.StdEncoding.EncodedLen(MaxImageBytes) {
		return nil, fmt.Errorf("board: image must be a bounded PNG data URI")
	}
	s := strings.TrimPrefix(uri, prefix)
	if strings.ContainsAny(s, "\r\n") {
		return nil, fmt.Errorf("board: image base64 must not contain line breaks")
	}
	data, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil || len(data) > MaxImageBytes {
		return nil, fmt.Errorf("board: invalid image base64")
	}
	if _, err = scanPNG(data); err != nil {
		return nil, fmt.Errorf("board: invalid embedded PNG: %w", err)
	}
	return data, nil
}
