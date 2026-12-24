package main

import (
	"path/filepath"
	"testing"
	"time"
)

func newTestApp(t *testing.T) *App {
	t.Helper()
	tmpDir := t.TempDir()
	s := &Store{
		filePath: filepath.Join(tmpDir, "state.json"),
		state: AppState{
			Blocks:   DefaultBlocks(),
			Settings: DefaultSettings(),
			Logs:     map[string]*DailyLog{},
		},
	}
	app := NewApp(false)
	app.store = s
	return app
}

func TestScheduleMasterToggleAndAutoCheck(t *testing.T) {
	app := newTestApp(t)
	settings := DefaultSettings()
	loc := time.Local

	// Master switch ON -> active on any day (no startDate or weekend blocking)
	sunday := time.Date(2026, 12, 13, 10, 0, 0, 0, loc)
	if active, _ := app.isScheduleActiveForDate(sunday, settings); !active {
		t.Fatalf("expected master toggle ON to be active on Sunday 2026-12-13")
	}

	// Master switch OFF -> never active
	settings.GlobalPopupEnabled = false
	if active, _ := app.isScheduleActiveForDate(sunday, settings); active {
		t.Fatalf("expected master toggle OFF to be inactive")
	}

	// Auto-check passed focus blocks at 19:00, respecting SkippedBlockIDs
	app.store.state.Settings.GlobalPopupEnabled = true
	_, _ = app.store.Update(func(st *AppState) error {
		log := app.store.ensureLogLocked("2026-12-17")
		log.SkippedBlockIDs = []string{"afternoon-break"}
		return nil
	})
	app.evaluateSchedule(time.Date(2026, 12, 17, 19, 0, 0, 0, loc))
	snap := app.store.Snapshot()
	log := snap.Logs["2026-12-17"]
	if log == nil || len(log.CompletedBlockIDs) != 4 {
		t.Fatalf("expected 4 auto-checked blocks (excluding 1 skipped), got %+v", log)
	}
	if sliceContains(log.CompletedBlockIDs, "afternoon-break") {
		t.Fatalf("expected skipped block afternoon-break not to be auto-checked")
	}

	// Verify study stats count
	total, streak := computeStudyStats(snap, time.Date(2026, 12, 17, 19, 0, 0, 0, loc))
	if total != 1 || streak != 1 {
		t.Fatalf("expected total=1 streak=1, got total=%d streak=%d", total, streak)
	}
}

func TestLateWakeupCatchupTriggersOnce(t *testing.T) {
	app := newTestApp(t)
	loc := time.Local

	// Simulate laptop waking up at 10:18 (past the old 2-minute window!)
	wakeTime := time.Date(2026, 12, 14, 10, 18, 0, 0, loc)
	app.evaluateSchedule(wakeTime)

	pop := app.GetActivePopup()
	if pop == nil {
		t.Fatalf("expected catch-up popup for morning-learn at 10:18, got nil")
	}
	if pop.Block.ID != "morning-learn" {
		t.Fatalf("expected morning-learn popup, got %s", pop.Block.ID)
	}

	// Dismiss and re-evaluate at 10:19 -> must NOT pop up a second time
	app.DismissPopup(false)
	app.evaluateSchedule(time.Date(2026, 12, 14, 10, 19, 0, 0, loc))
	if app.GetActivePopup() != nil {
		t.Fatalf("expected no duplicate popup for morning-learn after dismissal")
	}
}

func TestNoonGapEndReminderAndDailyWrapup(t *testing.T) {
	app := newTestApp(t)
	loc := time.Local

	// 12:00 end of morning-learn (followed by a 2-hour gap until 14:00)
	app.evaluateSchedule(time.Date(2026, 12, 14, 12, 0, 5, 0, loc))
	noonPop := app.GetActivePopup()
	if noonPop == nil {
		t.Fatalf("expected end-of-slot reminder at 12:00, got nil")
	}
	if noonPop.Kind != "break" || noonPop.Block.ID != "end-morning-learn" {
		t.Fatalf("unexpected 12:00 popup: kind=%s blockID=%s", noonPop.Kind, noonPop.Block.ID)
	}

	app.DismissPopup(false)

	// 15:15 back-to-back transition -> should trigger afternoon-break start, not an extra end popup
	app.evaluateSchedule(time.Date(2026, 12, 14, 15, 15, 0, 0, loc))
	breakPop := app.GetActivePopup()
	if breakPop == nil || breakPop.Block.ID != "afternoon-break" {
		t.Fatalf("expected afternoon-break start popup at 15:15, got %+v", breakPop)
	}

	app.DismissPopup(false)

	// 17:00 final wrap-up
	app.evaluateSchedule(time.Date(2026, 12, 14, 17, 0, 10, 0, loc))
	wrapPop := app.GetActivePopup()
	if wrapPop == nil || wrapPop.Kind != "wrapup" {
		t.Fatalf("expected wrapup popup at 17:00, got %+v", wrapPop)
	}
}

