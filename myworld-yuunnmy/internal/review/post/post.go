// Package post holds the shape of one collected blog post: its metadata and its body as an
// ordered list of blocks. The collector fills it, the database stores Blocks as JSONB, and the
// analyzer reads it. It has no behavior beyond small helpers, so every package can share it.
package post

import "time"

// KST is Korea time, the zone of every post date. A fixed zone, because the distroless image has
// no tz database. The database keeps dates as TIMESTAMP in this zone's wall clock.
var KST = time.FixedZone("KST", 9*60*60)

// InKST reads a database TIMESTAMP, which comes back with KST's wall clock in UTC, as KST.
func InKST(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), t.Nanosecond(), KST)
	return &v
}

// Editor tells which Naver editor wrote the post.
const (
	EditorSmartEditorOne = "SMARTEDITOR_ONE"
	EditorLegacy         = "LEGACY"
)

// Source tells how the owner wrote the post. The collector cannot see it, so new posts start
// as UNKNOWN and the owner sets it later through the admin API.
const (
	SourceOriginal = "ORIGINAL"
	SourceGemini   = "GEMINI"
	SourcePipeline = "PIPELINE"
	SourceUnknown  = "UNKNOWN"
)

// ValidSource reports whether s is one of the four source codes.
func ValidSource(s string) bool {
	switch s {
	case SourceOriginal, SourceGemini, SourcePipeline, SourceUnknown:
		return true
	}
	return false
}

// Block types, one per SmartEditor ONE component kind the collector understands.
const (
	BlockText       = "text"
	BlockImage      = "image"
	BlockImageGroup = "imageGroup"
	BlockImageStrip = "imageStrip"
	BlockQuotation  = "quotation"
	BlockHeading    = "heading"
	BlockDivider    = "divider"
	BlockPlace      = "place"
	BlockSticker    = "sticker"
	BlockLink       = "link"
	BlockVideo      = "video"
	BlockLegacy     = "legacy"
	BlockOther      = "other"
)

// Post is one collected post.
type Post struct {
	LogNo       string
	Title       string
	PublishedAt *time.Time
	CategoryNo  string
	Editor      string
	Blocks      []Block
	Source      string
}

// Block is one component of the body. Only the fields that fit its Type are set.
type Block struct {
	Type       string      `json:"type"`
	Paragraphs []Paragraph `json:"paragraphs,omitempty"`
	Src        string      `json:"src,omitempty"`
	Srcs       []string    `json:"srcs,omitempty"`
	Layout     string      `json:"layout,omitempty"`
	Caption    string      `json:"caption,omitempty"`
	Title      string      `json:"title,omitempty"`
	Text       string      `json:"text,omitempty"`
	URL        string      `json:"url,omitempty"`
	Class      string      `json:"class,omitempty"`
	ImageCount int         `json:"imageCount,omitempty"`
}

// Paragraph is one line of a text block with the styling the analyzer counts.
type Paragraph struct {
	Text      string   `json:"text"`
	Align     string   `json:"align,omitempty"`
	FontSizes []string `json:"fontSizes,omitempty"`
	Bold      []string `json:"bold,omitempty"`
	Colored   bool     `json:"colored,omitempty"`
	Highlight bool     `json:"highlight,omitempty"`
}

// Images counts the photos a block shows. Stickers are not photos.
func (b Block) Images() int {
	switch b.Type {
	case BlockImage:
		return 1
	case BlockImageGroup, BlockImageStrip:
		return len(b.Srcs)
	case BlockLegacy:
		return b.ImageCount
	}
	return 0
}

// IsImage reports whether the block is a photo block.
func (b Block) IsImage() bool {
	return b.Type == BlockImage || b.Type == BlockImageGroup || b.Type == BlockImageStrip
}

// ImageCount counts the photos of every block.
func ImageCount(blocks []Block) int {
	n := 0
	for _, b := range blocks {
		n += b.Images()
	}
	return n
}
