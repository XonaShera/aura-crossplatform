package gioapp

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/draw"

	"golang.org/x/image/webp"
)

type webpChunk struct {
	id      string
	payload []byte
}

func uint24LE(b []byte) int {
	return int(b[0]) | int(b[1])<<8 | int(b[2])<<16
}

func writeRIFFChunk(dst *bytes.Buffer, id string, payload []byte) {
	dst.WriteString(id)
	var size [4]byte
	binary.LittleEndian.PutUint32(size[:], uint32(len(payload)))
	dst.Write(size[:])
	dst.Write(payload)
	if len(payload)%2 == 1 {
		dst.WriteByte(0)
	}
}

// decodeAnimatedWebPFirstFrame extracts the first ANMF frame from an animated
// WebP (Navidrome serves uploaded GIF playlist covers as animated WebP) and
// wraps it as a standalone still WebP image, which x/image/webp can decode.
func decodeAnimatedWebPFirstFrame(data []byte) (image.Image, error) {
	if len(data) < 12 || string(data[0:4]) != "RIFF" || string(data[8:12]) != "WEBP" {
		return nil, errors.New("webp: not a RIFF WebP")
	}
	canvasW, canvasH := 0, 0
	pos := 12
	for pos+8 <= len(data) {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if size < 0 || pos+8+size > len(data) {
			return nil, errors.New("webp: truncated chunk")
		}
		payload := data[pos+8 : pos+8+size]
		switch id {
		case "VP8X":
			if len(payload) >= 10 {
				canvasW = uint24LE(payload[4:7]) + 1
				canvasH = uint24LE(payload[7:10]) + 1
			}
		case "ANMF":
			if len(payload) < 16 {
				return nil, errors.New("webp: truncated animation frame")
			}
			offX := uint24LE(payload[0:3]) * 2
			offY := uint24LE(payload[3:6]) * 2
			frameW := uint24LE(payload[6:9]) + 1
			frameH := uint24LE(payload[9:12]) + 1
			var chunks []webpChunk
			hasAlpha := false
			p := 16
			for p+8 <= len(payload) {
				subID := string(payload[p : p+4])
				subSize := int(binary.LittleEndian.Uint32(payload[p+4 : p+8]))
				if subSize < 0 || p+8+subSize > len(payload) {
					break
				}
				sub := payload[p+8 : p+8+subSize]
				if subID == "ALPH" || subID == "VP8 " || subID == "VP8L" {
					if subID == "ALPH" {
						hasAlpha = true
					}
					chunks = append(chunks, webpChunk{id: subID, payload: sub})
				}
				p += 8 + subSize + (subSize & 1)
			}
			if len(chunks) == 0 {
				return nil, errors.New("webp: animation frame has no image data")
			}
			var body bytes.Buffer
			if hasAlpha {
				var vp8x [10]byte
				vp8x[0] = 0x10 // alpha present
				w := frameW - 1
				h := frameH - 1
				vp8x[4] = byte(w)
				vp8x[5] = byte(w >> 8)
				vp8x[6] = byte(w >> 16)
				vp8x[7] = byte(h)
				vp8x[8] = byte(h >> 8)
				vp8x[9] = byte(h >> 16)
				writeRIFFChunk(&body, "VP8X", vp8x[:])
			}
			for _, chunk := range chunks {
				writeRIFFChunk(&body, chunk.id, chunk.payload)
			}
			static := make([]byte, 0, 12+body.Len())
			static = append(static, "RIFF"...)
			var riffSize [4]byte
			binary.LittleEndian.PutUint32(riffSize[:], uint32(4+body.Len()))
			static = append(static, riffSize[:]...)
			static = append(static, "WEBP"...)
			static = append(static, body.Bytes()...)

			frame, err := webp.Decode(bytes.NewReader(static))
			if err != nil {
				return nil, err
			}
			if canvasW <= 0 || canvasH <= 0 {
				return frame, nil
			}
			if offX == 0 && offY == 0 && frameW == canvasW && frameH == canvasH {
				return frame, nil
			}
			canvas := image.NewRGBA(image.Rect(0, 0, canvasW, canvasH))
			draw.Draw(canvas, image.Rect(offX, offY, offX+frameW, offY+frameH), frame, frame.Bounds().Min, draw.Over)
			return canvas, nil
		}
		pos += 8 + size + (size & 1)
	}
	return nil, errors.New("webp: no animation frame found")
}
