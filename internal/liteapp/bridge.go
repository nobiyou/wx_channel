package liteapp

import (
	"bufio"
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"time"

	"wx_channel/internal/assets"
	"wx_channel/internal/database"
)

//go:embed page.js
var pageSource []byte

//go:embed route.js
var routeSource []byte

//go:embed batch.js
var batchPageSource []byte

func pageScript() []byte {
	batch := bytes.Replace(batchPageSource, []byte("/*__WX_DOWNLOAD_JS__*/"), assets.DownloadJS, 1)
	batch = bytes.Replace(batch, []byte("/*__WX_BATCH_DOWNLOAD_JS__*/"), assets.BatchDownloadJS, 1)
	return bytes.Join([][]byte{assets.DownloadUIJS, batch, commentPageSource, pageSource}, []byte("\n"))
}

//go:embed search.js
var searchPageSource []byte

//go:embed comments.js
var commentPageSource []byte

type PageDownload struct {
	OnProgress      func(float64, int64, int64) `json:"-"`
	OnPrepared      func(DownloadLogInfo)       `json:"-"`
	Action          string                      `json:"action,omitempty"`
	FileFormat      string                      `json:"file_format,omitempty"`
	RequestID       string                      `json:"request_id"`
	RecordID        string                      `json:"record_id"`
	Raw             string                      `json:"raw"`
	ForceRedownload bool                        `json:"force_redownload,omitempty"`
	Cancel          bool                        `json:"cancel,omitempty"`
	SourceURL       string                      `json:"source_url,omitempty"`
}

type Options struct {
	DLL string
}

// Status contains no raw responses, URLs, tokens, keys, or current-video claim.
type Status struct {
	State            string `json:"state"`
	PID              int    `json:"pid,omitempty"`
	Responses        int    `json:"responses"`
	Records          int    `json:"records"`
	LastCaptureAt    string `json:"last_capture_at,omitempty"`
	ReadFailures     int    `json:"read_failures"`
	PageButtons      int    `json:"page_buttons"`
	PageCandidates   int    `json:"page_candidates"`
	PageExecutions   int    `json:"page_executions"`
	PageReadFailures int    `json:"page_read_failures"`
	SearchReady      bool   `json:"search_ready"`
	SearchPages      int    `json:"search_pages"`
	CommentsReady    bool   `json:"comments_ready"`
	CommentPages     int    `json:"comment_pages"`
	UserPageReady    bool   `json:"userpage_ready"`
	UserPages        int    `json:"user_pages"`
	DetailReady      bool   `json:"detail_ready"`
	DetailPages      int    `json:"detail_pages"`
}

type Bridge struct {
	options  Options
	accept   func(string, time.Time) (int, error)
	record   func(pageActivity, time.Time) (*database.BrowseRecord, bool, error)
	mu       sync.RWMutex
	status   Status
	pageSeen time.Time

	statusLogMu      sync.Mutex
	statusLog        statusReporter
	statusMonitoring bool
	download         func(context.Context, PageDownload) error
	pageRequest      func(PageDownload)
	search           *searchCalls
}

// SetActivityRecorder connects active video playback notifications to the browse store.
func (b *Bridge) SetActivityRecorder(record func(pageActivity, time.Time) (*database.BrowseRecord, bool, error)) {
	b.record = record
}

// SetPageDownloader enables page controls only when the app owns a downloader.
// Call before Run; no extra HTTP endpoint, credentials or global setting is used.
func (b *Bridge) SetPageDownloader(download func(context.Context, PageDownload) error) {
	b.download = download
}

func New(options Options, accept func(string, time.Time) (int, error)) *Bridge {
	state := "disabled"
	if options.DLL != "" {
		state = "starting"
	}
	return &Bridge{options: options, accept: accept, status: Status{State: state}, search: &searchCalls{}}
}

func (b *Bridge) Snapshot() Status {
	b.mu.RLock()
	status := b.status
	if !b.pageSeen.IsZero() && time.Since(b.pageSeen) >= 10*time.Second {
		status.PageButtons = 0
	}
	b.mu.RUnlock()
	status.SearchReady, status.SearchPages = b.search.available(callSearch)
	status.CommentsReady, status.CommentPages = b.search.available(callComments)
	status.UserPageReady, status.UserPages = b.search.available(callUserPage)
	status.DetailReady, status.DetailPages = b.search.available(callDetail)
	return status
}
func (b *Bridge) state(state string) {
	b.mu.Lock()
	b.status.State = state
	if state != "ready" {
		b.status.PageButtons = 0
	}
	b.mu.Unlock()
	b.reportStatus()
}

