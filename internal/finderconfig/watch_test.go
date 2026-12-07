package finderconfig

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func resourceFixture(t *testing.T, appData, version, text string) string {
	t.Helper()
	return fixture(t, filepath.Join(appData, "Tencent", "xwechat", "radium", "users", "account", "xworker", "liteapp", "local", "packages", "resource", "engineConfig", version, "dist"), text)
}

func TestWatcherDiscoversNewResourcesAndRetriesAfterWeChatStops(t *testing.T) {
	const original = `{"featureSwitch":{"handleFinder":true},"other":42}`
	root := t.TempDir()
	old := resourceFixture(t, root, "1", original)
	if _, err := Apply([]string{old}, Web, stopped); err != nil {
		t.Fatal(err)
	}
	running := true
	var changes []Result
	var warnings []error
	w := watcher{appData: root, ensureStopped: func() error {
		if running {
			return errors.New("请完全退出微信")
		}
		return nil
	}, report: func(results []Result, err error) {
		changes = append(changes, results...)
		if err != nil {
			warnings = append(warnings, err)
		}
	}}
	w.check(context.Background())
	if len(changes) != 0 || len(warnings) != 0 {
		t.Fatal("unchanged configs produced notifications", changes, warnings)
	}
	newPath := resourceFixture(t, root, "2", original)
	for i := 0; i < 3; i++ {
		w.check(context.Background())
	}
	if contents(t, newPath) != original || len(changes) != 0 || len(warnings) != 1 {
		t.Fatal("running WeChat was modified or repeated warning", changes, warnings)
	}
	if _, err := os.Stat(newPath + backupSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("created backup before WeChat stopped", err)
	}
	running = false
	w.check(context.Background())
	if contents(t, newPath) == original || contents(t, newPath+backupSuffix) != original || len(changes) != 1 || changes[0].Path != newPath {
		t.Fatal("new resource not discovered, backed up and changed", changes)
	}
	updated := `{"featureSwitch":{"handleFinder":true},"other":99}`
	if err := os.WriteFile(newPath, []byte(updated), 0600); err != nil {
		t.Fatal(err)
	}
	running = true
	w.check(context.Background())
	if len(warnings) != 2 || contents(t, newPath) != updated {
		t.Fatal("reset not reported or modified while running", warnings)
	}
	running = false
	w.check(context.Background())
	w.check(context.Background())
	if len(changes) != 2 || contents(t, newPath) != `{"featureSwitch":{"handleFinder":false},"other":99}` || contents(t, newPath+backupSuffix) != original || contents(t, old+backupSuffix) != original {
		t.Fatal("reset repair overwrote original backup or unrelated fields", changes)
	}
}

func TestWatcherRecoversFromMissingAndInvalidResources(t *testing.T) {
	root := t.TempDir()
	var warnings int
	var changes []Result
	w := watcher{appData: root, ensureStopped: stopped, report: func(results []Result, err error) {
		changes = append(changes, results...)
		if err != nil {
			warnings++
		}
	}}
	w.check(context.Background())
	w.check(context.Background())
	if warnings != 1 {
		t.Fatal("missing resource warning was repeated", warnings)
	}
	path := resourceFixture(t, root, "new", `{"featureSwitch":`)
	w.check(context.Background())
	if warnings != 2 {
		t.Fatal("invalid resource was silently ignored", warnings)
	}
	const valid = `{"featureSwitch":{"handleFinder":true}}`
	if err := os.WriteFile(path, []byte(valid), 0600); err != nil {
		t.Fatal(err)
	}
	w.check(context.Background())
	if len(changes) != 1 || contents(t, path+backupSuffix) != valid {
		t.Fatal("watcher did not recover from resource installation", changes)
	}
}

func TestWatcherHonorsExplicitConfigScope(t *testing.T) {
	const original = `{"featureSwitch":{"handleFinder":true}}`
	root := t.TempDir()
	ignored := resourceFixture(t, root, "other", original)
	chosen := fixture(t, t.TempDir(), original)
	w := watcher{appData: root, explicit: chosen, ensureStopped: stopped}
	w.check(context.Background())
	if contents(t, ignored) != original || contents(t, chosen) != `{"featureSwitch":{"handleFinder":false}}` {
		t.Fatal("explicit config expanded to other resource directories")
	}
}

