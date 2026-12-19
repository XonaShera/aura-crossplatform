// Package discordrpc implements the minimal Discord Rich Presence IPC client
// needed by Aura. It uses the local Discord IPC socket (Unix on Linux, named
// pipe on Windows) and has no external dependencies.
package discordrpc

import (
	"bufio"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"
	"unicode/utf8"
)

// DefaultApplicationID is Aura's own Discord application, so Discord shows
// "Listening to Aura". It can be overridden in config.json via
// "discord_client_id" with another Discord application id.
const DefaultApplicationID = "1583609873323524239"

const (
	opHandshake = 0
	opFrame     = 1

	maxFieldRunes = 127
)

// Activity is the subset of Discord Rich Presence fields Aura uses.
type Activity struct {
	Details           string
	State             string
	LargeImage        string
	LargeImageText    string
	SmallImage        string
	SmallImageText    string
	StartTimestampMS  int64
	EndTimestampMS    int64
	Type              int
	StatusDisplayType int
}

type rpcAssets struct {
	LargeImage string `json:"large_image,omitempty"`
	LargeText  string `json:"large_text,omitempty"`
	SmallImage string `json:"small_image,omitempty"`
	SmallText  string `json:"small_text,omitempty"`
}

type rpcTimestamps struct {
	Start int64 `json:"start,omitempty"`
	End   int64 `json:"end,omitempty"`
}

type rpcActivity struct {
	Type              int            `json:"type,omitempty"`
	StatusDisplayType int            `json:"status_display_type,omitempty"`
	Details           string         `json:"details,omitempty"`
	State             string         `json:"state,omitempty"`
	Assets            *rpcAssets     `json:"assets,omitempty"`
	Timestamps        *rpcTimestamps `json:"timestamps,omitempty"`
	Instance          bool           `json:"instance"`
}

type setActivityArgs struct {
	Pid      int          `json:"pid"`
	Activity *rpcActivity `json:"activity"`
}

type rpcCommand struct {
	Cmd   string `json:"cmd"`
	Args  any    `json:"args,omitempty"`
	Nonce string `json:"nonce,omitempty"`
}

type update struct {
	activity *Activity
	clear    bool
}

// Client maintains the Discord IPC connection on a background goroutine.
// SetActivity and Clear are non-blocking and coalesce rapid updates.
type Client struct {
	clientID string
	pid      int
	updates  chan update
	stop     chan struct{}
	done     chan struct{}
	once     sync.Once

	// dial is replaceable in tests.
	dial func() (io.ReadWriteCloser, error)
}

// New creates a client for the given Discord application id. Start must be
// called to begin connecting.
func New(clientID string) *Client {
	if clientID == "" {
		clientID = DefaultApplicationID
	}
	return &Client{
		clientID: clientID,
		pid:      os.Getpid(),
		updates:  make(chan update, 1),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
		dial:     dialDiscord,
	}
}

// Start launches the background IPC worker.
func (c *Client) Start() {
	go c.run()
}

// SetActivity publishes a new activity. It never blocks the caller.
func (c *Client) SetActivity(a Activity) {
	cp := a
	c.send(update{activity: &cp})
}

// Clear removes the current activity.
func (c *Client) Clear() {
	c.send(update{clear: true})
}

func (c *Client) send(u update) {
	select {
	case <-c.stop:
		return
	default:
	}
	// Keep only the newest pending update.
	select {
	case c.updates <- u:
		return
	default:
	}
	select {
	case <-c.updates:
	default:
	}
	select {
	case c.updates <- u:
	default:
	}
}

// Close stops the worker and closes the IPC connection.
func (c *Client) Close() {
	c.once.Do(func() {
		close(c.stop)
	})
	select {
	case <-c.done:
	case <-time.After(500 * time.Millisecond):
	}
}

