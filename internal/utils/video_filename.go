package utils

import (
	"fmt"
	"path/filepath"
	"strings"
)

// VideoFilenameQuality is the page-selected rendition, separate from its title.
type VideoFilenameQuality struct {
	FileFormat    string
	Width, Height int
	Resolution    string
}

// BuildVideoDownloadFilename applies the legacy page's template, ID and quality
// rules. Both page transports use this owner; path fitting happens afterwards.
func BuildVideoDownloadFilename(meta VideoFilenameMeta, includeVideoID bool, template string, quality VideoFilenameQuality) (string, string) {
	// Establish the actual extension before splitting the name. A decimal in
	// a title or {size} (e.g. "3.00 MB") belongs to the filename body.
	filename := EnsureExtension(BuildVideoFilename(meta, includeVideoID, template), ".mp4")
	resolution := strings.NewReplacer(" ", "", "×", "x", "X", "x").Replace(quality.Resolution)
	hasDimensions := quality.Width > 0 && quality.Height > 0
	if hasDimensions {
		resolution = fmt.Sprintf("%dx%d", quality.Width, quality.Height)
	}
	hasResolution := quality.Resolution != "" && strings.Contains(filename, resolution)
	if hasDimensions {
		hasResolution = strings.Contains(filename, "_"+resolution)
	}
	qualitySuffix := ""
	if !hasResolution && (quality.FileFormat != "" || quality.Width > 0 || quality.Height > 0 || quality.Resolution != "") {
		info := quality.FileFormat
		if info == "" {
			info = "quality"
		}
		if resolution != "" {
			info += "_" + resolution
		}
		qualitySuffix = "_" + CleanFilenameForDownload(info)
		ext := filepath.Ext(filename)
		base := strings.TrimSuffix(filename, ext)
		if ext == "" {
			ext = ".mp4"
		}
		filename = base + qualitySuffix + ext
	} else if hasResolution {
		base := strings.TrimSuffix(filename, filepath.Ext(filename))
		resolutionSuffix := "_" + resolution
		formatSuffix := ""
		if quality.FileFormat != "" {
			formatSuffix = "_" + CleanFilenameForDownload(quality.FileFormat)
		}
		if strings.HasSuffix(base, resolutionSuffix) {
			qualitySuffix = resolutionSuffix
			if formatSuffix != "" && strings.HasSuffix(base, formatSuffix+resolutionSuffix) {
				qualitySuffix = formatSuffix + resolutionSuffix
			}
		} else if formatSuffix != "" && strings.HasSuffix(base, formatSuffix) {
			qualitySuffix = formatSuffix
		}
	}
	filename = EnsureExtension(filename, ".mp4")
	requiredSuffix := qualitySuffix
	if includeVideoID && strings.TrimSpace(template) == "" {
		if idSuffix := VideoFilenameRequiredSuffix(filename, meta.VideoID); idSuffix != "" {
			requiredSuffix = idSuffix
		}
	}
	return filename, requiredSuffix
}
