package gioapp

import (
	"testing"
	"time"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
)

func TestSplashTimingForNormalAndReducedMotion(t *testing.T) {
	normal := splashTimingFor("standard")
	reduced := splashTimingFor("reduced")
	if normal.reduced || !reduced.reduced {
		t.Fatalf("reduced flags: normal=%v reduced=%v", normal.reduced, reduced.reduced)
	}
	if normal.minDur <= reduced.minDur || normal.fadeDur <= reduced.fadeDur {
		t.Fatalf("reduced motion should shorten splash: normal=%+v reduced=%+v", normal, reduced)
	}
	if normal.logoDelay <= 0 || normal.glowDelay <= normal.logoDelay || normal.nameDelay <= normal.glowDelay {
		t.Fatalf("unexpected phase order: %+v", normal)
	}
}

func TestSplashWaitsForServerThenFades(t *testing.T) {
	u := &UI{}
	start := time.Unix(1000, 0)
	u.updateSplash(start, appcore.Snapshot{Connecting: true})
	if !u.splashOpaque() || u.splashOpacity(start) != 1 {
		t.Fatal("splash should start opaque")
	}
	// Animation becomes ready before the server, so the splash must stay up.
	u.updateSplash(start.Add(3*time.Second), appcore.Snapshot{Connecting: true})
	if !u.splashOpaque() {
		t.Fatal("splash faded while server was still connecting")
	}
	// Once connected it begins fading and then completes.
	connected := appcore.Snapshot{Connected: true}
	u.updateSplash(start.Add(3*time.Second), connected)
	if u.splashOpaque() || !u.splash.fading {
		t.Fatal("splash did not start fading after server connected")
	}
	if got := u.splashOpacity(start.Add(3*time.Second + 350*time.Millisecond)); got <= 0 || got >= 1 {
		t.Fatalf("mid-fade opacity = %v, want between 0 and 1", got)
	}
	u.updateSplash(start.Add(4*time.Second), connected)
	if !u.splash.done || u.splashOpacity(start.Add(4*time.Second)) != 0 {
		t.Fatal("splash did not finish after fade duration")
	}
}

func TestSplashFadesAfterMinimumAnimationWithoutServer(t *testing.T) {
	u := &UI{}
	start := time.Unix(2000, 0)
	snap := appcore.Snapshot{}
	u.updateSplash(start, snap)
	if !u.splashOpaque() {
		t.Fatal("splash should be opaque at start")
	}
	u.updateSplash(start.Add(2*time.Second), snap)
	if !u.splashOpaque() {
		t.Fatal("splash faded before animation finished")
	}
	fadeStart := start.Add(2300 * time.Millisecond)
	u.updateSplash(fadeStart, snap)
	if u.splashOpaque() || !u.splash.fading {
		t.Fatal("splash did not start fading after animation")
	}
	u.updateSplash(fadeStart.Add(700*time.Millisecond), snap)
	if !u.splash.done {
		t.Fatal("splash did not complete after fade")
	}
}