func TestLauncherSearchAndCalculator(t *testing.T) {
	eng := NewLauncherEngine(nil)
	eng.items = builtinLauncherItems()

	// Test math calculator plugin
	calcRes := eng.Search("(12 + 8) * 5", 5)
	if len(calcRes) == 0 || calcRes[0].Kind != "calc" || calcRes[0].Title != "= 100" {
		t.Fatalf("expected calculator result '= 100', got %+v", calcRes)
	}

	// Test Chinese pinyin alias fuzzy match
	szRes := eng.Search("rwglq", 5)
	if len(szRes) == 0 || szRes[0].ID != "sys:taskmgr" {
		t.Fatalf("expected pinyin alias 'rwglq' to find taskmgr, got %+v", szRes)
	}

	// Test built-in Areo command match
	areoRes := eng.Search("fupan", 5)
	if len(areoRes) == 0 || areoRes[0].ID != "areo:review" {
		t.Fatalf("expected 'fupan' to find areo:review, got %+v", areoRes)
	}

	// Test Bing web search shortcut `b <query>`
	bingRes := eng.Search("b wails", 5)
	if len(bingRes) == 0 || bingRes[0].Kind != "web" || bingRes[0].Badge != "Bing" || bingRes[0].Action != "https://www.bing.com/search?q=wails" {
		t.Fatalf("expected 'b wails' to return Bing search action, got %+v", bingRes)
	}

	// Test configurable `s <query>` default search engine & fallback display engine
	eng.SetSearchEngines("google", "baidu")
	sRes := eng.Search("s golang", 5)
	if len(sRes) == 0 || sRes[0].Badge != "Google" || sRes[0].Action != "https://www.google.com/search?q=golang" {
		t.Fatalf("expected 's golang' to use configured Google engine, got %+v", sRes)
	}
	fbRes := eng.Search("zzzzunknownquery123", 5)
	if len(fbRes) == 0 || fbRes[0].Badge != "百度" || fbRes[0].Action != "https://www.baidu.com/s?wd=zzzzunknownquery123" {
		t.Fatalf("expected fallback engine to use Baidu, got %+v", fbRes)
	}
	eng.SetSearchEngines("bing", "none")
	noFb := eng.Search("zzzzunknownquery123", 5)
	if len(noFb) != 0 {
		t.Fatalf("expected no fallback search when set to 'none', got %+v", noFb)
	}

	// Test Screenshot tool fuzzy triggers: 截图 / jt / screenshot / snip
	for _, q := range []string{"截图", "jt", "screenshot", "snip"} {
		res := eng.Search(q, 5)
		if len(res) == 0 || res[0].ID != "tool:screenshot" {
			t.Fatalf("expected query %q to find tool:screenshot at top, got %+v", q, res)
		}
	}

	// Test Color Eyedropper tool fuzzy triggers: color / ys / 颜色 / yan s
	for _, q := range []string{"color", "ys", "颜色", "yan s"} {
		res := eng.Search(q, 5)
		if len(res) == 0 || res[0].ID != "tool:colorpicker" {
			t.Fatalf("expected query %q to find tool:colorpicker at top, got %+v", q, res)
		}
	}

	// Test quick color viewer: color / ys + HEX / RGB / HSL, and bare #hex / rgb()
	colorCases := map[string]string{
		"color #ff0000":          "#FF0000",
		"ys ff0000":              "#FF0000",
		"color rgb(0, 128, 255)": "#0080FF",
		"ys hsl(120, 100%, 50%)": "#00FF00",
		"color hex 1e90ff":       "#1E90FF",
		"ys 255,255,0":           "#FFFF00",
		"#abc":                   "#AABBCC",
		"rgb(10,20,30)":          "#0A141E",
		"rgb 255 0 255":          "#FF00FF",
	}
	for q, want := range colorCases {
		res := eng.Search(q, 7)
		if len(res) == 0 || res[0].Kind != "colorpreview" || res[0].Title != want {
			t.Fatalf("expected color query %q -> %s preview, got %+v", q, want, res)
		}
	}

	// Test HideItem, ClearHidden, and TogglePinForQuery ranking
	eng.TogglePinForQuery("c", "sys:calc")
	pinRes := eng.Search("c", 5)
	if len(pinRes) == 0 || pinRes[0].ID != "sys:calc" || !pinRes[0].Pinned {
		t.Fatalf("expected sys:calc to be pinned at #1 for query 'c', got %+v", pinRes)
	}
	eng.HideItem("sys:calc")
	afterHide := eng.Search("calc", 5)
	for _, it := range afterHide {
		if it.ID == "sys:calc" {
			t.Fatalf("expected sys:calc to be hidden from results")
		}
	}
	eng.ClearHidden()
}

func TestUpdaterSemverAndSHA256Verification(t *testing.T) {
	if compareSemver("v0.3.0", "v0.2.0") != 1 {
		t.Fatalf("expected v0.3.0 > v0.2.0")
	}
	if compareSemver("v0.2.0", "0.2.0") != 0 {
		t.Fatalf("expected v0.2.0 == 0.2.0")
	}
	if compareSemver("v0.1.9", "v0.2.0") != -1 {
		t.Fatalf("expected v0.1.9 < v0.2.0")
	}

	sums := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855  Areo-DeskTop-v0.3.0-windows-amd64-portable.exe\n"
	hash, ok := parseSHA256Sums(sums, "Areo-DeskTop-v0.3.0-windows-amd64-portable.exe")
	if !ok || hash != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("expected valid sha256 parse, got ok=%v hash=%q", ok, hash)
	}
	if !isTrustedGitHubDownloadURL("https://github.com/Creteper/Areo-DeskTop/releases/download/v0.3.0/Areo.exe") {
		t.Fatalf("expected github.com HTTPS URL to be trusted")
	}
	if isTrustedGitHubDownloadURL("http://github.com/Creteper/Areo-DeskTop/releases/download/v0.3.0/Areo.exe") {
		t.Fatalf("expected plain HTTP URL to be rejected")
	}
	if isTrustedGitHubDownloadURL("https://evil.example.com/Areo.exe") {
		t.Fatalf("expected non-github host to be rejected")
	}
}
