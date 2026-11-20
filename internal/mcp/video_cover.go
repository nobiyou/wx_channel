package mcpserver

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"
	"wx_channel/internal/database"
	"wx_channel/internal/utils"
)

// DownloadCover uses the same app-owned engine and path boundary as videos.
// Images never use video decryption or alter the video's completion record.
func (d *LocalVideoDownloader) DownloadCover(ctx context.Context, record database.BrowseRecord, force bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d == nil || d.engine == nil {
		return errors.New("cover downloader unavailable")
	}
	if !isDownloadableStoredURL(record.CoverURL) {
		return errors.New("page cover URL unavailable")
	}
	if err := os.MkdirAll(d.downloadsDir, 0755); err != nil {
		return errors.New("cannot prepare cover downloads directory")
	}
	dir := filepath.Join(d.downloadsDir, utils.CleanFolderName(record.Author))
	if err := d.ensureDirectoryInsideDownloads(dir); err != nil {
		return errors.New("cover target is outside downloads directory")
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		return errors.New("cannot prepare cover author directory")
	}
	title := record.Title
	if title == "" {
		title = "cover_" + record.ID
	}
	target := utils.BuildDownloadFilePath(dir, utils.EnsureExtension(utils.CleanFilenameForDownload(title), ".jpg"), "")
	if !force {
		if _, info, ok := d.existingLocalFile(target); ok && info.Size() > 0 {
			return nil
		}
	}
	temporary := utils.BuildTempDownloadPath(target, record.ID)
	_ = os.Remove(temporary)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	path, err := d.engine.DownloadSync(ctx, record.CoverURL, temporary, 1, map[string]string{"Origin": "https://channels.weixin.qq.com"}, d.onProgress)
	if err != nil {
		d.removeDownloadArtifact(path, temporary)
		return errors.New("cover download failed")
	}
	if path == "" {
		path = temporary
	}
	safe, info, ok := d.existingLocalFile(path)
	if !ok || info.Size() == 0 {
		d.removeDownloadArtifact(path, temporary)
		return errors.New("downloaded cover is unavailable")
	}
	if _, err = utils.MoveFileToAvailablePathWithSuffix(safe, target, ""); err != nil {
		d.removeDownloadArtifact(safe, temporary)
		return errors.New("cannot store downloaded cover")
	}
	return nil
}
