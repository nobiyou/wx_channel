package liteapp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"

	"wx_channel/internal/utils"
)

type terminalNotice struct {
	warn    bool
	message string
}

func (n terminalNotice) write() {
	if n.warn {
		utils.Warn("%s", n.message)
	} else {
		utils.Info("%s", n.message)
	}
}

// Compare capability/connection transitions, never the changing capture counters.
type statusReporter struct {
	seen     bool
	previous Status
}

func (r *statusReporter) update(status Status) []terminalNotice {
	status.PageButtons = boolCount(status.State == "ready" && status.PageButtons > 0)
	status.SearchReady = status.State == "ready" && status.SearchReady
	status.CommentsReady = status.State == "ready" && status.CommentsReady
	previous := r.previous
	var notices []terminalNotice
	if !r.seen || status.State != previous.State || (status.State == "ready" && status.PID != previous.PID) {
		var notice terminalNotice
		switch status.State {
		case "starting":
			notice.message = "[LiteApp] 正在启动微信连接"
		case "waiting_process":
			notice.message = "[LiteApp] 等待微信视频号进程，请从微信打开视频号"
		case "waiting_restart":
			notice.message = "[LiteApp] 等待微信进程重新启动"
		case "attaching":
			notice.message = "[LiteApp] 正在连接微信"
		case "ready":
			notice.message = fmt.Sprintf("[LiteApp] 已连接微信 | PID=%d", status.PID)
		case "detached":
			notice = terminalNotice{true, "[LiteApp] 微信连接已断开，等待重新连接"}
		case "unsupported_runtime":
			notice = terminalNotice{true, "[LiteApp] 当前微信LiteApp组件(flue.dll)版本未适配，原生采集不可用 (请升级微信到最新版或使用旧版微信代理采集)"}
		case "unsupported_platform":
			notice = terminalNotice{true, "[LiteApp] 当前系统平台不受支持，原生采集不可用"}
		case "attach_failed":
			notice = terminalNotice{true, "[LiteApp] 微信连接失败或已中断，等待重试"}
		case "stopped":
			notice.message = "[LiteApp] 微信采集连接已停止"
		case "unload_deferred":
			notice = terminalNotice{true, "[LiteApp] 采集已停止，原生模块等待微信退出后释放"}
		case "dependency_unavailable", "agent_error", "helper_failed", "capture_overflow", "capture_failed", "invalid_options":
			notice = terminalNotice{true, "[LiteApp] 采集连接异常，页面和 API 暂不可用"}
		}
		if notice.message != "" {
			notices = append(notices, notice)
		}
	}
	connected := status.State == "ready" && (!r.seen || previous.State != "ready")
	if connected || status.PageButtons != previous.PageButtons {
		message := "[LiteApp] 等待视频号页面连接，请保持视频号页面打开"
		if status.PageButtons > 0 {
			message = "[LiteApp] 视频号页面已连接，下载控件已挂载"
		} else if previous.PageButtons > 0 {
			message = "[LiteApp] 视频号页面连接已失效，等待页面恢复"
		}
		notices = append(notices, terminalNotice{message: message})
	}
	for _, capability := range []struct {
		name            string
		ready, wasReady bool
	}{{"搜索", status.SearchReady, previous.SearchReady}, {"评论", status.CommentsReady, previous.CommentsReady}} {
		if connected || capability.ready != capability.wasReady {
			message := "能力未就绪，等待页面初始化"
			if capability.ready {
				message = "能力已就绪"
			} else if capability.wasReady {
				message = "能力已失效，等待页面恢复"
			}
			notices = append(notices, terminalNotice{message: fmt.Sprintf("[LiteApp] %s API %s", capability.name, message)})
		}
	}
	r.seen, r.previous = true, status
	return notices
}

func boolCount(value bool) int {
	if value {
		return 1
	}
	return 0
}

func (b *Bridge) reportStatus() {
	b.statusLogMu.Lock()
	defer b.statusLogMu.Unlock()
	if b.statusMonitoring {
		for _, notice := range b.statusLog.update(b.Snapshot()) {
			notice.write()
		}
	}
}

// Events report immediately; the timer also observes health leases expiring
// without another event. Stop joins this goroutine and reports the final state.
func (b *Bridge) startStatusMonitor() func() {
	b.statusLogMu.Lock()
	b.statusMonitoring = true
	b.statusLogMu.Unlock()
	b.reportStatus()
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				b.reportStatus()
			case <-stop:
				b.reportStatus()
				return
			}
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() { close(stop) })
		<-done
		b.statusLogMu.Lock()
		b.statusMonitoring = false
		b.statusLogMu.Unlock()
	}
}

// This summary deliberately omits query text, cursors, API payloads and error
// messages supplied by WeChat. Logging must not change the returned response.
func searchResultNotice(request SearchRequest, raw json.RawMessage, err error, elapsed time.Duration) terminalNotice {
	kind := "视频搜索"
	if request.Type == 1 {
		kind = "账号搜索"
	}
	prefix := fmt.Sprintf("[LiteApp API] %s", kind)
	failure := ""
	if err != nil {
		switch {
		case errors.Is(err, ErrSearchUnavailable):
			failure = "能力未就绪或已失效"
		case errors.Is(err, context.DeadlineExceeded):
			failure = "请求超时"
		case errors.Is(err, context.Canceled):
			failure = "请求已取消"
		default:
			failure = "通道调用失败"
		}
	} else {
		var response struct {
			ErrCode *int `json:"errCode"`
			Data    *struct {
				BaseResponse struct{ Ret *int }
				InfoList     []json.RawMessage `json:"infoList"`
				ObjectList   []json.RawMessage `json:"objectList"`
			} `json:"data"`
		}
		if json.Unmarshal(raw, &response) != nil || response.ErrCode == nil {
			failure = "无法确认业务状态"
		} else if *response.ErrCode != 0 {
			failure = fmt.Sprintf("微信错误码 %d", *response.ErrCode)
		} else if response.Data == nil {
			failure = "无法确认业务状态"
		} else if ret := response.Data.BaseResponse.Ret; ret != nil && *ret != 0 {
			failure = fmt.Sprintf("微信返回码 %d", *ret)
		} else {
			count := len(response.Data.ObjectList)
			if request.Type == 1 {
				count = len(response.Data.InfoList)
			}
			return terminalNotice{message: fmt.Sprintf("%s | 调用成功 | 本页 %d 条 | 耗时 %s", prefix, count, elapsed.Round(time.Millisecond))}
		}
	}
	return terminalNotice{true, fmt.Sprintf("%s | 调用未成功 | %s | 耗时 %s", prefix, failure, elapsed.Round(time.Millisecond))}
}
