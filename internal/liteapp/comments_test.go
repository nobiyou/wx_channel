package liteapp

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestCommentsUseExistingPrivateCallTransportAndSeparateReadiness(t *testing.T) {
	bridge := New(Options{}, nil)
	bridge.search.start(func(value any) error {
		command := value.(searchCommand)
		if command.Comments == nil || command.Comments.ObjectID != "18446744073709551615" {
			t.Fatal("comment identity lost")
		}
		bridge.search.complete(command.RequestID, `{"errCode":0,"data":{"commentInfo":[]}}`, "")
		return nil
	})
	defer bridge.search.stop()
	bridge.search.health(0, 1, 0, 0)
	if _, err := bridge.Search(context.Background(), SearchRequest{Keyword: "测试", Type: 1}, time.Second); !errors.Is(err, ErrSearchUnavailable) {
		t.Fatal("comments advertised search capability")
	}
	if _, err := bridge.CommentList(context.Background(), CommentListRequest{ObjectID: "18446744073709551615", NonceID: "nonce"}, time.Second); err != nil {
		t.Fatal(err)
	}
	bridge.search.health(1, 0, 0, 0)
	if _, err := bridge.CommentList(context.Background(), CommentListRequest{ObjectID: "1", NonceID: "nonce"}, time.Second); !errors.Is(err, ErrCommentsUnavailable) {
		t.Fatal("search advertised comment capability")
	}
}

func TestCommentTargetIsTheClickedVideoAndRequiresNonce(t *testing.T) {
	request := PageDownload{RecordID: "18446744073709551615", Action: "comments", Raw: `{"id":"18446744073709551615","objectNonceId":"nonce-exact","contact":{"nickname":"作者"},"objectDesc":{"description":"视频标题"}}`}
	target, err := DecodeCommentTarget(request)
	if err != nil || target.ObjectID != request.RecordID || target.NonceID != "nonce-exact" || target.Title != "视频标题" {
		t.Fatal("clicked comment identity changed", err)
	}
	for _, raw := range []string{`{"id":"other","objectNonceId":"nonce"}`, `{"id":"18446744073709551615"}`, `{"id":"18446744073709551615","objectNonceId":18446744073709551615}`} {
		request.Raw = raw
		if _, err := DecodeCommentTarget(request); err == nil {
			t.Fatal("mismatched or incomplete comment target accepted")
		}
	}
}
