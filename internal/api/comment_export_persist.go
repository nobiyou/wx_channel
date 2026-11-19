package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"wx_channel/internal/utils"
)

const (
	commentExportCheckpointSuffix = ".partial.json"
	maxCommentExportFileBytes     = 5 * 1024 * 1024
	maxCommentExportFileRecords   = 1000
)

type commentExportPersistence struct {
	saveDir         string
	savePath        string
	relativePath    string
	savedAt         string
	checkpointParts *commentExportParts
	fileCount       int
	partitioned     bool
}

func newCommentExportPersistence(downloadsDir string, req ExportFeedCommentsRequest) (*commentExportPersistence, error) {
	saveDir := filepath.Join(downloadsDir, "comment_data", time.Now().Format("2006-01-02"))
	if err := utils.EnsureDir(saveDir); err != nil {
		return nil, err
	}

	base := utils.CleanFilename(req.Title)
	if base == "" {
		base = "comments_" + utils.CleanFilename(req.ObjectID)
	}
	base = strings.TrimSuffix(utils.EnsureExtension(base, ".json"), ".json")
	savedAt := time.Now().Format(time.RFC3339)
	initial := buildCommentExportFile(req, nil, 0, 0, "finderGetCommentList.partial")
	initial.SavedAt = savedAt
	initialData, err := json.Marshal(initial)
	if err != nil {
		return nil, err
	}
	// Leave room for part metadata, including in a later partition manifest.
	if len(initialData)+1024 > maxCommentExportFileBytes {
		return nil, fmt.Errorf("comment export metadata exceeds the %d-byte file limit", maxCommentExportFileBytes)
	}
	for attempt := 0; attempt < 1000; attempt++ {
		marker := ""
		if attempt > 0 {
			marker = fmt.Sprintf("(%d)", attempt)
		}
		// Reserve path space for the longer checkpoint suffix on Windows.
		suffix := marker + ".json" + strings.TrimSuffix(commentExportCheckpointSuffix, ".json")
		name := utils.FitFilenameToDirectory(saveDir, base+suffix+".json", suffix)
		checkpointPath := filepath.Join(saveDir, name)
		savePath := strings.TrimSuffix(checkpointPath, commentExportCheckpointSuffix)
		if _, err := os.Lstat(savePath); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return nil, err
		}
		// A valid empty checkpoint reserves unfinished exports across jobs.
		file, err := os.OpenFile(checkpointPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if os.IsExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		_, writeErr := file.Write(initialData)
		closeErr := file.Close()
		if err := errors.Join(writeErr, closeErr); err != nil {
			return nil, errors.Join(err, removeCommentExportFile(checkpointPath))
		}
		if _, err := os.Lstat(savePath); err == nil {
			if err := removeCommentExportFile(checkpointPath); err != nil {
				return nil, err
			}
			continue
		} else if !os.IsNotExist(err) {
			return nil, errors.Join(err, removeCommentExportFile(checkpointPath))
		}
		relativePath, err := filepath.Rel(downloadsDir, savePath)
		if err != nil {
			return nil, errors.Join(err, removeCommentExportFile(checkpointPath))
		}
		return &commentExportPersistence{saveDir: saveDir, savePath: savePath, relativePath: relativePath, savedAt: savedAt}, nil
	}
	return nil, errors.New("could not reserve a unique comment export filename")
}

func (p *commentExportPersistence) SaveCheckpoint(req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount, replyCount int, source string) error {
	parts, _, err := p.writeSnapshot(p.savePath+commentExportCheckpointSuffix, req, comments, reportedCount, replyCount, source, false)
	if err != nil {
		return err
	}
	previous := p.checkpointParts
	p.checkpointParts = parts
	return previous.cleanup()
}

func (p *commentExportPersistence) Finalize(req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount, replyCount int, source string) (string, string, error) {
	parts, count, err := p.writeSnapshot(p.savePath, req, comments, reportedCount, replyCount, source, true)
	if err != nil {
		return "", "", err
	}
	p.fileCount = count
	p.partitioned = parts != nil
	if err := removeCommentExportFile(p.savePath + commentExportCheckpointSuffix); err != nil {
		return "", "", err
	}
	if err := p.checkpointParts.cleanup(); err != nil {
		return "", "", err
	}
	p.checkpointParts = nil
	return p.savePath, p.relativePath, nil
}

func (p *commentExportPersistence) writeSnapshot(path string, req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount, replyCount int, source string, completed bool) (*commentExportParts, int, error) {
	data, fits, err := p.singleFileSnapshot(req, comments, reportedCount, replyCount, source)
	if err != nil {
		return nil, 0, err
	}
	if fits {
		return nil, 1, writeBoundedCommentJSON(path, data)
	}
	parts, index, err := p.partitionSnapshot(req, comments, reportedCount, source, completed)
	if err != nil {
		return nil, 0, err
	}
	data, err = json.MarshalIndent(index, "", "  ")
	if err == nil {
		err = writeBoundedCommentJSON(path, data)
	}
	if err != nil {
		return nil, 0, errors.Join(err, parts.cleanup())
	}
	return parts, parts.count, nil
}

func buildCommentExportFile(req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount, replyCount int, source string) commentExportFile {
	return commentExportFile{
		ObjectID:             req.ObjectID,
		ObjectNonceID:        req.NonceID,
		Title:                req.Title,
		Author:               req.Author,
		CommentInfo:          formatCommentsForExport(comments),
		CountInfo:            feedCommentExportCountInfo{CommentCount: len(comments)},
		LastBuffer:           "",
		UpContinueFlag:       0,
		DownContinueFlag:     0,
		OriginalCommentCount: reportedCount,
		SavedAt:              time.Now().Format(time.RFC3339),
		Source:               source,
	}
}

// Replace the old snapshot only after its bounded replacement has been closed.
func writeBoundedCommentJSON(savePath string, data []byte) (result error) {
	if len(data) > maxCommentExportFileBytes {
		return fmt.Errorf("comment JSON exceeds the %d-byte file limit", maxCommentExportFileBytes)
	}
	file, err := os.CreateTemp(filepath.Dir(savePath), ".comment-export-*.tmp")
	if err != nil {
		return err
	}
	tempPath := file.Name()
	defer func() { result = errors.Join(result, removeCommentExportFile(tempPath)) }()
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Sync()
	}
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(tempPath, savePath)
}

func removeCommentExportFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}
