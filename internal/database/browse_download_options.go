package database

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
)

// BrowseDownloadOption is a rendition actually described by a captured page.
// The canonical browse URL and size remain untouched.
type BrowseDownloadOption struct {
	FileFormat string `json:"fileFormat"`
	VideoURL   string `json:"videoUrl"`
	Size       int64  `json:"size"`
	Resolution string `json:"resolution,omitempty"`
}

type BrowseDownloadOptions []BrowseDownloadOption

func (o BrowseDownloadOptions) Value() (driver.Value, error) {
	if len(o) == 0 {
		return "[]", nil
	}
	b, err := json.Marshal(o)
	return string(b), err
}

func (o *BrowseDownloadOptions) Scan(src any) error {
	var b []byte
	switch v := src.(type) {
	case nil:
		*o = nil
		return nil
	case string:
		b = []byte(v)
	case []byte:
		b = v
	default:
		return fmt.Errorf("invalid browse download options type %T", src)
	}
	if len(b) == 0 {
		*o = nil
		return nil
	}
	return json.Unmarshal(b, o)
}
