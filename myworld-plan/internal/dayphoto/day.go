package dayphoto

import (
	"slices"
	"time"

	"github.com/so01057/Zemnnni-MyWorld/myworld-plan/internal/planerr"
)

// Action codes of pl_day_photo_actions, where their names live. The log table's foreign key
// refuses any other value.
const (
	ActionUpload  = "UPLOAD"
	ActionReplace = "REPLACE"
	ActionCover   = "COVER"
	ActionDelete  = "DELETE"
)

// Photo is one pl_day_photos row.
type Photo struct {
	ID           string
	CalendarID   string
	Date         time.Time
	UploaderID   string
	ContentType  string
	ByteSize     int64
	Width        int
	Height       int
	ImageVersion int
	CoverYn      string
	CreateDt     time.Time
	// ImageFolder is the folder of a replaced image and ImageFolderVersion the version it is of,
	// nil until the photo is replaced. Only imagePrefix reads them.
	ImageFolder        *string
	ImageFolderVersion *int
}

// Day is the photos of one calendar date, oldest first. It holds the cover rules: the first
// photo becomes the cover, a member can move it, and when the cover goes the next oldest takes
// over. With no photos there is no cover.
type Day []Photo

// Cover is the cover photo's ID, "" when the day has none.
func (d Day) Cover() string {
	for _, p := range d {
		if p.CoverYn == "Y" {
			return p.ID
		}
	}
	return ""
}

// NewPhotoCoverYn is the cover_yn of a photo added to the day: Y only for the first.
func (d Day) NewPhotoCoverYn() string {
	if d.Cover() == "" {
		return "Y"
	}
	return "N"
}

// Find returns the photo, or PLAN045 when the day has no photo with that ID.
func (d Day) Find(id string) (Photo, error) {
	for _, p := range d {
		if p.ID == id {
			return p, nil
		}
	}
	return Photo{}, planerr.New(planerr.DayPhotoNotFound)
}

// SetCover checks the photo is on this day and says whether the cover changes.
func (d Day) SetCover(id string) (changed bool, err error) {
	if _, err := d.Find(id); err != nil {
		return false, err
	}
	return d.Cover() != id, nil
}

// CoverAfterDelete is the photo that becomes the cover when ids are deleted: the oldest one
// left, only when the cover is among them. "" means the cover stays (or there is none left).
func (d Day) CoverAfterDelete(ids ...string) string {
	if !slices.Contains(ids, d.Cover()) {
		return ""
	}
	for _, p := range d {
		if !slices.Contains(ids, p.ID) {
			return p.ID
		}
	}
	return ""
}