func (c *Client) run() {
	defer close(c.done)

	var conn io.ReadWriteCloser
	var connClosed chan struct{}
	var connReady chan struct{}
	ready := false
	var latest *Activity
	hasActivity := false
	nonceSeq := 0

	closeConn := func() {
		if conn != nil {
			_ = conn.Close()
			conn = nil
			connClosed = nil
			connReady = nil
			ready = false
		}
	}
	defer closeConn()

	connect := func() bool {
		if conn != nil {
			return true
		}
		d := c.dial
		if d == nil {
			d = dialDiscord
		}
		cc, err := d()
		if err != nil {
			return false
		}
		if err := writeFrame(cc, opHandshake, handshakePayload(c.clientID)); err != nil {
			_ = cc.Close()
			return false
		}
		conn = cc
		closedCh := make(chan struct{})
		readyCh := make(chan struct{})
		connClosed = closedCh
		connReady = readyCh
		ready = false
		go func(rd io.ReadWriteCloser, closed chan struct{}, readyCh chan struct{}) {
			defer close(closed)
			// Read in large chunks. On Windows, Discord's named pipe can be in
			// message mode; a large buffer receives a whole frame message even
			// if the handle was not switched to byte read mode, while the
			// bufio.Reader still handles byte-stream pipes normally.
			br := bufio.NewReaderSize(rd, 64*1024)
			signaled := false
			for {
				op, _, err := readFrame(br)
				if err != nil {
					return
				}
				if !signaled && op == opFrame {
					signaled = true
					// The first frame after the handshake is Discord's READY
					// response. Wait for it before sending SET_ACTIVITY.
					close(readyCh)
				}
			}
		}(cc, closedCh, readyCh)
		return true
	}

	publish := func() {
		if conn == nil || !ready || !hasActivity {
			return
		}
		nonceSeq++
		nonce := fmt.Sprintf("aura-%d", nonceSeq)
		var payload []byte
		if latest == nil {
			payload = activityCommand(c.pid, nil, nonce)
		} else {
			payload = activityCommand(c.pid, latest, nonce)
		}
		if err := writeFrame(conn, opFrame, payload); err != nil {
			// Drop the broken connection; the reconnect ticker will try again
			// and republish the latest activity.
			closeConn()
		}
	}

	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-c.stop:
			return
		case u := <-c.updates:
			if u.clear {
				latest = nil
			} else if u.activity != nil {
				cp := *u.activity
				latest = &cp
			}
			hasActivity = true
			if conn == nil && !connect() {
				continue
			}
			if ready {
				publish()
			}
		case <-chanEventOrNil(connReady):
			if conn != nil && connReady != nil {
				connReady = nil
				ready = true
				if hasActivity {
					publish()
				}
			}
		case <-chanEventOrNil(connClosed):
			// The current connection's reader stopped (Discord closed it).
			closeConn()
		case <-ticker.C:
			if conn == nil {
				connect()
			}
		}
	}
}

// chanEventOrNil returns a channel that never fires when ch is nil. Keeping the
// select case valid avoids a busy loop.
func chanEventOrNil(ch chan struct{}) <-chan struct{} {
	if ch == nil {
		return nil
	}
	return ch
}

func handshakePayload(clientID string) []byte {
	payload, _ := json.Marshal(struct {
		V        int    `json:"v"`
		ClientID string `json:"client_id"`
	}{V: 1, ClientID: clientID})
	return payload
}

func activityCommand(pid int, a *Activity, nonce string) []byte {
	cmd := rpcCommand{
		Cmd:   "SET_ACTIVITY",
		Args:  setActivityArgs{Pid: pid, Activity: nil},
		Nonce: nonce,
	}
	if a != nil {
		act := &rpcActivity{
			Type:              a.Type,
			StatusDisplayType: a.StatusDisplayType,
			Details:           truncateRunes(a.Details, maxFieldRunes),
			State:             truncateRunes(a.State, maxFieldRunes),
			Instance:          false,
		}
		assets := &rpcAssets{
			LargeImage: a.LargeImage,
			LargeText:  truncateRunes(a.LargeImageText, maxFieldRunes),
			SmallImage: a.SmallImage,
			SmallText:  truncateRunes(a.SmallImageText, maxFieldRunes),
		}
		if assets.LargeImage != "" || assets.LargeText != "" || assets.SmallImage != "" || assets.SmallText != "" {
			act.Assets = assets
		}
		if a.StartTimestampMS > 0 {
			ts := &rpcTimestamps{Start: a.StartTimestampMS}
			if a.EndTimestampMS > 0 {
				ts.End = a.EndTimestampMS
			}
			act.Timestamps = ts
		}
		cmd.Args = setActivityArgs{Pid: pid, Activity: act}
	}
	payload, _ := json.Marshal(cmd)
	return payload
}

