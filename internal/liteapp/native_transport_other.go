//go:build !windows || !amd64

package liteapp

import (
	"context"
	"errors"
)

func runNativeTransport(context.Context, string, bool, <-chan []byte, func(any) error) error {
	return errors.New("native LiteApp capture requires Windows x64")
}
