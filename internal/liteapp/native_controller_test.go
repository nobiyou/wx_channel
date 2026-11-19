package liteapp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestNativePagesCorrelateSearchAndSelectedDownloads(t *testing.T) {
	var commands []nativeCommand
	var events []map[string]any
	controller := newNativePages("private-token", true, func(command nativeCommand) error {
		commands = append(commands, command)
		return nil
	}, func(event any) error {
		raw, _ := json.Marshal(event)
		var decoded map[string]any
		_ = json.Unmarshal(raw, &decoded)
		events = append(events, decoded)
		return nil
	})
	now := time.Now()
	if err := controller.receive(nativeWireEvent{Kind: "pages", Pages: []string{"0x400001000"}}, now); err != nil {
		t.Fatal(err)
	}
	if err := controller.tick(now); err != nil {
		t.Fatal(err)
	}
	if len(commands) != 1 || commands[0].Page != 0x400001000 || !strings.Contains(commands[0].Code, "__wxChannelLiteAppRoute") {
		t.Fatal("page discovery did not execute the real shared page runtime")
	}
	first := commands[0].Call
	if err := controller.receive(nativeWireEvent{Kind: "page_result", Raw: `{"wxChannelPage":"wrong-token","call":1,"result":{"mounted":true}}`}, now); err != nil {
		t.Fatal(err)
	}
	if controller.pages[0x400001000].active {
		t.Fatal("uncorrelated page result accepted")
	}
	if err := controller.receive(nativeWireEvent{Kind: "page_result", Raw: `{"wxChannelPage":"private-token","call":` + jsonNumber(first) + `,"result":{"mounted":true,"search":{"ready":true}}}`}, now); err != nil {
		t.Fatal(err)
	}
	if err := controller.control([]byte(`{"kind":"search_request","request_id":"search-1","keyword":"测试","type":3,"next_marker":"","timeout_ms":5000}`), now); err != nil {
		t.Fatal(err)
	}
	if err := controller.tick(now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	last := commands[len(commands)-1]
	if !strings.Contains(last.Code, `"request_id":"search-1"`) {
		t.Fatal("search did not reach the active native page")
	}
	response := `{"wxChannelPage":"private-token","call":` + jsonNumber(last.Call) + `,"result":{"mounted":true,"events":[{"request_id":"click-1","record_id":"18446744073709551615","raw":"{}","source_url":"https://liteapp.weixin.qq.com/a/finder/wxalitex/pages/lite/home"}],"search":{"ready":true,"responses":[{"request_id":"search-1","raw":"{\"id\":\"18446744073709551615\"}"}]}}}`
	if err := controller.receive(nativeWireEvent{Kind: "page_result", Raw: response}, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var download, search bool
	for _, event := range events {
		if event["kind"] == "page_download" && event["record_id"] == "18446744073709551615" && event["source_url"] != "" {
			download = true
		}
		if event["kind"] == "search_response" && event["request_id"] == "search-1" {
			search = true
		}
	}
	if !download || !search {
		t.Fatal("native response lost the existing download/search protocol")
	}
}

func TestNativeSearchCancellationDiscardsLatePageResponses(t *testing.T) {
	var commands []nativeCommand
	responses := 0
	controller := newNativePages("token", false, func(command nativeCommand) error { commands = append(commands, command); return nil }, func(event any) error {
		raw, _ := json.Marshal(event)
		if strings.Contains(string(raw), `"kind":"search_response"`) {
			responses++
		}
		return nil
	})
	now := time.Now()
	_ = controller.receive(nativeWireEvent{Kind: "pages", Pages: []string{"0x400001000"}}, now)
	_ = controller.tick(now)
	_ = controller.receive(nativeWireEvent{Kind: "page_result", Raw: `{"wxChannelPage":"token","call":1,"result":{"search":{"ready":true}}}`}, now)
	_ = controller.control([]byte(`{"kind":"search_request","request_id":"s-1","keyword":"测试","type":1,"next_marker":"","timeout_ms":5000}`), now)
	_ = controller.tick(now.Add(time.Second))
	call := commands[len(commands)-1].Call
	_ = controller.control([]byte(`{"kind":"search_cancel","request_id":"s-1"}`), now)
	_ = controller.receive(nativeWireEvent{Kind: "page_result", Raw: `{"wxChannelPage":"token","call":` + jsonNumber(call) + `,"result":{"search":{"ready":true,"responses":[{"request_id":"s-1","raw":"{}"}]}}}`}, now)
	if responses != 0 {
		t.Fatal("cancelled search completed from a late page callback")
	}
}

func jsonNumber(value uint64) string { raw, _ := json.Marshal(value); return string(raw) }
