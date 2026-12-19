//go:build linux && aura_static

package audio

/*
#cgo linux pkg-config: alsa
#include <alsa/asoundlib.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>

typedef struct {
	snd_pcm_t *pcm;
	unsigned int rate;
} AuraAlsa;

static int aura_alsa_open(AuraAlsa **out, int rate) {
	snd_pcm_t *pcm = NULL;
	int err = snd_pcm_open(&pcm, "default", SND_PCM_STREAM_PLAYBACK, 0);
	if (err < 0) {
		return err;
	}
	snd_pcm_hw_params_t *hw;
	snd_pcm_hw_params_alloca(&hw);
	snd_pcm_hw_params_any(pcm, hw);
	snd_pcm_hw_params_set_access(pcm, hw, SND_PCM_ACCESS_RW_INTERLEAVED);
	snd_pcm_hw_params_set_format(pcm, hw, SND_PCM_FORMAT_S16_LE);
	snd_pcm_hw_params_set_channels(pcm, hw, 2);
	unsigned int r = (unsigned int)rate;
	err = snd_pcm_hw_params_set_rate_near(pcm, hw, &r, 0);
	if (err < 0) {
		snd_pcm_close(pcm);
		return err;
	}
	unsigned int buffer_us = 100000;
	snd_pcm_hw_params_set_buffer_time_near(pcm, hw, &buffer_us, 0);
	err = snd_pcm_hw_params(pcm, hw);
	if (err < 0) {
		snd_pcm_close(pcm);
		return err;
	}
	err = snd_pcm_prepare(pcm);
	if (err < 0) {
		snd_pcm_close(pcm);
		return err;
	}
	AuraAlsa *a = (AuraAlsa *)calloc(1, sizeof(AuraAlsa));
	if (!a) {
		snd_pcm_close(pcm);
		return -ENOMEM;
	}
	a->pcm = pcm;
	a->rate = r;
	*out = a;
	return 0;
}

static int aura_alsa_write(AuraAlsa *a, const void *buf, int frames) {
	if (!a || !a->pcm) {
		return -EBADFD;
	}
	const char *p = (const char *)buf;
	int left = frames;
	while (left > 0) {
		snd_pcm_sframes_t n = snd_pcm_writei(a->pcm, p, (snd_pcm_uframes_t)left);
		if (n < 0) {
			if (n == -EAGAIN) {
				snd_pcm_wait(a->pcm, 100);
				continue;
			}
			n = snd_pcm_recover(a->pcm, (int)n, 1);
			if (n < 0) {
				return (int)n;
			}
			continue;
		}
		if (n == 0) {
			snd_pcm_wait(a->pcm, 100);
			continue;
		}
		p += (size_t)n * 4;
		left -= (int)n;
	}
	return 0;
}

static int aura_alsa_delay(AuraAlsa *a, long long *frames) {
	if (!a || !a->pcm) {
		return -EBADFD;
	}
	snd_pcm_sframes_t d = 0;
	int err = snd_pcm_delay(a->pcm, &d);
	if (err < 0) {
		return err;
	}
	*frames = (long long)d;
	return 0;
}

static int aura_alsa_drop(AuraAlsa *a) {
	if (!a || !a->pcm) {
		return -EBADFD;
	}
	int err = snd_pcm_drop(a->pcm);
	if (err < 0) {
		return err;
	}
	return snd_pcm_prepare(a->pcm);
}

static int aura_alsa_drain(AuraAlsa *a) {
	if (!a || !a->pcm) {
		return -EBADFD;
	}
	int err = snd_pcm_drain(a->pcm);
	if (err < 0) {
		err = snd_pcm_recover(a->pcm, err, 1);
	}
	return err;
}

static void aura_alsa_close(AuraAlsa *a) {
	if (!a) {
		return;
	}
	if (a->pcm) {
		snd_pcm_drop(a->pcm);
		snd_pcm_close(a->pcm);
	}
	free(a);
}

static const char *aura_alsa_strerror(int err) {
	return snd_strerror(err);
}
*/
import "C"

import (
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"unsafe"
)

type alsaDevice struct {
	mu      sync.Mutex
	pcm     *C.AuraAlsa
	bufs    [][]byte
	closed  bool
	written int64
	dropped int64
	played  atomic.Int64 // played frames
}

func ensureALSAConfig() {
	if os.Getenv("ALSA_CONFIG_PATH") != "" {
		return
	}
	for _, p := range []string{"/etc/alsa/alsa.conf", "/usr/share/alsa/alsa.conf"} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			_ = os.Setenv("ALSA_CONFIG_PATH", p)
			return
		}
	}
}

func alsaError(err C.int) error {
	return fmt.Errorf("audio: ALSA: %s", C.GoString(C.aura_alsa_strerror(err)))
}

func newPCMDevice(sampleRate, numBufs, bufSize int) (pcmDevice, error) {
	ensureALSAConfig()
	var pcm *C.AuraAlsa
	if err := C.aura_alsa_open(&pcm, C.int(sampleRate)); err != 0 {
		return nil, alsaError(err)
	}
	d := &alsaDevice{pcm: pcm, bufs: make([][]byte, numBufs)}
	for i := range d.bufs {
		d.bufs[i] = make([]byte, bufSize)
	}
	return d, nil
}

func (d *alsaDevice) buffer(i int) []byte {
	return d.bufs[i]
}

func (d *alsaDevice) refreshPlayedLocked() {
	if d.pcm == nil {
		return
	}
	var delay C.longlong
	if err := C.aura_alsa_delay(d.pcm, &delay); err == 0 {
		played := d.written - d.dropped - int64(delay)
		if played < 0 {
			played = 0
		}
		d.played.Store(played)
	}
}

func (d *alsaDevice) prepareWrite(i, n int) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.pcm == nil {
		return errDeviceClosed
	}
	if i < 0 || i >= len(d.bufs) || n <= 0 || n > len(d.bufs[i]) {
		return fmt.Errorf("audio: invalid ALSA buffer")
	}
	n -= n % 4
	if n <= 0 {
		return nil
	}
	frames := C.int(n / 4)
	ptr := unsafe.Pointer(&d.bufs[i][0])
	if err := C.aura_alsa_write(d.pcm, ptr, frames); err != 0 {
		return alsaError(err)
	}
	d.written += int64(frames)
	d.refreshPlayedLocked()
	return nil
}

func (d *alsaDevice) isDone(i int) bool { return true }

func (d *alsaDevice) finish() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.pcm == nil {
		return
	}
	_ = C.aura_alsa_drain(d.pcm)
	played := d.written - d.dropped
	if played < 0 {
		played = 0
	}
	d.played.Store(played)
}

func (d *alsaDevice) positionBytes() (int64, error) {
	return d.played.Load() * 4, nil
}

func (d *alsaDevice) pause() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed || d.pcm == nil {
		return
	}
	var delay C.longlong
	if err := C.aura_alsa_delay(d.pcm, &delay); err == 0 {
		queued := int64(delay)
		if queued < 0 {
			queued = 0
		}
		played := d.written - d.dropped - queued
		if played < 0 {
			played = 0
		}
		d.played.Store(played)
		d.dropped += queued
	}
	_ = C.aura_alsa_drop(d.pcm)
}

func (d *alsaDevice) restart() {
	// aura_alsa_drop already prepares the PCM for new writes.
}

func (d *alsaDevice) shutdown() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return
	}
	d.closed = true
	if d.pcm != nil {
		C.aura_alsa_close(d.pcm)
		d.pcm = nil
	}
}
