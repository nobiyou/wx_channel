package handlers

import (
	"testing"
)

func TestBrowseDownloadOptionsMatchRenditionSizeAndMode(t *testing.T) {
	const mb = 1024 * 1024
	const source = "https://example.test/media?sign=a%2Fb&token=c%2Bd"
	data := map[string]any{
		"media": map[string]any{
			"fullUrl":      "https://example.test/full?sign=original%2Fkey",
			"fullFileSize": float64(94 * mb), "fullWidth": float64(1080), "fullHeight": float64(1920),
			"spec": []any{
				map[string]any{"fileFormat": "low", "fileSize": float64(11 * mb), "width": float64(720), "height": float64(1280), "bitRate": float64(100)},
				map[string]any{"fileFormat": "high", "fileSize": float64(40 * mb), "bitRate": float64(400)},
				map[string]any{"fileFormat": "unknown", "bitRate": float64(200)},
				map[string]any{"fileFormat": "bad&format=x", "fileSize": float64(90 * mb)},
				map[string]any{"fileFormat": "high", "fileSize": float64(90 * mb)},
			},
		},
	}
	options := buildBrowseDownloadOptions(data, source, 90*mb)
	if len(options) != 4 {
		t.Fatalf("expected four choices, got %+v", options)
	}
	if options[0].FileFormat != "original" || options[0].Size != 94*mb || options[0].Resolution != "1080x1920" || options[0].VideoURL != "https://example.test/full?sign=original%2Fkey" {
		t.Fatalf("bad original: %+v", options[0])
	}
	if options[1].FileFormat != "high" || options[1].Size != 40*mb || options[2].FileFormat != "unknown" || options[2].Size != 0 || options[3].FileFormat != "low" || options[3].Size != 11*mb || options[3].Resolution != "720x1280" {
		t.Fatalf("wrong rendition sizes/order: %+v", options)
	}
	if options[3].VideoURL != source+"&X-snsvideoflag=low" {
		t.Fatalf("query altered: %s", options[3].VideoURL)
	}
	// Queue persists normalized URLs; no explicit format is required to
	// recover mode when the queue starts the batch worker later.
	_, mode := NormalizeDownloadURL(options[3].VideoURL, "")
	if mode != downloadVideoModeSpecific {
		t.Fatal("selected rendition lost its mode")
	}
	if err := validateOriginalDownloadSize(mode, options[3].Size, 11*mb); err != nil {
		t.Fatal(err)
	}
	_, original := NormalizeDownloadURL(options[0].VideoURL, "")
	if err := validateOriginalDownloadSize(original, 9476*mb/100, 1108*mb/100); err == nil {
		t.Fatal("original rejection was weakened")
	}
	delete(data["media"].(map[string]any), "fullUrl")
	options = buildBrowseDownloadOptions(data, source, 90*mb)
	if len(options) != 3 || options[0].FileFormat != "high" {
		t.Fatalf("no original should choose highest reported spec: %+v", options)
	}
	if options := buildBrowseDownloadOptions(map[string]any{}, source, 94*mb); len(options) != 0 {
		t.Fatal("legacy metadata must not invent another format")
	}
	if options := buildBrowseDownloadOptions(map[string]any{"type": "picture", "media": data["media"]}, source, 94*mb); len(options) != 0 {
		t.Fatal("picture records must not receive video choices")
	}
}
