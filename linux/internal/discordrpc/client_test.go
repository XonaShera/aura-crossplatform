package discordrpc

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"testing"
	"time"
)

func TestFramesAndActivity(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer clientConn.Close()
	defer serverConn.Close()

	c := New("test-app")
	c.dial = func() (io.ReadWriteCloser, error) { return clientConn, nil }
	c.Start()
	defer c.Close()

	frames := make(chan frame, 8)
	go func() {
		for {
			op, payload, err := readFrame(serverConn)
			if err != nil {
				close(frames)
				return
			}
			frames <- frame{op, payload}
		}
	}()

	next := func() frame {
		t.Helper()
		select {
		case f, ok := <-frames:
			if !ok {
				t.Fatal("frame channel closed")
			}
			return f
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for frame")
			return frame{}
		}
	}

	c.SetActivity(Activity{
		Details:           "ультразвук",
		State:             "мистер модератор",
		LargeImage:        "https://example.test/cover.jpg",
		LargeImageText:    "mod",
		SmallImage:        "playing",
		SmallImageText:    "Playing",
		StartTimestampMS:  1700000000000,
		EndTimestampMS:    1700000080000,
		Type:              2,
		StatusDisplayType: 2,
	})

	hs := next()
	if hs.op != opHandshake {
		t.Fatalf("expected handshake op 0, got %d", hs.op)
	}
	var hsPayload struct {
		V        int    `json:"v"`
		ClientID string `json:"client_id"`
	}
	if err := json.Unmarshal(hs.payload, &hsPayload); err != nil {
		t.Fatal(err)
	}
	if hsPayload.V != 1 || hsPayload.ClientID != "test-app" {
		t.Fatalf("unexpected handshake: %+v", hsPayload)
	}

	f := next()
	if f.op != opFrame {
		t.Fatalf("expected frame op 1, got %d", f.op)
	}
	var cmd struct {
		Cmd  string `json:"cmd"`
		Args struct {
			Pid      int `json:"pid"`
			Activity struct {
				Type    int    `json:"type"`
				Details string `json:"details"`
				State   string `json:"state"`
				Assets  struct {
					LargeImage string `json:"large_image"`
					LargeText  string `json:"large_text"`
					SmallImage string `json:"small_image"`
					SmallText  string `json:"small_text"`
				} `json:"assets"`
				Timestamps struct {
					Start int64 `json:"start"`
					End   int64 `json:"end"`
				} `json:"timestamps"`
			} `json:"activity"`
		} `json:"args"`
	}
	if err := json.Unmarshal(f.payload, &cmd); err != nil {
		t.Fatal(err)
	}
	if cmd.Cmd != "SET_ACTIVITY" || cmd.Args.Pid == 0 {
		t.Fatalf("unexpected command: %+v", cmd)
	}
	a := cmd.Args.Activity
	if a.Type != 2 || a.Details != "ультразвук" || a.State != "мистер модератор" {
		t.Fatalf("unexpected activity: %+v", a)
	}
	if a.Assets.LargeImage != "https://example.test/cover.jpg" || a.Assets.LargeText != "mod" || a.Assets.SmallImage != "playing" {
		t.Fatalf("unexpected assets: %+v", a.Assets)
	}
	if a.Timestamps.Start != 1700000000000 || a.Timestamps.End != 1700000080000 {
		t.Fatalf("unexpected timestamps: %+v", a.Timestamps)
	}

	c.Clear()
	f = next()
	if f.op != opFrame {
		t.Fatalf("expected frame op 1 for clear, got %d", f.op)
	}
	var clearCmd struct {
		Cmd  string `json:"cmd"`
		Args struct {
			Activity *json.RawMessage `json:"activity"`
		} `json:"args"`
	}
	if err := json.Unmarshal(f.payload, &clearCmd); err != nil {
		t.Fatal(err)
	}
	if clearCmd.Cmd != "SET_ACTIVITY" || clearCmd.Args.Activity != nil {
		t.Fatalf("expected null activity clear, got %s", f.payload)
	}
}

func TestWriteFrameSingleWrite(t *testing.T) {
	var writes [][]byte
	cw := writerFunc(func(p []byte) (int, error) {
		writes = append(writes, append([]byte(nil), p...))
		return len(p), nil
	})
	if err := writeFrame(cw, opFrame, []byte(`{"cmd":"SET_ACTIVITY"}`)); err != nil {
		t.Fatal(err)
	}
	if len(writes) != 1 {
		t.Fatalf("writeFrame made %d writes, want 1", len(writes))
	}
	op, payload, err := readFrame(bytes.NewReader(writes[0]))
	if err != nil {
		t.Fatal(err)
	}
	if op != opFrame || string(payload) != `{"cmd":"SET_ACTIVITY"}` {
		t.Fatalf("round trip op=%d payload=%q", op, payload)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func TestTruncateRunes(t *testing.T) {
	long := ""
	for i := 0; i < 200; i++ {
		long += "я"
	}
	got := truncateRunes(long, 127)
	if len([]rune(got)) != 127 || []rune(got)[126] != '…' {
		t.Fatalf("unexpected truncation: %d runes", len([]rune(got)))
	}
}

type frame struct {
	op      uint32
	payload []byte
}
