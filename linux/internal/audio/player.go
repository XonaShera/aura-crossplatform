//go:build linux && !aura_static

package audio

/*
#cgo pkg-config: gstreamer-1.0

#include <gst/gst.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	GstElement *playbin;
	GstElement *sink_bin;
	GstElement *pitch;
	GstElement *eq;
	gchar *headers;
	double rate;
} AuraPlayer;

static void aura_drop_element(GstElement *element) {
	if (!element) {
		return;
	}
	if (g_object_is_floating(element)) {
		g_object_ref_sink(element);
	}
	g_object_unref(element);
}

// aura_make_audio_sink creates the actual output sink. playbin's internal
// decodebin3 buffers decoded audio in a 2 s multiqueue *upstream* of
// playbin's audio-filter; putting the pitch/EQ filter chain inside our own
// audio-sink bin places the filters after that queue so live changes are
// audible on the next buffer instead of ~2 seconds later.
static GstElement *aura_make_audio_sink(int fake_audio) {
	if (fake_audio) {
		return gst_element_factory_make("fakesink", "aura-audio-output");
	}
	static const char *names[] = {
		"autoaudiosink", "pipewiresink", "pulsesink", "alsasink", NULL
	};
	for (int i = 0; names[i]; i++) {
		GstElement *sink = gst_element_factory_make(names[i], "aura-audio-output");
		if (sink) {
			return sink;
		}
	}
	return NULL;
}

static void aura_free_headers(gpointer data, GClosure *closure) {
	(void)closure;
	g_free(data);
}

static void aura_source_setup(GstElement *playbin, GstElement *source, gpointer user_data) {
	(void)playbin;
	const char *raw = (const char *)user_data;
	if (!raw || !*raw) {
		return;
	}
	if (!g_str_has_prefix(G_OBJECT_TYPE_NAME(source), "GstSoupHTTPSrc")) {
		return;
	}
	g_object_set(G_OBJECT(source),
		"retries", (gint)-1,
		"timeout", (guint)8,
		"retry-backoff-factor", (gdouble)0.5,
		"retry-backoff-max", (gdouble)2.0,
		NULL);
	GstStructure *extra = gst_structure_new_empty("extra-headers");
	char *copy = g_strdup(raw);
	char *line = copy;
	while (line && *line) {
		char *next = strchr(line, '\n');
		if (next) {
			*next = '\0';
			next++;
		}
		char *colon = strchr(line, ':');
		if (colon) {
			*colon = '\0';
			char *key = g_strstrip(line);
			char *value = g_strstrip(colon + 1);
			if (*key && *value) {
				gst_structure_set(extra, key, G_TYPE_STRING, value, NULL);
			}
		}
		line = next;
	}
	g_free(copy);
	g_object_set(G_OBJECT(source), "extra-headers", extra, NULL);
	gst_structure_free(extra);
}

static void aura_gst_init(void) {
	static gboolean done = FALSE;
	if (!done) {
		gst_init(NULL, NULL);
		done = TRUE;
	}
}

void *aura_player_new(const char *uri, const char *headers, double volume, int fake_audio) {
	aura_gst_init();
	GstElement *playbin = gst_element_factory_make("playbin3", "aura-playbin");
	if (!playbin) {
		return NULL;
	}
	AuraPlayer *p = g_new0(AuraPlayer, 1);
	p->playbin = playbin;
	p->headers = g_strdup(headers ? headers : "");
	p->rate = 1.0;
	g_signal_connect_data(playbin, "source-setup", G_CALLBACK(aura_source_setup),
		g_strdup(p->headers), aura_free_headers, 0);
	GstElement *sinkbin = gst_bin_new("aura-audio-sink");
	GstElement *pitch = gst_element_factory_make("pitch", "aura-pitch");
	GstElement *eq = gst_element_factory_make("equalizer-10bands", "aura-eq");
	GstElement *asink = aura_make_audio_sink(fake_audio);
	gboolean ok = sinkbin != NULL && asink != NULL;
	if (ok) {
		if (pitch) {
			ok = gst_bin_add(GST_BIN(sinkbin), pitch);
		}
		if (ok && eq) {
			ok = gst_bin_add(GST_BIN(sinkbin), eq);
		}
		if (ok) {
			ok = gst_bin_add(GST_BIN(sinkbin), asink);
		}
	}
	if (ok && pitch && eq) {
		ok = gst_element_link(pitch, eq);
	}
	if (ok) {
		GstElement *tail = eq ? eq : pitch;
		if (tail) {
			ok = gst_element_link(tail, asink);
		}
	}
	if (ok) {
		GstElement *head = pitch ? pitch : (eq ? eq : asink);
		GstPad *sinkpad = gst_element_get_static_pad(head, "sink");
		GstPad *ghost = sinkpad ? gst_ghost_pad_new("sink", sinkpad) : NULL;
		if (sinkpad) {
			gst_object_unref(sinkpad);
		}
		if (ghost) {
			ok = gst_element_add_pad(sinkbin, ghost);
			if (!ok) {
				gst_object_unref(ghost);
			}
		} else {
			ok = FALSE;
		}
	}
	if (ok) {
		gst_object_ref_sink(sinkbin);
		p->sink_bin = sinkbin;
		p->pitch = pitch;
		p->eq = eq;
		if (pitch) {
			g_object_set(G_OBJECT(pitch), "rate", 1.0, NULL);
		}
		if (eq) {
			g_object_set(G_OBJECT(eq),
				"band1", 0.0, "band3", 0.0, "band5", 0.0, "band7", 0.0, "band9", 0.0, NULL);
		}
		g_object_set(G_OBJECT(playbin), "audio-sink", sinkbin, NULL);
	} else {
		if (pitch && GST_OBJECT_PARENT(pitch) == NULL) {
			aura_drop_element(pitch);
		}
		if (eq && GST_OBJECT_PARENT(eq) == NULL) {
			aura_drop_element(eq);
		}
		if (asink && GST_OBJECT_PARENT(asink) == NULL) {
			aura_drop_element(asink);
		}
		if (sinkbin) {
			gst_object_ref_sink(sinkbin);
			gst_object_unref(sinkbin);
		}
		if (fake_audio) {
			GstElement *fallback = gst_element_factory_make("fakesink", NULL);
			if (fallback) {
				g_object_set(G_OBJECT(playbin), "audio-sink", fallback, NULL);
			}
		}
	}
	g_object_set(G_OBJECT(playbin), "uri", uri, "volume", volume,
		"buffer-duration", (gint64)(15 * GST_SECOND),
		"buffer-size", (gint)(8 * 1024 * 1024),
		NULL);
	GstElement *video = gst_element_factory_make("fakesink", NULL);
	if (video) {
		g_object_set(G_OBJECT(playbin), "video-sink", video, NULL);
	}
	return p;
}

void aura_player_free(void *ptr) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p) {
		return;
	}
	if (p->playbin) {
		gst_element_set_state(p->playbin, GST_STATE_NULL);
		gst_object_unref(p->playbin);
	}
	if (p->sink_bin) {
		gst_object_unref(p->sink_bin);
	}
	g_free(p->headers);
	g_free(p);
}

int aura_player_set_uri(void *ptr, const char *uri) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return 0;
	}
	gst_element_set_state(p->playbin, GST_STATE_READY);
	gst_element_get_state(p->playbin, NULL, NULL, GST_SECOND);
	g_object_set(G_OBJECT(p->playbin), "uri", uri, NULL);
	return 1;
}

void aura_player_set_state(void *ptr, int state) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return;
	}
	GstState st = GST_STATE_NULL;
	switch (state) {
	case 1:
		st = GST_STATE_NULL;
		break;
	case 2:
		st = GST_STATE_READY;
		break;
	case 3:
		st = GST_STATE_PAUSED;
		break;
	default:
		st = GST_STATE_PLAYING;
		break;
	}
	gst_element_set_state(p->playbin, st);
}

int aura_player_state(void *ptr) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return 1;
	}
	GstState cur = GST_STATE_NULL;
	GstState pending = GST_STATE_VOID_PENDING;
	gst_element_get_state(p->playbin, &cur, &pending, 0);
	return (int)cur;
}

void aura_player_set_volume(void *ptr, double volume) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return;
	}
	g_object_set(G_OBJECT(p->playbin), "volume", volume, NULL);
}

int aura_player_set_rate(void *ptr, double rate) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p) {
		return 0;
	}
	p->rate = rate;
	if (!p->pitch) {
		return 0;
	}
	g_object_set(G_OBJECT(p->pitch), "rate", rate, NULL);
	return 1;
}

int aura_player_set_eq(void *ptr, double g0, double g1, double g2, double g3, double g4) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->eq) {
		return 0;
	}
	// Map Aura's five bands (60/230/910/3.6k/14k) onto the nearest bands of
	// GStreamer's 10-band equalizer (59/237/947/3770/15011 Hz).
	g_object_set(G_OBJECT(p->eq),
		"band1", g0, "band3", g1, "band5", g2, "band7", g3, "band9", g4, NULL);
	return 1;
}

int aura_player_seek(void *ptr, double seconds) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return 0;
	}
	gint64 ns = (gint64)(seconds * GST_SECOND);
	gboolean ok = gst_element_seek_simple(p->playbin, GST_FORMAT_TIME,
		GST_SEEK_FLAG_FLUSH | GST_SEEK_FLAG_KEY_UNIT, ns);
	return ok ? 1 : 0;
}

long long aura_player_position_ms(void *ptr) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return -1;
	}
	gint64 pos = 0;
	if (!gst_element_query_position(p->playbin, GST_FORMAT_TIME, &pos)) {
		return -1;
	}
	return (long long)(pos / 1000000);
}

long long aura_player_duration_ms(void *ptr) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return -1;
	}
	gint64 dur = 0;
	if (!gst_element_query_duration(p->playbin, GST_FORMAT_TIME, &dur)) {
		return -1;
	}
	return (long long)(dur / 1000000);
}

int aura_player_poll(void *ptr, char *errbuf, int errcap, int *buffering) {
	AuraPlayer *p = (AuraPlayer *)ptr;
	if (!p || !p->playbin) {
		return 0;
	}
	if (errbuf && errcap > 0) {
		errbuf[0] = '\0';
	}
	if (buffering) {
		*buffering = -1;
	}
	GstBus *bus = gst_element_get_bus(p->playbin);
	if (!bus) {
		return 0;
	}
	int result = 0;
	while (TRUE) {
		GstMessage *msg = gst_bus_pop(bus);
		if (!msg) {
			break;
		}
		switch (GST_MESSAGE_TYPE(msg)) {
		case GST_MESSAGE_EOS:
			result = 1;
			break;
		case GST_MESSAGE_ERROR: {
			GError *err = NULL;
			gst_message_parse_error(msg, &err, NULL);
			if (err) {
				if (errbuf && errcap > 0) {
					g_strlcpy(errbuf, err->message, (gsize)errcap);
				}
				g_error_free(err);
			}
			result = 2;
			break;
		}
		case GST_MESSAGE_BUFFERING: {
			gint percent = 0;
			gst_message_parse_buffering(msg, &percent);
			if (buffering) {
				*buffering = (int)percent;
			}
			break;
		}
		default:
			break;
		}
		gst_message_unref(msg);
		if (result != 0) {
			break;
		}
	}
	gst_object_unref(bus);
	return result;
}
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"unsafe"
)

type EventType int

const (
	EventNone EventType = iota
	EventEOS
	EventError
	EventBuffering
)

type Event struct {
	Type      EventType
	Message   string
	Buffering int
}

type Player struct {
	mu               sync.Mutex
	ptr              unsafe.Pointer
	volume           float64
	rate             float64
	eqGains          [equalizerBandCount]float64
	segBaseRawMS     int64
	segBaseContentMS int64
	fake             bool
	headers          string
}

func New() *Player {
	return &Player{volume: 1, rate: 1}
}

func encodeHeaders(headers map[string]string) string {
	if len(headers) == 0 {
		return ""
	}
	parts := make([]string, 0, len(headers))
	for k, v := range headers {
		if k == "" || v == "" || strings.ContainsAny(k, "\r\n:") || strings.ContainsAny(v, "\r\n") {
			continue
		}
		parts = append(parts, k+": "+v)
	}
	return strings.Join(parts, "\n")
}

func (p *Player) initLocked(uri string, headers map[string]string) error {
	if p.ptr != nil {
		return nil
	}
	cURI := C.CString(uri)
	defer C.free(unsafe.Pointer(cURI))
	hdr := encodeHeaders(headers)
	cHeaders := C.CString(hdr)
	defer C.free(unsafe.Pointer(cHeaders))
	fake := C.int(0)
	if p.fake {
		fake = 1
	}
	ptr := C.aura_player_new(cURI, cHeaders, C.double(p.volume), fake)
	if ptr == nil {
		return fmt.Errorf("audio: could not create GStreamer playbin")
	}
	p.ptr = ptr
	p.headers = hdr
	return nil
}

func (p *Player) SetFakeAudio(fake bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.fake = fake
}

func (p *Player) SetVolume(volume float64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.volume = volume
	if p.ptr != nil {
		C.aura_player_set_volume(p.ptr, C.double(volume))
	}
}

func (p *Player) Play(uri string, headers map[string]string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		if err := p.initLocked(uri, headers); err != nil {
			return err
		}
	} else {
		cURI := C.CString(uri)
		C.aura_player_set_uri(p.ptr, cURI)
		C.free(unsafe.Pointer(cURI))
	}
	C.aura_player_set_rate(p.ptr, C.double(p.rate))
	p.applyEqualizerLocked()
	C.aura_player_set_state(p.ptr, 4)
	p.segBaseRawMS = 0
	p.segBaseContentMS = 0
	return nil
}

func (p *Player) applyEqualizerLocked() {
	if p.ptr == nil {
		return
	}
	C.aura_player_set_eq(p.ptr,
		C.double(p.eqGains[0]), C.double(p.eqGains[1]), C.double(p.eqGains[2]),
		C.double(p.eqGains[3]), C.double(p.eqGains[4]))
}

// SetEqualizer updates the five-band equalizer gains (dB, -12..12).
func (p *Player) SetEqualizer(gains []float64) {
	normalized := normalizeEQGains(gains)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.eqGains = normalized
	p.applyEqualizerLocked()
}

func (p *Player) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr != nil {
		C.aura_player_set_state(p.ptr, 3)
	}
}

func (p *Player) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr != nil {
		C.aura_player_set_state(p.ptr, 4)
	}
}

func (p *Player) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr != nil {
		C.aura_player_set_state(p.ptr, 1)
	}
	p.segBaseRawMS = 0
	p.segBaseContentMS = 0
}

func (p *Player) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr != nil {
		C.aura_player_free(p.ptr)
		p.ptr = nil
	}
}

// SetRate changes varispeed playback speed and pitch together. The pitch
// element shortens/lengthens GStreamer's timeline, so positions are mapped
// between source content time and the filtered output timeline.
func (p *Player) SetRate(rate float64) {
	rate = clampPlaybackRate(rate)
	p.mu.Lock()
	defer p.mu.Unlock()
	if rate == p.rate {
		return
	}
	if p.ptr != nil {
		if raw := int64(C.aura_player_position_ms(p.ptr)); raw >= 0 {
			p.segBaseContentMS = p.contentPositionLocked(raw)
			p.segBaseRawMS = raw
		}
	}
	p.rate = rate
	if p.ptr != nil {
		C.aura_player_set_rate(p.ptr, C.double(rate))
	}
}

func (p *Player) contentPositionLocked(rawMS int64) int64 {
	if rawMS < 0 {
		return -1
	}
	if rawMS < p.segBaseRawMS {
		rawMS = p.segBaseRawMS
	}
	content := p.segBaseContentMS + int64(math.Round(float64(rawMS-p.segBaseRawMS)*p.rate))
	if content < 0 {
		content = 0
	}
	return content
}

func (p *Player) Seek(seconds float64) bool {
	if seconds < 0 {
		seconds = 0
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		return false
	}
	targetMS := int64(math.Round(seconds * 1000))
	outputMS := int64(math.Round(float64(targetMS) / p.rate))
	if C.aura_player_seek(p.ptr, C.double(float64(outputMS)/1000)) == 0 {
		return false
	}
	p.segBaseRawMS = outputMS
	p.segBaseContentMS = targetMS
	return true
}

func (p *Player) PositionMS() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		return -1
	}
	return p.contentPositionLocked(int64(C.aura_player_position_ms(p.ptr)))
}

func (p *Player) DurationMS() int64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		return -1
	}
	raw := int64(C.aura_player_duration_ms(p.ptr))
	if raw < 0 {
		return -1
	}
	return int64(math.Round(float64(raw) * p.rate))
}

func (p *Player) State() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		return 1
	}
	return int(C.aura_player_state(p.ptr))
}

func (p *Player) Poll() Event {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ptr == nil {
		return Event{}
	}
	buf := make([]byte, 512)
	var buffering C.int
	kind := int(C.aura_player_poll(p.ptr, (*C.char)(unsafe.Pointer(&buf[0])), C.int(len(buf)), &buffering))
	ev := Event{Type: EventNone, Buffering: -1}
	if kind == 1 {
		ev.Type = EventEOS
	} else if kind == 2 {
		ev.Type = EventError
		n := 0
		for n < len(buf) && buf[n] != 0 {
			n++
		}
		ev.Message = string(buf[:n])
	}
	if buffering >= 0 {
		ev.Buffering = int(buffering)
	}
	return ev
}