func TestWatcherReportsPartialChangesAndRechecksProcessBeforeEachWrite(t *testing.T) {
	root := t.TempDir()
	const original = `{"featureSwitch":{"handleFinder":true}}`
	first := resourceFixture(t, root, "1", original)
	second := resourceFixture(t, root, "2", original)
	calls := 0
	var changes []Result
	var warning error
	w := watcher{appData: root, ensureStopped: func() error {
		calls++
		if calls > 1 {
			return errors.New("微信重新启动")
		}
		return nil
	}, report: func(results []Result, err error) {
		changes = append(changes, results...)
		warning = err
	}}
	w.check(context.Background())
	if calls != 2 || len(changes) != 1 || changes[0].Path != first || warning == nil || contents(t, second) != original {
		t.Fatal("missed partial change or process restart", calls, changes, warning)
	}
	if _, err := os.Stat(second + backupSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("backed up a config after WeChat restarted", err)
	}
}

func TestWatcherCancellationNeverWritesOrReports(t *testing.T) {
	for _, cancelInGuard := range []bool{false, true} {
		t.Run(map[bool]string{false: "already canceled", true: "canceled during process check"}[cancelInGuard], func(t *testing.T) {
			const original = `{"featureSwitch":{"handleFinder":true}}`
			path := fixture(t, t.TempDir(), original)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			w := watcher{explicit: path, ensureStopped: func() error {
				cancel()
				return nil
			}, report: func([]Result, error) { t.Error("canceled watcher reported an update") }}
			if !cancelInGuard {
				cancel()
			}
			w.check(ctx)
			if contents(t, path) != original {
				t.Fatal("canceled watcher modified config")
			}
			if _, err := os.Stat(path + backupSuffix); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("canceled watcher created a backup", err)
			}
		})
	}
}

func TestWatchStopsWithoutWaitingForNextScan(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	root := t.TempDir()
	done := make(chan struct{})
	go func() {
		defer close(done)
		Watch(ctx, root, "", stopped, func([]Result, error) { t.Error("watch scanned before its interval") })
	}()
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("watch did not stop promptly on cancellation")
	}
}

func TestWatcherLoopRediscoversOnLaterTicksAndStopsBeforeNextWrite(t *testing.T) {
	const original = `{"featureSwitch":{"handleFinder":true}}`
	root := t.TempDir()
	first := resourceFixture(t, root, "1", original)
	ctx, cancel := context.WithCancel(context.Background())
	ticks := make(chan time.Time, 1)
	updates := make(chan []Result, 2)
	done := make(chan struct{})
	w := watcher{appData: root, ensureStopped: stopped, report: func(results []Result, err error) {
		if err != nil {
			t.Error(err)
		}
		updates <- results
	}}
	go func() {
		defer close(done)
		w.run(ctx, ticks)
	}()
	defer func() {
		cancel()
		<-done
	}()
	checkTick := func(path string) {
		t.Helper()
		ticks <- time.Now()
		select {
		case results := <-updates:
			if len(results) != 1 || results[0].Path != path || contents(t, path+backupSuffix) != original {
				t.Fatal("tick did not discover and back up the new resource", results)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("watcher did not process tick")
		}
	}
	checkTick(first)
	second := resourceFixture(t, root, "2", original)
	checkTick(second)
	third := resourceFixture(t, root, "3", original)
	cancel()
	ticks <- time.Now()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("watcher did not stop")
	}
	if contents(t, third) != original {
		t.Fatal("watcher applied a queued tick after cancellation")
	}
}

func TestWatcherWithoutProcessGuardCannotWrite(t *testing.T) {
	const original = `{"featureSwitch":{"handleFinder":true}}`
	path := fixture(t, t.TempDir(), original)
	var warning error
	w := watcher{explicit: path, report: func(_ []Result, err error) { warning = err }}
	w.check(context.Background())
	if warning == nil || contents(t, path) != original {
		t.Fatal("missing process guard did not fail closed", warning)
	}
	if _, err := os.Stat(path + backupSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("missing process guard created a backup", err)
	}
}
