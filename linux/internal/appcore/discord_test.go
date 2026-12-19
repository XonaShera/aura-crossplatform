package appcore

import "testing"

func TestSetDiscordEnabledIncognito(t *testing.T) {
	a := newTestApp(t)
	if !a.Snapshot().Cfg.DiscordEnabled {
		t.Fatal("Discord should be enabled by default")
	}
	a.SetDiscordEnabled(false)
	if a.Snapshot().Cfg.DiscordEnabled {
		t.Fatal("Discord should be disabled after enabling Incognito Mode")
	}
	a.mu.Lock()
	client := a.discord
	a.mu.Unlock()
	if client != nil {
		t.Fatal("Discord client should be stopped in Incognito Mode")
	}

	a.SetDiscordEnabled(true)
	if !a.Snapshot().Cfg.DiscordEnabled {
		t.Fatal("Discord should be enabled after disabling Incognito Mode")
	}
	a.mu.Lock()
	client = a.discord
	a.mu.Unlock()
	if client == nil {
		t.Fatal("Discord client should restart when leaving Incognito Mode")
	}
}
