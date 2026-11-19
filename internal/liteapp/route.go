package liteapp

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var finderPagePath = regexp.MustCompile(`^/a/finder/wxalite[A-Za-z0-9_-]{1,128}/pages/lite/[A-Za-z0-9_-]+(?:/[A-Za-z0-9_-]+)*$`)

// Retain the observed page path, without query parameters or fragments.
func finderPageURL(raw string) (string, error) {
	if len(raw) > 2048 {
		return "", errors.New("invalid LiteApp source page")
	}
	source, err := url.Parse(raw)
	if err != nil || source.Scheme != "https" || !strings.EqualFold(source.Host, "liteapp.weixin.qq.com") || source.User != nil || source.RawPath != "" || !finderPagePath.MatchString(source.Path) {
		return "", errors.New("invalid LiteApp source page")
	}
	return PageURL + source.Path, nil
}
