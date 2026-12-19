package gioapp

import (
	"bytes"
	"image"

	"github.com/noanGit/aura-crossplatform/linux/ui/assets"
)

func loadWindowIcons() []image.Image {
	sizes := []string{"256", "128", "64", "48", "32", "16"}
	icons := make([]image.Image, 0, len(sizes))
	for _, s := range sizes {
		data, err := assets.FS.ReadFile("appicon/aura_" + s + ".png")
		if err != nil {
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			continue
		}
		icons = append(icons, img)
	}
	return icons
}
