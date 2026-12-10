package api

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"wx_channel/internal/response"
	"wx_channel/internal/websocket"
)

// Intent patterns matching scripts/crawl_comments.py
var (
	intentPurchasePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(多少钱|哪里买|怎么买|怎么买到|求链接|有链接|链接在哪|链接发一下|求个链接|求推荐|求分享|已拍|已下单|想要|想买|什么牌子|什么型号|在哪买|怎么联系|价格|私信|私我|发我一份|橱窗|店铺|有卖吗|多少米|怎么加盟|带货)`),
	}
	intentTroublePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(怎么做|怎么弄|怎么用|怎么解决|求教|求问|请问|为什么|有效果吗|有效吗|真的假的|靠谱吗|有副作用吗|小白|新手|没懂|看不懂|求指导|有教程吗|有源码吗|遇到问题|报错|不行啊|怎么办|求助|请教)`),
	}
	intentPositivePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(太棒了|学到了|非常实用|有用|厉害|讲得好|支持|感谢分享|良心|佩服|收藏了|赞|真好|太绝了|牛|大佬|喜欢|干货|通俗易懂|满分|正能量|好看|好听|神准|感动|专业|必须点赞|关注了)`),
	}
	intentNegativePatterns = []*regexp.Regexp{
		regexp.MustCompile(`(?i)(骗人|坑|踩雷|不好用|差评|假的|割韭菜|垃圾|吹牛|忽悠|夸大|千万别买|后悔|无语|智商税|根本不行|广告|太贵|骗子|退货|倒闭|恶心|胡说|别信|太假|误导)`),
	}
)

// ClassifySentimentAndIntent performs rule-based intent and sentiment classification
func ClassifySentimentAndIntent(content string) (sentiment string, intent string, hasPurchase bool, keywords []string) {
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return "中性互动", "日常闲聊/打卡", false, nil
	}

	hasPurchase = false
	for _, re := range intentPurchasePatterns {
		if re.MatchString(trimmed) {
			hasPurchase = true
			keywords = append(keywords, "购买咨询")
			break
		}
	}

	hasTrouble := false
	for _, re := range intentTroublePatterns {
		if re.MatchString(trimmed) {
			hasTrouble = true
			keywords = append(keywords, "求助提问")
			break
		}
	}

	hasNegative := false
	for _, re := range intentNegativePatterns {
		if re.MatchString(trimmed) {
			hasNegative = true
			keywords = append(keywords, "负面质疑")
			break
		}
	}

	hasPositive := false
	for _, re := range intentPositivePatterns {
		if re.MatchString(trimmed) {
			hasPositive = true
			keywords = append(keywords, "正向认同")
			break
		}
	}

	if hasPurchase {
		intent = "购买/咨询意向"
		sentiment = "疑问/痛点"
	} else if hasTrouble {
		intent = "痛点/求助提问"
		sentiment = "疑问/痛点"
	} else if hasNegative {
		intent = "避坑/负面质疑"
		sentiment = "负面质疑/吐槽"
	} else if hasPositive {
		intent = "正向夸赞/认同"
		sentiment = "正向夸赞"
	} else if strings.ContainsAny(trimmed, "?？") || strings.Contains(trimmed, "怎么") || strings.Contains(trimmed, "为何") {
		intent = "痛点/求助提问"
		sentiment = "疑问/痛点"
		keywords = append(keywords, "疑问句式")
	} else {
		intent = "日常闲聊/打卡"
		sentiment = "中性互动"
	}
	return
}

// TreeCommentItem represents a single comment with intent tags and replies
type TreeCommentItem struct {
	CommentID         string             `json:"commentId"`
	RootCommentID     string             `json:"rootCommentId"`
	ReplyCommentID    string             `json:"replyCommentId,omitempty"`
	Nickname          string             `json:"nickname"`
	Username          string             `json:"username"`
	HeadURL           string             `json:"headUrl"`
	Content           string             `json:"content"`
	CreateTime        int64              `json:"createTime"`
	LikeCount         int64              `json:"likeCount"`
	Region            string             `json:"region,omitempty"`
	IsPinned          bool               `json:"isPinned"`
	IsAuthorLiked     bool               `json:"isAuthorLiked"`
	IsAuthorReply     bool               `json:"isAuthorReply"`
	Sentiment         string             `json:"sentiment"`
	Intent            string             `json:"intent"`
	HasPurchaseIntent bool               `json:"hasPurchaseIntent"`
	Keywords          []string           `json:"keywords,omitempty"`
	Replies           []*TreeCommentItem `json:"replies,omitempty"`
}

// CommentTreeStats provides summary intelligence
type CommentTreeStats struct {
	TotalComments      int               `json:"totalComments"`
	IntentDistribution map[string]int    `json:"intentDistribution"`
	Leads              []TreeCommentItem `json:"leads"`
}

// CommentTreeResponse represents the API output
type CommentTreeResponse struct {
	ObjectID string             `json:"objectId"`
	Comments []*TreeCommentItem `json:"comments"`
	Stats    CommentTreeStats   `json:"stats"`
}

// GetFeedCommentTree handles GET /api/channels/feed/comment/tree
func (s *SearchService) GetFeedCommentTree(w http.ResponseWriter, r *http.Request) {
	objectID := strings.TrimSpace(r.URL.Query().Get("object_id"))
	if objectID == "" {
		objectID = strings.TrimSpace(r.URL.Query().Get("objectId"))
	}
	if objectID == "" {
		response.Error(w, http.StatusBadRequest, "object_id is required")
		return
	}

	nonceID := strings.TrimSpace(r.URL.Query().Get("nonce_id"))
	if nonceID == "" {
		nonceID = strings.TrimSpace(r.URL.Query().Get("nonceId"))
	}

	maxPages := 5
	if p := r.URL.Query().Get("max_pages"); p != "" {
		if val, err := strconv.Atoi(p); err == nil && val > 0 && val <= 20 {
			maxPages = val
		}
	}

	var rootComments []*TreeCommentItem
	intentCounts := make(map[string]int)
	var leads []TreeCommentItem
	totalCount := 0

	nextMarker := ""
	for page := 0; page < maxPages; page++ {
		body := websocket.FeedCommentListBody{
			ObjectID:   objectID,
			NonceID:    nonceID,
			CommentID:  "",
			NextMarker: nextMarker,
		}
		data, err := s.callAPI("key:channels:fetch_feed_comment_list", body, 30*time.Second)
		if err != nil {
			break
		}

		var resp struct {
			CommentInfo []map[string]interface{} `json:"commentInfo"`
			LastBuffer  string                    `json:"lastBuffer"`
		}
		if err := json.Unmarshal(data, &resp); err != nil {
			break
		}
		if len(resp.CommentInfo) == 0 {
			break
		}

		for _, item := range resp.CommentInfo {
			parsed := parseTreeComment(item, "")
			totalCount++
			intentCounts[parsed.Intent]++
			if parsed.HasPurchaseIntent || parsed.Intent == "避坑/负面质疑" {
				leads = append(leads, *parsed)
			}

			// Check for replies if expandCommentCount > 0
			expandCount, _ := item["expandCommentCount"].(float64)
			commentID, _ := item["commentId"].(string)
			if expandCount > 0 && commentID != "" {
				replyBody := websocket.FeedCommentListBody{
					ObjectID:   objectID,
					NonceID:    nonceID,
					CommentID:  commentID,
					NextMarker: "",
				}
				replyData, err := s.callAPI("key:channels:fetch_feed_comment_list", replyBody, 20*time.Second)
				if err == nil {
					var replyResp struct {
						LevelTwoComment []map[string]interface{} `json:"levelTwoComment"`
						CommentInfo     []map[string]interface{} `json:"commentInfo"`
					}
					_ = json.Unmarshal(replyData, &replyResp)
					rawReplies := replyResp.LevelTwoComment
					if len(rawReplies) == 0 {
						rawReplies = replyResp.CommentInfo
					}
					for _, reply := range rawReplies {
						parsedReply := parseTreeComment(reply, commentID)
						totalCount++
						intentCounts[parsedReply.Intent]++
						if parsedReply.HasPurchaseIntent || parsedReply.Intent == "避坑/负面质疑" {
							leads = append(leads, *parsedReply)
						}
						parsed.Replies = append(parsed.Replies, parsedReply)
					}
				}
			}

			rootComments = append(rootComments, parsed)
		}

		if resp.LastBuffer == "" || resp.LastBuffer == nextMarker {
			break
		}
		nextMarker = resp.LastBuffer
	}

	response.Success(w, CommentTreeResponse{
		ObjectID: objectID,
		Comments: rootComments,
		Stats: CommentTreeStats{
			TotalComments:      totalCount,
			IntentDistribution: intentCounts,
			Leads:              leads,
		},
	})
}

func parseTreeComment(item map[string]interface{}, rootID string) *TreeCommentItem {
	commentID, _ := item["commentId"].(string)
	if commentID == "" {
		if cid, ok := item["comment_id"].(string); ok {
			commentID = cid
		}
	}
	nickname, _ := item["nickname"].(string)
	username, _ := item["username"].(string)
	content, _ := item["content"].(string)
	headURL, _ := item["headUrl"].(string)
	replyCommentID, _ := item["replyCommentId"].(string)
	region, _ := item["ipRegion"].(string)

	var createTime int64
	if ct, ok := item["createtime"].(float64); ok {
		createTime = int64(ct)
	} else if ct, ok := item["createTime"].(float64); ok {
		createTime = int64(ct)
	}

	var likeCount int64
	if lc, ok := item["likeCount"].(float64); ok {
		likeCount = int64(lc)
	}

	displayFlag, _ := item["displayFlag"].(float64)
	extFlag, _ := item["extFlag"].(float64)
	isPinned := (int(displayFlag) & 1) != 0
	isAuthorLiked := ((int(extFlag) & 3) != 0) || ((int(displayFlag) & 2) != 0)

	sentiment, intent, hasPurchase, keywords := ClassifySentimentAndIntent(content)

	actualRoot := rootID
	if actualRoot == "" {
		actualRoot = commentID
	}

	return &TreeCommentItem{
		CommentID:         commentID,
		RootCommentID:     actualRoot,
		ReplyCommentID:    replyCommentID,
		Nickname:          nickname,
		Username:          username,
		HeadURL:           headURL,
		Content:           content,
		CreateTime:        createTime,
		LikeCount:         likeCount,
		Region:            region,
		IsPinned:          isPinned,
		IsAuthorLiked:     isAuthorLiked,
		Sentiment:         sentiment,
		Intent:            intent,
		HasPurchaseIntent: hasPurchase,
		Keywords:          keywords,
	}
}