// Run owns the native DLL session and any extracted payload until shutdown.
func (b *Bridge) Run(ctx context.Context) (result error) {
	if b.options.DLL == "" {
		return nil
	}
	stopStatus := b.startStatusMonitor()
	defer stopStatus()
	if runtime.GOOS != "windows" {
		b.state("unsupported_platform")
		return errors.New("LiteApp capture requires Windows x64")
	}
	dll := b.options.DLL
	if dll == "embedded" {
		var cleanup func() error
		dll, cleanup, result = extractBundledDLL()
		if result != nil {
			b.state("helper_failed")
			return result
		}
		defer func() {
			// A retained module can still be referenced by browser threads.
			if errors.Is(result, errNativeRetained) {
				return
			}
			if err := cleanup(); err != nil {
				b.state("helper_failed")
				result = errors.Join(result, err)
			}
		}()
	}
	if !filepath.IsAbs(dll) {
		b.state("invalid_options")
		return errors.New("LiteApp capture requires an absolute DLL path")
	}
	if info, err := os.Stat(dll); err != nil || !info.Mode().IsRegular() {
		b.state("invalid_options")
		return errors.New("LiteApp native DLL is unavailable")
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	controls := make(chan []byte, 64)
	send := func(value any) error {
		raw, err := json.Marshal(value)
		if err != nil {
			return err
		}
		select {
		case <-runCtx.Done():
			return runCtx.Err()
		case controls <- raw:
			return nil
		default:
			return errors.New("native LiteApp control queue is full")
		}
	}
	b.search.start(send)
	defer b.search.stop()
	deliveryErrors := make(chan error, 1)
	deliver := func(value any) {
		if err := send(value); err != nil && runCtx.Err() == nil {
			select {
			case deliveryErrors <- err:
			default:
			}
			cancel()
		}
	}
	downloads := newPageDownloads(runCtx, b.download, func(id, state string) {
		deliver(nativeAck{RequestID: id, State: state})
	})
	downloads.progress = func(id string, progress DownloadProgress) {
		deliver(nativeAck{RequestID: id, State: "progress", Progress: &progress})
	}
	comments := newPageDownloads(runCtx, b.download, downloads.reply)
	comments.timeout = 30 * time.Minute
	b.pageRequest = func(request PageDownload) {
		if request.Action == "comments" {
			comments.accept(request)
		} else {
			downloads.accept(request)
		}
	}
	err := runNativeTransport(runCtx, dll, b.download != nil, controls, func(event any) error {
		raw, err := json.Marshal(event)
		if err != nil {
			return errors.New("encode native LiteApp event failed")
		}
		return b.consumeEvent(raw)
	})
	cancel()
	downloads.wg.Wait()
	comments.wg.Wait()
	if errors.Is(err, errNativeRetained) {
		b.state("unload_deferred")
		return err
	}
	if ctx.Err() != nil {
		b.state("stopped")
		return nil
	}
	if err != nil {
		b.state("capture_failed")
		return err
	}
	select {
	case err := <-deliveryErrors:
		b.state("capture_failed")
		return err
	default:
	}
	b.state("stopped")
	return nil
}

func (b *Bridge) consume(input io.Reader) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64<<10), 16<<20)
	for scanner.Scan() {
		if err := b.consumeEvent(scanner.Bytes()); err != nil {
			return err
		}
	}
	if scanner.Err() != nil {
		return errors.New("LiteApp response pipe failed")
	}
	return nil
}

