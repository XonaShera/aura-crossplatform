package assets

import "embed"

//go:embed icons/*.png fonts/*.ttf fonts/*.otf appicon/*.png
var FS embed.FS
