package gioapp

import (
	"testing"
	"time"
)

func TestDownloadsDeleteConfirmExpiresAfterInactivity(t *testing.T) {
	now := time.Unix(100, 0)
	u := &UI{downloadsConfirmDeleteAll: true, downloadsConfirmDeadline: now.Add(downloadsDeleteConfirmWindow)}

	u.expireDownloadsDeleteConfirm(now.Add(downloadsDeleteConfirmWindow - time.Millisecond))
	if !u.downloadsConfirmDeleteAll {
		t.Fatal("confirmation disappeared before 3 seconds")
	}

	u.expireDownloadsDeleteConfirm(now.Add(downloadsDeleteConfirmWindow))
	if u.downloadsConfirmDeleteAll || !u.downloadsConfirmDeadline.IsZero() {
		t.Fatal("confirmation did not disappear after 3 seconds")
	}
}
