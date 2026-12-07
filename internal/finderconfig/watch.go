package finderconfig

import (
	"context"
	"time"
)

const watchInterval = 2 * time.Minute

// Watch rediscovers resource directories until the downloader stops. The caller
// enables it only for web mode, after the existing startup preflight succeeds.
// Every write still goes through Apply's backup and stopped-process checks.
func Watch(ctx context.Context, appData, explicit string, ensureStopped func() error, report func([]Result, error)) {
	w := watcher{appData: appData, explicit: explicit, ensureStopped: ensureStopped, report: report}
	ticker := time.NewTicker(watchInterval)
	defer ticker.Stop()
	w.run(ctx, ticker.C)
}

func (w *watcher) run(ctx context.Context, ticks <-chan time.Time) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticks:
			w.check(ctx)
		}
	}
}

type watcher struct {
	appData, explicit string
	ensureStopped     func() error
	report            func([]Result, error)
	lastError         string
}

func (w *watcher) check(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	paths, err := Discover(w.appData, w.explicit)
	var results []Result
	if err == nil {
		guard := w.ensureStopped
		if guard != nil {
			guard = func() error {
				if err := ctx.Err(); err != nil {
					return err
				}
				if err := w.ensureStopped(); err != nil {
					return err
				}
				return ctx.Err()
			}
		}
		results, err = Apply(paths, Web, guard)
	}
	if ctx.Err() != nil {
		return
	}
	var changed []Result
	for _, result := range results {
		if result.Changed {
			changed = append(changed, result)
		}
	}
	message := ""
	if err != nil {
		message = err.Error()
	}
	if message == w.lastError {
		err = nil
	}
	w.lastError = message
	if w.report != nil && (len(changed) > 0 || err != nil) {
		w.report(changed, err)
	}
}
