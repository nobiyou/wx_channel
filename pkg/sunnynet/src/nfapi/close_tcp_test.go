//go:build windows

package NFapi

import (
	"testing"
	"time"
)

func TestGetPIDByName_FastAndNonBlocking(t *testing.T) {
	start := time.Now()
	_ = GetPIDByName("WeChatAppEx.exe")
	elapsed := time.Since(start)
	if elapsed > 2*time.Second {
		t.Fatalf("GetPIDByName took too long: %v", elapsed)
	}
}
