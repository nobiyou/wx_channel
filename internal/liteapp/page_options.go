package liteapp

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"wx_channel/internal/database"
)

// Resolve options against the same bounded page snapshot that produced the
// browse record. A selected rendition never replaces the canonical source.
func resolvePageOptions(request PageDownload, record database.BrowseRecord) (*database.BrowseRecord, error) {
	if request.Action != "" && request.Action != "video" && request.Action != "cover" {
		return nil, errors.New("unsupported LiteApp download action")
	}
	if request.Action == "cover" {
		if record.CoverURL == "" {
			return nil, errors.New("LiteApp page has no cover")
		}
		if request.FileFormat != "" {
			return nil, errors.New("cover download cannot select a video format")
		}
		return &record, nil
	}
	// The legacy page passes profile.title || profile.id as the download title.
	// Keep that fallback local to this selection, not the stored browse metadata.
	if record.Title == "" {
		record.Title = record.ID
	}
	if record.MediaType == 2 || len(record.PictureURLs) > 0 {
		record.FileFormat = "zip"
		return &record, nil
	}
	if request.FileFormat == "" {
		return &record, nil
	}
	if len(request.FileFormat) > 64 || strings.IndexFunc(request.FileFormat, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' || r == '-')
	}) >= 0 {
		return nil, errors.New("invalid LiteApp video format")
	}
	var feed struct {
		ObjectDesc struct {
			Media []struct {
				FullURL      string `json:"fullUrl"`
				FullURLUpper string `json:"fullURL"`
				FullWidth    int64  `json:"fullWidth"`
				FullHeight   int64  `json:"fullHeight"`
				FullFileSize int64  `json:"fullFileSize"`
				Spec         []struct {
					FileFormat string `json:"fileFormat"`
					Width      int64  `json:"width"`
					Height     int64  `json:"height"`
					FileSize   int64  `json:"fileSize"`
				} `json:"spec"`
			} `json:"media"`
		} `json:"objectDesc"`
	}
	if json.Unmarshal([]byte(request.Raw), &feed) != nil || len(feed.ObjectDesc.Media) != 1 {
		return nil, errors.New("LiteApp video options require one page media item")
	}
	media := feed.ObjectDesc.Media[0]
	if request.FileFormat == "original" {
		record.FileFormat = "original"
		if media.FullURL != "" {
			record.VideoURL = media.FullURL
		} else if media.FullURLUpper != "" {
			record.VideoURL = media.FullURLUpper
		}
		if media.FullWidth > 0 && media.FullHeight > 0 {
			record.Resolution = fmt.Sprintf("%dx%d", media.FullWidth, media.FullHeight)
		}
		if media.FullFileSize > 0 {
			record.Size = media.FullFileSize
		}
		return &record, nil
	}
	if len(media.Spec) > 64 {
		return nil, errors.New("LiteApp video has too many formats")
	}
	for _, spec := range media.Spec {
		if spec.FileFormat == request.FileFormat {
			record.FileFormat = spec.FileFormat
			record.Resolution = ""
			// A different rendition's size is not the selected file's size.
			record.Size = spec.FileSize
			if spec.Width > 0 && spec.Height > 0 {
				record.Resolution = fmt.Sprintf("%dx%d", spec.Width, spec.Height)
			}
			return &record, nil
		}
	}
	return nil, errors.New("selected LiteApp format is no longer available")
}
