package liteapp

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

//go:embed page_runtime.js
var pageRuntimeSource string

type nativeCommand struct {
	Kind       uint32
	Page, Call uint64
	Code       string
}
type nativeWireEvent struct {
	Kind         string   `json:"kind"`
	Raw          string   `json:"raw,omitempty"`
	PID          int      `json:"pid,omitempty"`
	Pages        []string `json:"pages,omitempty"`
	Call         uint64   `json:"call,omitempty"`
	ReadFailures int      `json:"read_failures,omitempty"`
}
type nativeAck struct {
	RequestID string            `json:"request_id"`
	State     string            `json:"state"`
	Progress  *DownloadProgress `json:"progress,omitempty"`
}
type nativePage struct {
	due, searchSeen     time.Time
	active, searchReady bool
	commentsReady       bool
	userPageReady       bool
	detailReady         bool
	activityKey         string
	cancelled           []string
}
type nativePageCall struct {
	page uint64
	at   time.Time
	acks []nativeAck
}
type nativeSearchJob struct {
	command  searchCommand
	deadline time.Time
	page     uint64
}
type nativePages struct {
	token             string
	buttons, stopping bool
	write             func(nativeCommand) error
	emit              func(any) error
	pages             map[uint64]*nativePage
	calls             map[uint64]nativePageCall
	acks              map[string]nativeAck
	searches          map[string]*nativeSearchJob
	sequence          uint64
	lastHealth        time.Time
	failures          int
}

