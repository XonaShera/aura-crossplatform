package gioapp

import (
	"testing"

	"github.com/noanGit/aura-crossplatform/linux/internal/appcore"
	"github.com/noanGit/aura-crossplatform/linux/internal/downloads"

	"gioui.org/layout"
	"gioui.org/unit"
)

func TestCompletedDownloadActionsOnlyRemoveDownload(t *testing.T) {
	u := &UI{}
	gtx := layout.Context{Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	specs, keys, fns := u.downloadJobActions(gtx, downloads.Job{ID: "song1", Status: downloads.StatusCompleted}, "song1", appcore.Snapshot{})
	if len(specs) != len(keys) || len(specs) != len(fns) {
		t.Fatalf("actions mismatch: specs=%d keys=%d fns=%d", len(specs), len(keys), len(fns))
	}
	var labels []string
	for i, key := range keys {
		if key == "download:song1:delete-file" {
			t.Fatalf("Delete file button still present: %v", keys)
		}
		labels = append(labels, specs[i].Label)
	}
	if len(keys) != 2 || keys[0] != "download:song1:play" || keys[1] != "download:song1:remove" {
		t.Fatalf("completed download keys = %v, labels = %v", keys, labels)
	}
	if labels[1] != "Remove Download" {
		t.Fatalf("remove label = %q, want Remove Download", labels[1])
	}
}
