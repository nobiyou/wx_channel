package finderconfig

import (
	"context"
	"time"
)

const (
	watchInterval      = 2 * time.Minute
	fastWatchInterval  = 5 * time.Second
)

// WebReport records the preflight discovery and configuration results for web mode.
type WebReport struct {
	Enabled       bool
	DiscoverErr   error
	Results       []Result
	StatusResults []Result
	ApplyErr      error
	ChangedCount  int
	UnclosedCount int
}

// Watch rediscovers resource directories until the downloader stops. The caller
// enables it only for web mode, after the existing startup preflight succeeds.
// Every write still goes through Apply's backup and stopped-process checks.
func Watch(ctx context.Context, appData, explicit string, ensureStopped func() error, report func([]Result, error)) {
	WatchWithInterval(ctx, appData, explicit, ensureStopped, watchInterval, report)
}

// WatchWithInterval starts watching with an explicit initial delay before the first check.
func WatchWithInterval(ctx context.Context, appData, explicit string, ensureStopped func() error, initialDelay time.Duration, report func([]Result, error)) {
	if initialDelay <= 0 {
		initialDelay = watchInterval
	}
	w := watcher{appData: appData, explicit: explicit, ensureStopped: ensureStopped, report: report}
	timer := time.NewTimer(initialDelay)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			hasPending := w.check(ctx)
			next := watchInterval
			if hasPending {
				next = fastWatchInterval
			}
			timer.Reset(next)
		}
	}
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

func (w *watcher) check(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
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
		return false
	}
	var changed []Result
	for _, result := range results {
		if result.Changed {
			changed = append(changed, result)
		}
	}
	hasPending := err != nil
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
	return hasPending
}