func truncateRunes(s string, limit int) string {
	if limit <= 0 || utf8.RuneCountInString(s) <= limit {
		return s
	}
	runes := []rune(s)
	return string(runes[:limit-1]) + "…"
}

func writeFrame(w io.Writer, op uint32, payload []byte) error {
	// Send header and payload as one Write: on Windows named pipes each write
	// may become a separate pipe message, so splitting the frame breaks
	// Discord's IPC framing there.
	buf := make([]byte, 8+len(payload))
	binary.LittleEndian.PutUint32(buf[0:4], op)
	binary.LittleEndian.PutUint32(buf[4:8], uint32(len(payload)))
	copy(buf[8:], payload)
	for len(buf) > 0 {
		n, err := w.Write(buf)
		if err != nil {
			return err
		}
		if n <= 0 {
			return io.ErrShortWrite
		}
		buf = buf[n:]
	}
	return nil
}

func readFrame(r io.Reader) (uint32, []byte, error) {
	var hdr [8]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	op := binary.LittleEndian.Uint32(hdr[0:4])
	n := binary.LittleEndian.Uint32(hdr[4:8])
	if n > 8<<20 {
		return 0, nil, errors.New("discordrpc: frame too large")
	}
	payload := make([]byte, n)
	if n > 0 {
		if _, err := io.ReadFull(r, payload); err != nil {
			return 0, nil, err
		}
	}
	return op, payload, nil
}

func dialDiscord() (io.ReadWriteCloser, error) {
	for _, path := range ipcPaths() {
		if runtime.GOOS == "windows" {
			if f, err := openDiscordPipe(path); err == nil {
				return f, nil
			}
			continue
		}
		conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
		if err == nil {
			return conn, nil
		}
	}
	return nil, errors.New("discordrpc: no Discord IPC endpoint found")
}

func ipcPaths() []string {
	if runtime.GOOS == "windows" {
		paths := make([]string, 0, 10)
		for i := 0; i < 10; i++ {
			paths = append(paths, fmt.Sprintf(`\\.\pipe\discord-ipc-%d`, i))
		}
		return paths
	}
	var bases []string
	seen := map[string]bool{}
	addBase := func(dir string) {
		if dir == "" || seen[dir] {
			return
		}
		seen[dir] = true
		bases = append(bases, dir)
	}
	if xdg := os.Getenv("XDG_RUNTIME_DIR"); xdg != "" {
		addBase(xdg)
		addBase(filepath.Join(xdg, "app", "com.discordapp.Discord"))
		addBase(filepath.Join(xdg, "app", "com.discordapp.DiscordCanary"))
		addBase(filepath.Join(xdg, "app", "com.discordapp.DiscordPTB"))
		addBase(filepath.Join(xdg, "snap.discord"))
		addBase(filepath.Join(xdg, "snap.discord-canary"))
		addBase(filepath.Join(xdg, ".flatpak", "com.discordapp.Discord", "xdg-run"))
		addBase(filepath.Join(xdg, ".flatpak", "com.discordapp.DiscordCanary", "xdg-run"))
	}
	if uid := os.Getuid(); uid >= 0 {
		addBase(fmt.Sprintf("/run/user/%d", uid))
	}
	addBase("/tmp")
	paths := make([]string, 0, len(bases)*10)
	for _, base := range bases {
		for i := 0; i < 10; i++ {
			paths = append(paths, filepath.Join(base, fmt.Sprintf("discord-ipc-%d", i)))
		}
	}
	return paths
}
