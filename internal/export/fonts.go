package export

import "embed"

// Source Serif 4 (SIL Open Font License 1.1), same subset the house
// Amarra e-books embed so Portuguese PDF text does not need a system font.
//
//go:embed fonts/*.ttf
var fontFS embed.FS
