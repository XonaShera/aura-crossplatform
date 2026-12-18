package audio

import "testing"

func TestEstimateMP3DurationXing(t *testing.T) {
	head := make([]byte, 64)
	// MPEG1 Layer III, 128 kbps, 44100 Hz, stereo, no padding.
	copy(head, []byte{0xFF, 0xFB, 0x90, 0x00})
	xing := 4 + 32
	copy(head[xing:], []byte("Xing"))
	head[xing+4] = 0
	head[xing+5] = 0
	head[xing+6] = 0
	head[xing+7] = 1 // frames field present
	// 1000 frames big endian
	head[xing+8] = 0
	head[xing+9] = 0
	head[xing+10] = 0x03
	head[xing+11] = 0xE8

	got := estimateMP3DurationMS(head, 0)
	want := int64(1000 * 1152 * 1000 / 44100)
	if got != want {
		t.Fatalf("duration = %d, want %d", got, want)
	}
}

func TestEstimateMP3DurationCBRWithID3(t *testing.T) {
	// ID3v2 header with 10-byte tag payload, then frame sync.
	head := make([]byte, 24)
	copy(head, []byte("ID3"))
	head[3] = 4
	head[6] = 0
	head[7] = 0
	head[8] = 0
	head[9] = 10
	copy(head[20:], []byte{0xFF, 0xFB, 0x90, 0x00})

	// 128000 bytes at 128 kbps = 8 seconds.
	got := estimateMP3DurationMS(head, 128000+20)
	// audioBytes = contentLength - frameOffset = 128000.
	if got != 8000 {
		t.Fatalf("duration = %d, want 8000", got)
	}
	if estimateMP3DurationMS(make([]byte, 16), -1) != -1 {
		t.Fatal("expected -1 without frame or length")
	}
}

func TestApplyGain(t *testing.T) {
	pcm := []byte{
		0x00, 0x80, // -32768
		0x00, 0x40, // 16384
		0xE8, 0x03, // 1000
	}
	applyGain(pcm, 0.5)
	got := []int16{
		int16(uint16(pcm[0]) | uint16(pcm[1])<<8),
		int16(uint16(pcm[2]) | uint16(pcm[3])<<8),
		int16(uint16(pcm[4]) | uint16(pcm[5])<<8),
	}
	want := []int16{-16384, 8192, 500}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("sample %d = %d, want %d", i, got[i], want[i])
		}
	}

	applyGain(pcm, 0)
	for _, b := range pcm {
		if b != 0 {
			t.Fatalf("gain 0 did not silence buffer: %v", pcm)
		}
	}

	orig := []byte{1, 2, 3, 4}
	applyGain(orig, 1)
	if orig[0] != 1 || orig[1] != 2 || orig[2] != 3 || orig[3] != 4 {
		t.Fatalf("gain 1 modified buffer: %v", orig)
	}
}

func TestSanitizeHeaders(t *testing.T) {
	in := map[string]string{
		"X-Test":        "ok",
		"Bad\r\nInject": "no",
		"Empty":         "",
		"Value":         "bad\r\nvalue",
	}
	out := sanitizeHeaders(in)
	if len(out) != 1 || out["X-Test"] != "ok" {
		t.Fatalf("sanitizeHeaders = %#v", out)
	}
}
