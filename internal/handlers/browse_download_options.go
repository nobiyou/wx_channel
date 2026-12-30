package handlers

import (
	"fmt"
	"math"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"wx_channel/internal/database"
)

var browseFormatPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func browsePositiveNumber(value any) int64 {
	var n float64
	switch v := value.(type) {
	case float64:
		n = v
	case string:
		n, _ = strconv.ParseFloat(strings.TrimSpace(v), 64)
	default:
		return 0
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n <= 0 || n >= float64(math.MaxInt64) {
		return 0
	}
	return int64(n)
}

func browseFirstPositive(values ...any) int64 {
	for _, value := range values {
		if n := browsePositiveNumber(value); n > 0 {
			return n
		}
	}
	return 0
}

func browseHTTPURL(value any) string {
	raw, _ := value.(string)
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return raw
}

func browseDimensions(width, height int64) string {
	if width > 0 && height > 0 {
		return fmt.Sprintf("%dx%d", width, height)
	}
	return ""
}

// buildBrowseDownloadOptions uses only the same snapshot that produced the
// browse record. The first choice is a verified original, otherwise the
// highest reported bitrate (stable feed order for missing bitrate).
// A selected format's size never inherits another rendition's size.
// The normalizer preserves the full source query and embeds the selected
// rendition marker so the queued URL retains its mode across restarts.
func buildBrowseDownloadOptions(data map[string]any, sourceURL string, sourceSize int64) database.BrowseDownloadOptions {
	media, _ := data["media"].(map[string]any)
	if data["type"] == "picture" || browsePositiveNumber(data["mediaType"]) == 2 {
		return nil
	}
	if desc, ok := data["objectDesc"].(map[string]any); ok && browsePositiveNumber(desc["mediaType"]) == 2 {
		return nil
	}
	var options database.BrowseDownloadOptions
	for _, candidate := range []any{media["fullUrl"], media["fullURL"], data["fullUrl"], data["fullURL"]} {
		raw := browseHTTPURL(candidate)
		if raw == "" || hasSpecificVideoSpec(raw) {
			continue
		}
		normalized, _ := NormalizeDownloadURL(raw, "original")
		size := browseFirstPositive(media["fullFileSize"], data["fullFileSize"])
		if size == 0 && sourceSize > 0 {
			// Retain the original-size guard's existing approximate hint
			// when the original has no more precise reported size.
			size = sourceSize
		}
		options = append(options, database.BrowseDownloadOption{
			FileFormat: "original", VideoURL: normalized, Size: size,
			Resolution: browseDimensions(browseFirstPositive(media["fullWidth"], media["width"]), browseFirstPositive(media["fullHeight"], media["height"])),
		})
		break
	}
	base := browseHTTPURL(sourceURL)
	if base == "" {
		return options
	}
	specs, _ := media["spec"].([]any)
	if len(specs) == 0 {
		specs, _ = data["spec"].([]any)
	}
	type rankedOption struct {
		option  database.BrowseDownloadOption
		bitrate float64
	}
	var ranked []rankedOption
	seen := map[string]bool{}
	for _, raw := range specs {
		if len(ranked) >= 64 {
			break
		}
		spec, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		format, _ := spec["fileFormat"].(string)
		format = strings.TrimSpace(format)
		if !browseFormatPattern.MatchString(format) || strings.EqualFold(format, "original") || seen[format] {
			continue
		}
		normalized, mode := NormalizeDownloadURL(base, format)
		if mode != downloadVideoModeSpecific || !hasSpecificVideoSpec(normalized) {
			continue
		}
		seen[format] = true
		bitrate := float64(browsePositiveNumber(spec["videoBitrate"])) + float64(browsePositiveNumber(spec["audioBitrate"]))
		if bitrate == 0 {
			bitrate = float64(browsePositiveNumber(spec["bitRate"]))
		}
		ranked = append(ranked, rankedOption{
			option: database.BrowseDownloadOption{FileFormat: format, VideoURL: normalized,
				Size:       browsePositiveNumber(spec["fileSize"]),
				Resolution: browseDimensions(browsePositiveNumber(spec["width"]), browsePositiveNumber(spec["height"]))},
			bitrate: bitrate,
		})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].bitrate > ranked[j].bitrate })
	for _, item := range ranked {
		options = append(options, item.option)
	}
	return options
}