func (b *Bridge) consumeEvent(raw []byte) error {
	var event struct {
		Kind            string        `json:"kind"`
		PID             int           `json:"pid"`
		Raw             string        `json:"raw"`
		ObservedAt      string        `json:"observed_at"`
		ReadFailures    int           `json:"read_failures"`
		Mounted         int           `json:"mounted"`
		RequestID       string        `json:"request_id"`
		RecordID        string        `json:"record_id"`
		Candidates      int           `json:"candidates"`
		Executions      int           `json:"executions"`
		SearchReady     int           `json:"search_ready"`
		CommentsReady   int           `json:"comments_ready"`
		UserPageReady   int           `json:"userpage_ready"`
		DetailReady     int           `json:"detail_ready"`
		Error           string        `json:"error"`
		ForceRedownload bool          `json:"force_redownload"`
		Cancel          bool          `json:"cancel"`
		SourceURL       string        `json:"source_url"`
		Action          string        `json:"action"`
		FileFormat      string        `json:"file_format"`
		Activity        *pageActivity `json:"activity"`
	}
	if json.Unmarshal(raw, &event) != nil {
		return errors.New("invalid LiteApp helper protocol")
	}
	if event.Kind == "response" {
		stamp, err := time.Parse(time.RFC3339Nano, event.ObservedAt)
		if err != nil || stamp.IsZero() || stamp.After(time.Now().Add(time.Minute)) || len(event.Raw) > maxResponseBytes {
			return errors.New("invalid LiteApp response envelope")
		}
		count, err := b.accept(event.Raw, stamp)
		if err != nil {
			return errors.New("LiteApp response could not be saved")
		}
		b.mu.Lock()
		b.status.Responses++
		b.status.Records += count
		if count > 0 {
			b.status.LastCaptureAt = stamp.UTC().Format(time.RFC3339Nano)
		}
		b.mu.Unlock()
		return nil
	}
	if event.Kind == "page_download" {
		if event.RequestID == "" || len(event.RequestID) > 100 || event.RecordID == "" || len(event.RecordID) > 32 || len(event.Raw) > 65536 || len(event.SourceURL) > 2048 || len(event.FileFormat) > 64 || (event.Action != "" && event.Action != "video" && event.Action != "cover" && event.Action != "comments") {
			return errors.New("invalid LiteApp page request")
		}
		if b.pageRequest != nil {
			b.pageRequest(PageDownload{RequestID: event.RequestID, RecordID: event.RecordID, Raw: event.Raw, ForceRedownload: event.ForceRedownload, Cancel: event.Cancel, SourceURL: event.SourceURL, Action: event.Action, FileFormat: event.FileFormat})
		}
		return nil
	}
	if event.Kind == "page_activity" {
		if event.Activity == nil {
			return errors.New("missing LiteApp page activity")
		}
		activity, err := normalizePageActivity(*event.Activity)
		if err != nil {
			return err
		}
		logPageActivity(activity)
		if b.record != nil && activity.RecordID != "" {
			if record, isNew, err := b.record(activity, time.Now()); err == nil && record != nil {
				b.mu.Lock()
				if isNew {
					b.status.Records++
				}
				b.status.LastCaptureAt = time.Now().UTC().Format(time.RFC3339Nano)
				b.mu.Unlock()
			}
		}
		return nil
	}
	if event.Kind == "search_response" {
		b.search.complete(event.RequestID, event.Raw, event.Error)
		return nil
	}
	if event.Kind == "page_health" {
		b.search.health(event.SearchReady, event.CommentsReady, event.UserPageReady, event.DetailReady)
	}
	if event.Kind != "ready" && (event.Kind == "detached" || event.Kind == "attach_failed" || event.Kind == "agent_error" || event.Kind == "capture_overflow" || event.Kind == "stopped" || event.Kind == "unsupported_runtime" || event.Kind == "unload_deferred") {
		b.search.health(0, 0, 0, 0)
	}
	b.mu.Lock()
	switch event.Kind {
	case "starting", "waiting_process", "waiting_restart", "attaching", "ready", "detached", "unsupported_runtime", "attach_failed", "dependency_unavailable", "agent_error", "helper_failed", "capture_overflow", "stopped", "unload_deferred":
		b.status.State = event.Kind
		b.status.PID = event.PID
		if event.Kind != "ready" {
			b.status.PageButtons = 0
		}
	case "health":
		b.status.ReadFailures = event.ReadFailures
	case "page_health":
		b.pageSeen = time.Now()
		b.status.PageButtons = event.Mounted
		b.status.PageCandidates = event.Candidates
		b.status.PageExecutions = event.Executions
		b.status.PageReadFailures = event.ReadFailures
	default:
		b.mu.Unlock()
		return errors.New("unknown LiteApp helper event")
	}
	b.mu.Unlock()
	b.reportStatus()
	return nil
}