func newNativePages(token string, buttons bool, write func(nativeCommand) error, emit func(any) error) *nativePages {
	return &nativePages{token: token, buttons: buttons, write: write, emit: emit, pages: map[uint64]*nativePage{}, calls: map[uint64]nativePageCall{}, acks: map[string]nativeAck{}, searches: map[string]*nativeSearchJob{}}
}
func (p *nativePages) control(raw []byte, now time.Time) error {
	var value struct {
		searchCommand
		State    string            `json:"state"`
		Progress *DownloadProgress `json:"progress"`
	}
	if json.Unmarshal(raw, &value) != nil || value.RequestID == "" || len(value.RequestID) > 100 {
		return errors.New("invalid native LiteApp control")
	}
	switch value.Kind {
	case "search_request":
		if len(p.searches) >= 8 || !value.searchCommand.validRequest() || value.TimeoutMS <= 0 || value.TimeoutMS > 60000 {
			return errors.New("invalid native LiteApp search")
		}
		if _, exists := p.searches[value.RequestID]; !exists {
			p.searches[value.RequestID] = &nativeSearchJob{command: value.searchCommand, deadline: now.Add(time.Duration(value.TimeoutMS) * time.Millisecond)}
		}
		for _, page := range p.pages {
			if page.searchReady || page.commentsReady || page.userPageReady || page.detailReady {
				page.due = time.Time{}
			}
		}
	case "search_cancel":
		if job := p.searches[value.RequestID]; job != nil {
			if page := p.pages[job.page]; page != nil {
				page.cancelled = append(page.cancelled, value.RequestID)
				page.due = time.Time{}
			}
			delete(p.searches, value.RequestID)
		}
	case "":
		if !strings.Contains("|accepted|progress|completed|failed|busy|cancelled|", "|"+value.State+"|") || value.State == "" || (len(p.acks) >= 64 && p.acks[value.RequestID].RequestID == "") {
			return errors.New("invalid native LiteApp download receipt")
		}
		if (value.State == "progress" && (value.Progress == nil || !value.Progress.valid())) || (value.State != "progress" && value.Progress != nil) {
			return errors.New("invalid native LiteApp download progress")
		}
		previous := p.acks[value.RequestID]
		if (value.State == "accepted" || value.State == "progress") && previous.State != "" && previous.State != "accepted" && previous.State != "progress" {
			return nil
		}
		if value.State != "accepted" || previous.State != "progress" {
			p.acks[value.RequestID] = nativeAck{RequestID: value.RequestID, State: value.State, Progress: value.Progress}
		}
	default:
		return errors.New("unknown native LiteApp control")
	}
	return nil
}
func (p *nativePages) receive(event nativeWireEvent, now time.Time) error {
	switch event.Kind {
	case "api":
		if len(event.Raw) > maxResponseBytes {
			return errors.New("native LiteApp API response exceeds limit")
		}
		return p.emit(map[string]any{"kind": "response", "raw": event.Raw, "observed_at": now.UTC().Format(time.RFC3339Nano)})
	case "pages":
		if len(event.Pages) > 32 {
			return errors.New("native LiteApp page limit exceeded")
		}
		seen := map[uint64]bool{}
		for _, address := range event.Pages {
			id, err := strconv.ParseUint(address, 0, 64)
			if err != nil || id == 0 {
				return errors.New("invalid native LiteApp page")
			}
			seen[id] = true
			if p.pages[id] == nil {
				p.pages[id] = &nativePage{}
			}
		}
		for id := range p.pages {
			if !seen[id] {
				delete(p.pages, id)
			}
		}
	case "page_result":
		return p.result(event.Raw, now)
	case "page_invalid":
		if call, exists := p.calls[event.Call]; exists {
			delete(p.pages, call.page)
			delete(p.calls, event.Call)
		}
		return p.write(nativeCommand{Kind: 3, Call: event.Call})
	case "health":
		p.failures = event.ReadFailures
		return p.emit(event)
	case "ready", "attaching", "unsupported_runtime", "attach_failed", "stopped", "capture_overflow", "unload_deferred":
		return p.emit(event)
	default:
		return errors.New("unknown native LiteApp event")
	}
	return nil
}
func (p *nativePages) result(raw string, now time.Time) error {
	var reply struct {
		Token  string `json:"wxChannelPage"`
		Call   uint64 `json:"call"`
		Result struct {
			Mounted      bool           `json:"mounted"`
			Events       []PageDownload `json:"events"`
			Acknowledged []string       `json:"acknowledged"`
			Activity     *pageActivity  `json:"activity"`
			Search       struct {
				Ready         bool `json:"ready"`
				CommentsReady bool `json:"comments_ready"`
				UserPageReady bool `json:"userpage_ready"`
				DetailReady   bool `json:"detail_ready"`
				Responses     []struct {
					RequestID string `json:"request_id"`
					Raw       string `json:"raw"`
					Error     string `json:"error"`
				} `json:"responses"`
			} `json:"search"`
		} `json:"result"`
	}
	if len(raw) > 8<<20 || json.Unmarshal([]byte(raw), &reply) != nil {
		return errors.New("invalid native LiteApp page result")
	}
	call, exists := p.calls[reply.Call]
	if reply.Token != p.token || !exists {
		return nil
	}
	delete(p.calls, reply.Call)
	if err := p.write(nativeCommand{Kind: 3, Call: reply.Call}); err != nil {
		return err
	}
	if page := p.pages[call.page]; page != nil {
		page.active, page.searchReady, page.searchSeen = reply.Result.Mounted, reply.Result.Search.Ready, now
		page.commentsReady = reply.Result.Search.CommentsReady
		page.userPageReady = reply.Result.Search.UserPageReady
		page.detailReady = reply.Result.Search.DetailReady
		page.due = now.Add(15 * time.Second)
		if page.active || page.searchReady || page.commentsReady || page.userPageReady || page.detailReady {
			page.due = now.Add(700 * time.Millisecond)
		}
	}
	if len(reply.Result.Search.Responses) > 8 || len(reply.Result.Events) > 2 || len(reply.Result.Acknowledged) > 64 {
		return errors.New("native LiteApp result limits exceeded")
	}
	for _, response := range reply.Result.Search.Responses {
		job := p.searches[response.RequestID]
		if job == nil || job.page != call.page {
			continue
		}
		delete(p.searches, response.RequestID)
		if len(response.Raw) > maxResponseBytes {
			return errors.New("native LiteApp search result exceeds limit")
		}
		if err := p.emit(map[string]any{"kind": "search_response", "request_id": response.RequestID, "raw": response.Raw, "error": response.Error}); err != nil {
			return err
		}
	}
	for _, id := range reply.Result.Acknowledged {
		for _, sent := range call.acks {
			// Each decoded progress sample has its own immutable payload pointer.
			// An older response must not erase a newer sample with the same state.
			if sent.RequestID == id && p.acks[id] == sent {
				delete(p.acks, id)
			}
		}
	}
	if !p.stopping && reply.Result.Mounted {
		if page := p.pages[call.page]; page != nil && reply.Result.Activity != nil {
			activity, err := normalizePageActivity(*reply.Result.Activity)
			if err != nil {
				return err
			}
			key := activity.SourceURL + "\x00" + activity.RecordID
			if key != page.activityKey {
				if err := p.emit(struct {
					Kind     string       `json:"kind"`
					Activity pageActivity `json:"activity"`
				}{Kind: "page_activity", Activity: activity}); err != nil {
					return err
				}
				page.activityKey = key
			}
		}
		for _, event := range reply.Result.Events {
			if err := p.emit(struct {
				Kind string `json:"kind"`
				PageDownload
			}{Kind: "page_download", PageDownload: event}); err != nil {
				return err
			}
		}
	}
	if !reply.Result.Mounted {
		if page := p.pages[call.page]; page != nil {
			page.activityKey = ""
		}
	}
	return nil
}
func (p *nativePages) tick(now time.Time) error {
	for id, job := range p.searches {
		if !now.Before(job.deadline) || (job.page != 0 && p.pages[job.page] == nil) {
			delete(p.searches, id)
			if page := p.pages[job.page]; page != nil {
				page.cancelled = append(page.cancelled, id)
				page.due = time.Time{}
			}
			if err := p.emit(map[string]any{"kind": "search_response", "request_id": id, "error": "timeout"}); err != nil {
				return err
			}
		}
	}
	for id, call := range p.calls {
		if now.Sub(call.at) > 5*time.Second {
			delete(p.calls, id)
			if err := p.write(nativeCommand{Kind: 3, Call: id}); err != nil {
				return err
			}
		}
	}
	if len(p.calls) < 32 {
		ids := make([]uint64, 0, len(p.pages))
		for id := range p.pages {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		for _, id := range ids {
			page := p.pages[id]
			if now.Before(page.due) {
				continue
			}
			acks := make([]nativeAck, 0, len(p.acks))
			for _, ack := range p.acks {
				acks = append(acks, ack)
			}
			commands := []searchCommand{}
			if !p.stopping && (page.searchReady || page.commentsReady || page.userPageReady || page.detailReady) && now.Sub(page.searchSeen) < 6*time.Second {
				for _, job := range p.searches {
					capable := page.searchReady
					if job.command.Comments != nil {
						capable = page.commentsReady
					} else if job.command.UserPage != nil {
						capable = page.userPageReady
					} else if job.command.FeedProfile != nil {
						capable = page.detailReady
					}
					if job.page == 0 && capable {
						job.page = id
						command := job.command
						command.TimeoutMS = max(1, job.deadline.Sub(now).Milliseconds())
						commands = append(commands, command)
						break
					}
				}
			}
			p.sequence++
			p.calls[p.sequence] = nativePageCall{page: id, at: now, acks: acks}
			page.due = now.Add(4 * time.Second)
			code := p.code(p.sequence, acks, commands, page.cancelled)
			page.cancelled = nil
			if err := p.write(nativeCommand{Kind: 1, Page: id, Call: p.sequence, Code: code}); err != nil {
				return err
			}
			break
		}
	}
	if now.Sub(p.lastHealth) >= time.Second {
		p.lastHealth = now
		mounted, ready, commentsReady, userPageReady, detailReady := 0, 0, 0, 0, 0
		for _, page := range p.pages {
			if page.active {
				mounted++
			}
			if !p.stopping && page.searchReady && now.Sub(page.searchSeen) < 6*time.Second {
				ready++
			}
			if !p.stopping && page.commentsReady && now.Sub(page.searchSeen) < 6*time.Second {
				commentsReady++
			}
			if !p.stopping && page.userPageReady && now.Sub(page.searchSeen) < 6*time.Second {
				userPageReady++
			}
			if !p.stopping && page.detailReady && now.Sub(page.searchSeen) < 6*time.Second {
				detailReady++
			}
		}
		return p.emit(map[string]any{"kind": "page_health", "mounted": mounted, "candidates": len(p.pages), "executions": p.sequence, "read_failures": p.failures, "search_ready": ready, "comments_ready": commentsReady, "userpage_ready": userPageReady, "detail_ready": detailReady})
	}
	return nil
}
func (p *nativePages) code(call uint64, acks []nativeAck, commands []searchCommand, cancelled []string) string {
	if p.stopping {
		return fmt.Sprintf(`JSON.stringify({wxChannelPage:%q,call:%d,result:(()=>{globalThis.__wxChannelLiteAppPage?.dispose();globalThis.__wxChannelLiteAppSearch?.dispose();return {mounted:false};})()})`, p.token, call)
	}
	encode := func(value any) string { raw, _ := json.Marshal(value); return string(raw) }
	page := ""
	if p.buttons {
		page = string(pageScript())
	}
	runtime := strings.NewReplacer("/*__ROUTE__*/", string(routeSource), "/*__PAGE__*/", page, "/*__SEARCH__*/", string(searchPageSource), "/*__ACKS__*/", encode(acks), "/*__COMMANDS__*/", encode(commands), "/*__CANCELLED__*/", encode(cancelled)).Replace(pageRuntimeSource)
	return fmt.Sprintf(`JSON.stringify({wxChannelPage:%q,call:%d,result:%s})`, p.token, call, runtime)
}
