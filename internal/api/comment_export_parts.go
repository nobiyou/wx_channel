package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

const commentExportPartPattern = "part-%06d.json"

type commentExportParts struct {
	dir   string
	count int
}

type commentExportPartsIndex struct {
	Format            string `json:"format"`
	ObjectID          string `json:"objectId"`
	ObjectNonceID     string `json:"objectNonceId"`
	Title             string `json:"title"`
	Author            string `json:"author"`
	Completed         bool   `json:"completed"`
	PartDirectory     string `json:"partDirectory"`
	PartPattern       string `json:"partPattern"`
	PartCount         int    `json:"partCount"`
	TopLevelCount     int    `json:"topLevelCount"`
	ReplyCount        int    `json:"replyCount"`
	TotalCount        int    `json:"totalCount"`
	OriginalCount     int    `json:"originalCommentCount"`
	MaxFileBytes      int    `json:"maxFileBytes"`
	MaxRecordsPerFile int    `json:"maxRecordsPerFile"`
	ReplyLayout       string `json:"replyLayout"`
	SavedAt           string `json:"savedAt"`
	Source            string `json:"source"`
}

// Only files created for this snapshot are removed, without recursive deletion.
func (p *commentExportParts) cleanup() error {
	if p == nil {
		return nil
	}
	var result error
	for part := 1; part <= p.count; part++ {
		result = errors.Join(result, removeCommentExportFile(filepath.Join(p.dir, fmt.Sprintf(commentExportPartPattern, part))))
	}
	return errors.Join(result, removeCommentExportFile(p.dir))
}

var errCommentSnapshotNeedsParts = errors.New("comment snapshot needs parts")

// Probe record-by-record so a large tree never becomes one giant JSON buffer.
func (p *commentExportPersistence) singleFileSnapshot(req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount, replyCount int, source string) ([]byte, bool, error) {
	metadata := buildCommentExportFile(req, nil, reportedCount, replyCount, source)
	metadata.SavedAt = p.savedAt
	header, err := json.Marshal(metadata)
	if err != nil {
		return nil, false, err
	}
	count, size := 0, len(header)+128
	err = walkCommentExport(comments, "", false, func(entry formattedCommentEntry, _ string, _ bool) error {
		count++
		if count > maxCommentExportFileRecords {
			return errCommentSnapshotNeedsParts
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		size += len(data) + 1
		if size > maxCommentExportFileBytes {
			return errCommentSnapshotNeedsParts
		}
		return nil
	})
	if errors.Is(err, errCommentSnapshotNeedsParts) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	payload := buildCommentExportFile(req, comments, reportedCount, replyCount, source)
	payload.SavedAt = p.savedAt
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, false, err
	}
	return data, len(data) <= maxCommentExportFileBytes, nil
}

func walkCommentExport(comments []map[string]interface{}, rootID string, reply bool, visit func(formattedCommentEntry, string, bool) error) error {
	for _, comment := range comments {
		entry := formatCommentEntryFields(comment)
		if err := visit(entry, rootID, reply); err != nil {
			return err
		}
		parent := rootID
		if !reply {
			parent = entry.CommentID
		}
		if err := walkCommentExport(extractReplyMaps(comment["levelTwoComment"]), parent, true, visit); err != nil {
			return err
		}
	}
	return nil
}

type encodedCommentPart struct {
	commentExportFile
	CommentInfo []json.RawMessage `json:"commentInfo"`
}

func (p *commentExportPersistence) partitionSnapshot(req ExportFeedCommentsRequest, comments []map[string]interface{}, reportedCount int, source string, completed bool) (parts *commentExportParts, index commentExportPartsIndex, result error) {
	dir, err := os.MkdirTemp(p.saveDir, "comment-parts-")
	if err != nil {
		return nil, index, err
	}
	parts = &commentExportParts{dir: dir}
	defer func() {
		if result != nil {
			result = errors.Join(result, parts.cleanup())
		}
	}()
	metadata := buildCommentExportFile(req, nil, reportedCount, 0, source)
	metadata.SavedAt, metadata.Format = p.savedAt, "wx-channel-comments-part-v1"
	index = commentExportPartsIndex{
		Format: "wx-channel-comments-parts-v1", ObjectID: req.ObjectID, ObjectNonceID: req.NonceID, Title: req.Title, Author: req.Author,
		Completed: completed, PartDirectory: filepath.Base(dir), PartPattern: commentExportPartPattern,
		OriginalCount: reportedCount, MaxFileBytes: maxCommentExportFileBytes, MaxRecordsPerFile: maxCommentExportFileRecords,
		ReplyLayout: "flat; replies reference their top-level comment by rootCommentId", SavedAt: p.savedAt, Source: source,
	}
	var records []json.RawMessage
	size, roots := 0, 0
	budget := func() (int, error) {
		header := metadata
		header.PartIndex, header.RecordCount = parts.count+1, maxCommentExportFileRecords
		header.CountInfo.CommentCount = maxCommentExportFileRecords
		data, err := json.Marshal(encodedCommentPart{header, []json.RawMessage{}})
		return len(data) + 128, err
	}
	headerBytes, err := budget()
	if err != nil {
		return parts, index, err
	}
	flush := func() error {
		if len(records) == 0 {
			return nil
		}
		header := metadata
		header.PartIndex, header.RecordCount, header.CountInfo.CommentCount = parts.count+1, len(records), roots
		data, err := json.Marshal(encodedCommentPart{header, records})
		if err != nil {
			return err
		}
		path := filepath.Join(dir, fmt.Sprintf(commentExportPartPattern, parts.count+1))
		if err := writeBoundedCommentJSON(path, data); err != nil {
			return err
		}
		parts.count++
		records, size, roots = nil, 0, 0
		headerBytes, err = budget()
		return err
	}
	err = walkCommentExport(comments, "", false, func(entry formattedCommentEntry, rootID string, reply bool) error {
		if reply {
			if rootID == "" {
				return errors.New("cannot partition replies without a root comment ID")
			}
			entry.RootCommentID = rootID
		}
		data, err := json.Marshal(entry)
		if err != nil {
			return err
		}
		if len(data)+headerBytes > maxCommentExportFileBytes {
			return fmt.Errorf("comment %q cannot fit within the %d-byte JSON file limit", entry.CommentID, maxCommentExportFileBytes)
		}
		if len(records) >= maxCommentExportFileRecords || size+len(data)+1+headerBytes > maxCommentExportFileBytes {
			if err := flush(); err != nil {
				return err
			}
		}
		records = append(records, data)
		size += len(data) + 1
		if reply {
			index.ReplyCount++
		} else {
			roots++
			index.TopLevelCount++
		}
		index.TotalCount++
		return nil
	})
	if err != nil {
		return parts, index, err
	}
	if err := flush(); err != nil {
		return parts, index, err
	}
	index.PartCount = parts.count
	return parts, index, nil
}
