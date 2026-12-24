package main

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"unicode"
)

type LauncherItem struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle"`
	Action   string `json:"action"`   // file path, url, system cmd, calc:val, areo:tab
	Kind     string `json:"kind"`     // "app" | "system" | "calc" | "web" | "areo" | "folder"
	Badge    string `json:"badge"`    // short 1-2 char label or category tag
	IconData string `json:"iconData"` // cached base64 PNG data URI extracted from native Windows icon
	ColorHex string `json:"colorHex"` // CSS color for quick color viewer swatches
	Score    int    `json:"score"`
	Pinned   bool   `json:"pinned"`   // true when pinned to the top for the current search query
	Aliases  string `json:"-"`        // hidden search aliases / pinyin initials
}

type LauncherEngine struct {
	mu                   sync.RWMutex
	items                []LauncherItem
	indexedAt            string
	launchCount          map[string]int
	iconCache            map[string]string
	hiddenIDs            map[string]bool
	pinnedByQuery        map[string]string
	defaultSearchEngine  string // engine for `s <query>`
	fallbackSearchEngine string // default displayed fallback search engine
}

func NewLauncherEngine(counts map[string]int) *LauncherEngine {
	cp := map[string]int{}
	for k, v := range counts {
		cp[k] = v
	}
	return &LauncherEngine{
		items:                []LauncherItem{},
		launchCount:          cp,
		iconCache:            map[string]string{},
		hiddenIDs:            map[string]bool{},
		pinnedByQuery:        map[string]string{},
		defaultSearchEngine:  "bing",
		fallbackSearchEngine: "bing",
	}
}

func (e *LauncherEngine) SetHiddenAndPinned(hidden []string, pinned map[string]string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.hiddenIDs = make(map[string]bool, len(hidden))
	for _, id := range hidden {
		if id != "" {
			e.hiddenIDs[id] = true
		}
	}
	e.pinnedByQuery = make(map[string]string, len(pinned))
	for k, v := range pinned {
		nk := strings.ToLower(strings.TrimSpace(k))
		if nk != "" && v != "" {
			e.pinnedByQuery[nk] = v
		}
	}
}

func (e *LauncherEngine) HideItem(id string) {
	if id == "" {
		return
	}
	e.mu.Lock()
	e.hiddenIDs[id] = true
	e.mu.Unlock()
}

func (e *LauncherEngine) ClearHidden() {
	e.mu.Lock()
	e.hiddenIDs = map[string]bool{}
	e.mu.Unlock()
}

func (e *LauncherEngine) TogglePinForQuery(query, id string) bool {
	nk := strings.ToLower(strings.TrimSpace(query))
	if nk == "" || id == "" {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.pinnedByQuery[nk] == id {
		delete(e.pinnedByQuery, nk)
		return false
	}
	e.pinnedByQuery[nk] = id
	return true
}

func (e *LauncherEngine) SetSearchEngines(defaultEngine, fallbackEngine string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if defaultEngine != "" {
		e.defaultSearchEngine = strings.ToLower(defaultEngine)
	}
	if fallbackEngine != "" {
		e.fallbackSearchEngine = strings.ToLower(fallbackEngine)
	}
}

func buildWebSearchItem(engine string, term string, isFallback bool) *LauncherItem {
	eng := strings.ToLower(strings.TrimSpace(engine))
	if eng == "none" {
		return nil
	}
	escaped := urlQueryEscape(term)
	idPrefix := "web:"
	score := 2450
	if isFallback {
		idPrefix = "web:fallback:"
		score = 10
	}

	switch eng {
	case "google":
		title := "Google 搜索：" + term
		sub := "使用默认浏览器在 Google 中搜索"
		if isFallback {
			title = fmt.Sprintf("Google 搜索「%s」", term)
			sub = "默认显示搜索引擎（可在 快速启动 设置中修改）"
		}
		return &LauncherItem{
			ID:       idPrefix + "google:" + term,
			Title:    title,
			Subtitle: sub,
			Action:   "https://www.google.com/search?q=" + escaped,
			Kind:     "web",
			Badge:    "Google",
			Score:    score,
		}
	case "baidu":
		title := "百度搜索：" + term
		sub := "使用默认浏览器在百度中搜索"
		if isFallback {
			title = fmt.Sprintf("百度搜索「%s」", term)
			sub = "默认显示搜索引擎（可在 快速启动 设置中修改）"
		}
		return &LauncherItem{
			ID:       idPrefix + "baidu:" + term,
			Title:    title,
			Subtitle: sub,
			Action:   "https://www.baidu.com/s?wd=" + escaped,
			Kind:     "web",
			Badge:    "百度",
			Score:    score,
		}
	case "bilibili":
		title := "B 站搜索：" + term
		sub := "使用默认浏览器在哔哩哔哩搜索视频与课程"
		if isFallback {
			title = fmt.Sprintf("B 站搜索「%s」", term)
			sub = "默认显示搜索引擎（可在 快速启动 设置中修改）"
		}
		return &LauncherItem{
			ID:       idPrefix + "bili:" + term,
			Title:    title,
			Subtitle: sub,
			Action:   "https://search.bilibili.com/all?keyword=" + escaped,
			Kind:     "web",
			Badge:    "B站",
			Score:    score,
		}
	case "github":
		title := "GitHub 搜索：" + term
		sub := "使用默认浏览器在 GitHub 中搜索仓库"
		if isFallback {
			title = fmt.Sprintf("GitHub 搜索「%s」", term)
			sub = "默认显示搜索引擎（可在 快速启动 设置中修改）"
		}
		return &LauncherItem{
			ID:       idPrefix + "gh:" + term,
			Title:    title,
			Subtitle: sub,
			Action:   "https://github.com/search?q=" + escaped,
			Kind:     "web",
			Badge:    "GitHub",
			Score:    score,
		}
	default: // "bing"
		title := "Bing 搜索：" + term
		sub := "使用默认浏览器在必应 (Bing) 中搜索"
		if isFallback {
			title = fmt.Sprintf("Bing 搜索「%s」", term)
			sub = "默认显示搜索引擎（支持 s / b / g / bd / bi / gh 快捷前缀）"
		}
		return &LauncherItem{
			ID:       idPrefix + "bing:" + term,
			Title:    title,
			Subtitle: sub,
			Action:   "https://www.bing.com/search?q=" + escaped,
			Kind:     "web",
			Badge:    "Bing",
			Score:    score,
		}
	}
}

func (e *LauncherEngine) attachIcons(items []LauncherItem) []LauncherItem {
	for i := range items {
		action := items[i].Action
		if action == "" || items[i].Kind == "areo" || items[i].Kind == "calc" || items[i].Kind == "web" || items[i].Kind == "colorpicker" || items[i].Kind == "colorpreview" || items[i].Kind == "colorvalue" || items[i].Kind == "screenshot" {
			continue
		}
		e.mu.RLock()
		cached, ok := e.iconCache[action]
		e.mu.RUnlock()
		if ok {
			items[i].IconData = cached
			continue
		}
		dataURI := ExtractFileIconDataURI(action)
		e.mu.Lock()
		e.iconCache[action] = dataURI
		e.mu.Unlock()
		items[i].IconData = dataURI
	}
	return items
}

var commonChineseAliases = map[string]string{
	"微信":     "weixin wx wechat",
	"企业微信":   "qiyeweixin qywx wecom",
	"qq":     "qq tencent",
	"qq音乐":   "qqyinyue qqyy music",
	"网易云音乐":  "wangyiyun wyy music cloudmusic",
	"哔哩哔哩":   "bilibili bz bili",
	"钉钉":     "dingding dd dingtalk",
	"飞书":     "feishu fs lark",
	"百度网盘":   "baiduwangpan bdwp netdisk",
	"剪映":     "jianying jy capcut",
	"wps":    "wps office word excel ppt",
	"记事本":    "jishiben jsb notepad",
	"计算器":    "jisuanqi jsq calc calculator",
	"画图":     "huatu ht mspaint paint",
	"截图":     "jietu jt snip",
	"终端":     "zhongduan zd terminal wt powershell cmd",
	"设置":     "shezhi sz settings",
	"控制面板":   "kongzhimianban kzmb control panel",
	"任务管理器":  "renwuguanliqi rwglq taskmgr task manager",
	"资源管理器":  "ziyuanguanliqi zyglq explorer file",
	"浏览器":    "liulanqi llq browser edge chrome",
	"腾讯会议":   "tengxunhuiyi txhy meeting",
	"迅雷":     "xunlei xl thunder",
	"抖音":     "douyin dy tiktok",
}

func enrichAliases(title string) string {
	lower := strings.ToLower(title)
	var extra []string
	// Build English word acronym (e.g. "Visual Studio Code" -> "vsc")
	words := strings.FieldsFunc(lower, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	if len(words) > 1 {
		var acr strings.Builder
		for _, w := range words {
			for _, r := range w {
				acr.WriteRune(r)
				break
			}
		}
		extra = append(extra, acr.String())
	}
	for k, v := range commonChineseAliases {
		if strings.Contains(lower, k) {
			extra = append(extra, v)
		}
	}
	return strings.Join(extra, " ")
}

func builtinLauncherItems() []LauncherItem {
	return []LauncherItem{
		{
			ID:       "tool:screenshot",
			Title:    "屏幕截图 · 窗口识别与拖拽框选",
			Subtitle: "自动框选窗口 / 自由拖拽放大镜截图，双击或回车复制，Ctrl+S 保存",
			Action:   "tool:screenshot",
			Kind:     "screenshot",
			Badge:    "截图",
			Aliases:  "screenshot snip capture screen ss jietu jt jieping jp zhuatu 截图 截屏 抓图 微信截图 截图工具",
		},
		{
			ID:       "tool:colorpicker",
			Title:    "屏幕颜色吸管 · 取色器",
			Subtitle: "吸管光标 + 像素级放大镜，左键复制 HEX，Tab 切换 RGB，Esc 取消",
			Action:   "tool:colorpicker",
			Kind:     "colorpicker",
			Badge:    "取色",
			Aliases:  "color colour colorpicker picker eyedropper pipette rgb hex ys yanse yans yansexiguan xiguan quse quseqi 颜色 吸管 取色 颜色吸管 取色器 色彩",
		},
		{ID: "areo:today", Title: "Areo DeskTop · 今日专注", Subtitle: "打开今日专注日程与时间线", Action: "areo:today", Kind: "areo", Badge: "专注", Aliases: "areo desktop focus jinri zhuanzhu todo"},
		{ID: "areo:review", Title: "Areo DeskTop · 复盘结账", Subtitle: "打开每日复盘结账本", Action: "areo:review", Kind: "areo", Badge: "复盘", Aliases: "areo review fupan jiezhang cuoti"},
		{ID: "areo:pill", Title: "Areo DeskTop · 灵动迷你浮窗", Subtitle: "切换为桌面边缘磁吸灵动岛", Action: "areo:pill", Kind: "areo", Badge: "浮窗", Aliases: "areo pill mini lingdongdao fuchuang"},
		{ID: "areo:preferences", Title: "Areo DeskTop · 软件首选项", Subtitle: "管理开机自启、快捷键与关闭行为", Action: "areo:preferences", Kind: "areo", Badge: "设置", Aliases: "areo settings preferences shouxuanxiang"},

		{ID: "sys:settings", Title: "Windows 设置", Subtitle: "打开系统设置 (ms-settings:)", Action: "ms-settings:", Kind: "system", Badge: "系统", Aliases: "settings shezhi sz system"},
		{ID: "sys:taskmgr", Title: "任务管理器", Subtitle: "查看进程与系统性能 (taskmgr)", Action: "taskmgr.exe", Kind: "system", Badge: "系统", Aliases: "taskmgr task manager renwuguanliqi rwglq"},
		{ID: "sys:calc", Title: "计算器", Subtitle: "打开 Windows 计算器 (calc)", Action: "calc.exe", Kind: "system", Badge: "工具", Aliases: "calc calculator jisuanqi jsq"},
		{ID: "sys:notepad", Title: "记事本", Subtitle: "快速新建文本笔记 (notepad)", Action: "notepad.exe", Kind: "system", Badge: "工具", Aliases: "notepad jishiben jsb"},
		{ID: "sys:explorer", Title: "文件资源管理器", Subtitle: "打开此电脑与文件夹 (explorer)", Action: "explorer.exe", Kind: "folder", Badge: "文件", Aliases: "explorer file ziyuanguanliqi zyglq wenjian"},
		{ID: "sys:terminal", Title: "Windows 终端 / PowerShell", Subtitle: "打开命令行终端", Action: "powershell.exe", Kind: "system", Badge: "终端", Aliases: "terminal wt powershell cmd zhongduan zd"},
		{ID: "sys:control", Title: "控制面板", Subtitle: "打开经典控制面板 (control)", Action: "control.exe", Kind: "system", Badge: "系统", Aliases: "control panel kongzhimianban kzmb"},
		{ID: "sys:paint", Title: "画图", Subtitle: "打开 Windows 画图 (mspaint)", Action: "mspaint.exe", Kind: "system", Badge: "工具", Aliases: "paint mspaint huatu ht"},
	}
}

// RebuildIndex scans Windows Start Menu & Desktop shortcuts asynchronously like Flow Launcher.
func (e *LauncherEngine) RebuildIndex() int {
	seen := map[string]bool{}
	collected := make([]LauncherItem, 0, 256)

	for _, item := range builtinLauncherItems() {
		key := strings.ToLower(item.Title)
		seen[key] = true
		collected = append(collected, item)
	}

	programData := os.Getenv("ProgramData")
	appData := os.Getenv("APPDATA")
	userProfile := os.Getenv("USERPROFILE")
	publicDir := os.Getenv("PUBLIC")

	roots := []string{}
	if programData != "" {
		roots = append(roots, filepath.Join(programData, `Microsoft\Windows\Start Menu\Programs`))
	}
	if appData != "" {
		roots = append(roots, filepath.Join(appData, `Microsoft\Windows\Start Menu\Programs`))
	}
	if userProfile != "" {
		roots = append(roots, filepath.Join(userProfile, `Desktop`))
	}
	if publicDir != "" {
		roots = append(roots, filepath.Join(publicDir, `Desktop`))
	}

	skipKeywords := []string{"uninstall", "卸载", "readme", "help", "manual", "license", "documentation", "release notes"}

	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil || d == nil {
				return nil
			}
			if d.IsDir() {
				return nil
			}
			ext := strings.ToLower(filepath.Ext(d.Name()))
			if ext != ".lnk" && ext != ".url" && ext != ".exe" && ext != ".appref-ms" {
				return nil
			}

			baseName := strings.TrimSuffix(d.Name(), filepath.Ext(d.Name()))
			lowerName := strings.ToLower(baseName)
			for _, sk := range skipKeywords {
				if strings.Contains(lowerName, sk) {
					return nil
				}
			}

			if seen[lowerName] {
				return nil
			}
			seen[lowerName] = true

			parentName := filepath.Base(filepath.Dir(path))
			subtitle := path
			if parentName != "" && parentName != "Programs" && parentName != "Desktop" {
				subtitle = fmt.Sprintf("%s · %s", parentName, filepath.Base(path))
			}

			collected = append(collected, LauncherItem{
				ID:       "app:" + path,
				Title:    baseName,
				Subtitle: subtitle,
				Action:   path,
				Kind:     "app",
				Badge:    "应用",
				Aliases:  enrichAliases(baseName + " " + parentName),
			})
			return nil
		})
	}

	e.mu.Lock()
	e.items = collected
	e.mu.Unlock()
	return len(collected)
}

func (e *LauncherEngine) IndexCount() int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return len(e.items)
}

func (e *LauncherEngine) RecordLaunch(id string) {
	e.mu.Lock()
	e.launchCount[id]++
	e.mu.Unlock()
}

func (e *LauncherEngine) SnapshotCounts() map[string]int {
	e.mu.RLock()
	defer e.mu.RUnlock()
	cp := make(map[string]int, len(e.launchCount))
	for k, v := range e.launchCount {
		cp[k] = v
	}
	return cp
}

// fuzzyScore computes a Flow-Launcher-style match score (0 means no match).
func fuzzyScore(query, target string) int {
	if query == "" || target == "" {
		return 0
	}
	q := strings.ToLower(query)
	t := strings.ToLower(target)

	if t == q {
		return 1400
	}
	if strings.HasPrefix(t, q) {
		return 1100 - len(t)
	}
	if idx := strings.Index(t, q); idx >= 0 {
		// Bonus when match starts right after space / separator
		bonus := 0
		if idx > 0 {
			prev := t[idx-1]
			if prev == ' ' || prev == '-' || prev == '_' || prev == '.' {
				bonus = 180
			}
		}
		return 700 + bonus - idx*4
	}

	// Subsequence match (e.g. "vsc" -> "visual studio code", "wx" -> "weixin")
	qRunes := []rune(q)
	tRunes := []rune(t)
	qi := 0
	consecutive := 0
	score := 260
	for ti := 0; ti < len(tRunes) && qi < len(qRunes); ti++ {
		if tRunes[ti] == qRunes[qi] {
			qi++
			consecutive++
			score += 24 + consecutive*12
			if ti == 0 || tRunes[ti-1] == ' ' || tRunes[ti-1] == '-' || tRunes[ti-1] == '_' {
				score += 45
			}
		} else {
			consecutive = 0
			score -= 2
		}
	}
	if qi == len(qRunes) {
		if score < 50 {
			return 50
		}
		return score
	}
	return 0
}

func (e *LauncherEngine) Search(rawQuery string, limit int) []LauncherItem {
	if limit <= 0 {
		limit = 7
	}
	q := strings.TrimSpace(rawQuery)

	e.mu.RLock()
	items := make([]LauncherItem, 0, len(e.items))
	for _, it := range e.items {
		if !e.hiddenIDs[it.ID] {
			items = append(items, it)
		}
	}
	counts := make(map[string]int, len(e.launchCount))
	for k, v := range e.launchCount {
		counts[k] = v
	}
	pinnedID := e.pinnedByQuery[strings.ToLower(q)]
	defaultEngine := e.defaultSearchEngine
	fallbackEngine := e.fallbackSearchEngine
	e.mu.RUnlock()

	// Empty query: show top most-used apps + Areo quick actions
	if q == "" {
		sort.SliceStable(items, func(i, j int) bool {
			ci := counts[items[i].ID]
			cj := counts[items[j].ID]
			if ci != cj {
				return ci > cj
			}
			if items[i].Kind == "areo" && items[j].Kind != "areo" {
				return true
			}
			if items[j].Kind == "areo" && items[i].Kind != "areo" {
				return false
			}
			return items[i].Title < items[j].Title
		})
		if len(items) > 5 {
			items = items[:5]
		}
		return e.attachIcons(items)
	}

	results := make([]LauncherItem, 0, limit+4)

	// 1. Built-in instant calculator plugin (e.g. "= 2+3*4" or "(15+25)/2" or "sqrt(144)")
	expr := strings.TrimSpace(strings.TrimPrefix(q, "="))
	if val, ok := evalMathExpr(expr); ok {
		formatted := formatCalcResult(val)
		results = append(results, LauncherItem{
			ID:       "calc:" + formatted,
			Title:    fmt.Sprintf("= %s", formatted),
			Subtitle: fmt.Sprintf("计算结果（回车复制到剪贴板）· 算式：%s", expr),
			Action:   "calc:" + formatted,
			Kind:     "calc",
			Badge:    "计算",
			Score:    2500,
		})
	}

	// 1.5 Quick color viewer (color / ys + HEX / RGB / HSL, or bare #hex / rgb() / hsl())
	if colorItems, ok := detectColorQuery(q); ok {
		results = append(results, colorItems...)
	}

	// 2. Quick web search prefix plugins (s / b / g / bd / bi / gh)
	lowerQ := strings.ToLower(q)
	hasExplicitSearchPrefix := false
	if strings.HasPrefix(lowerQ, "s ") && len(q) > 2 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[2:])
		if item := buildWebSearchItem(defaultEngine, term, false); item != nil {
			results = append(results, *item)
		}
	} else if strings.HasPrefix(lowerQ, "b ") && len(q) > 2 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[2:])
		if item := buildWebSearchItem("bing", term, false); item != nil {
			results = append(results, *item)
		}
	} else if strings.HasPrefix(lowerQ, "g ") && len(q) > 2 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[2:])
		if item := buildWebSearchItem("google", term, false); item != nil {
			results = append(results, *item)
		}
	} else if strings.HasPrefix(lowerQ, "bd ") && len(q) > 3 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[3:])
		if item := buildWebSearchItem("baidu", term, false); item != nil {
			results = append(results, *item)
		}
	} else if strings.HasPrefix(lowerQ, "bi ") && len(q) > 3 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[3:])
		if item := buildWebSearchItem("bilibili", term, false); item != nil {
			results = append(results, *item)
		}
	} else if strings.HasPrefix(lowerQ, "gh ") && len(q) > 3 {
		hasExplicitSearchPrefix = true
		term := strings.TrimSpace(q[3:])
		if item := buildWebSearchItem("github", term, false); item != nil {
			results = append(results, *item)
		}
	}

	// 3. Direct URL or local file/folder path
	if looksLikeURL(q) {
		target := q
		if !strings.HasPrefix(lowerQ, "http://") && !strings.HasPrefix(lowerQ, "https://") {
			target = "https://" + q
		}
		results = append(results, LauncherItem{
			ID:       "url:" + target,
			Title:    "打开网页：" + q,
			Subtitle: target,
			Action:   target,
			Kind:     "web",
			Badge:    "网址",
			Score:    2200,
		})
	} else if len(q) >= 3 && q[1] == ':' && (q[2] == '\\' || q[2] == '/') {
		results = append(results, LauncherItem{
			ID:       "path:" + q,
			Title:    "打开路径：" + q,
			Subtitle: "在资源管理器中打开该目录或文件",
			Action:   q,
			Kind:     "folder",
			Badge:    "路径",
			Score:    2200,
		})
	}

	// 4. Score all indexed local apps, system tools, and Areo commands (also supports space-separated pinyin like "yan s" -> "yanse")
	qNoSpace := strings.ReplaceAll(q, " ", "")
	for _, item := range items {
		sTitle := fuzzyScore(q, item.Title)
		if qNoSpace != q && qNoSpace != "" {
			if sc := fuzzyScore(qNoSpace, strings.ReplaceAll(item.Title, " ", "")); sc > sTitle {
				sTitle = sc
			}
		}
		sAlias := 0
		if item.Aliases != "" {
			for _, token := range strings.Fields(item.Aliases) {
				if sc := fuzzyScore(q, token); sc > sAlias {
					sAlias = sc
				}
				if qNoSpace != q && qNoSpace != "" {
					if sc := fuzzyScore(qNoSpace, token); sc > sAlias {
						sAlias = sc
					}
				}
			}
		}
		best := sTitle
		if sAlias > best {
			best = sAlias - 40 // Slight preference to direct title matches
		}
		isPinned := pinnedID != "" && item.ID == pinnedID
		if best <= 0 && !isPinned {
			continue
		}
		// Boost frequently used apps (Flow Launcher MRU ranking)
		usageBoost := counts[item.ID] * 95
		if usageBoost > 600 {
			usageBoost = 600
		}
		item.Score = best + usageBoost
		if isPinned {
			item.Pinned = true
			item.Score += 10000
		}
		results = append(results, item)
	}

	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score != results[j].Score {
			return results[i].Score > results[j].Score
		}
		return len(results[i].Title) < len(results[j].Title)
	})

	if len(results) > limit {
		results = results[:limit]
	}

	// Fallback web search capsule when local matches are sparse (respects configured default display engine)
	if len(results) < 3 && !hasExplicitSearchPrefix {
		if fb := buildWebSearchItem(fallbackEngine, q, true); fb != nil {
			results = append(results, *fb)
		}
	}

	return e.attachIcons(results)
}

func looksLikeURL(s string) bool {
	if strings.Contains(s, " ") {
		return false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
		return true
	}
	for _, tld := range []string{".com", ".cn", ".org", ".net", ".io", ".dev", ".edu"} {
		if strings.HasSuffix(lower, tld) || strings.Contains(lower, tld+"/") {
			return true
		}
	}
	return false
}

func urlQueryEscape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else if c == ' ' {
			b.WriteByte('+')
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// --- Lightweight Recursive-Descent Math Evaluator (supports +, -, *, /, ^, (), sqrt, sin, cos, ln, pi) ---

func evalMathExpr(input string) (float64, bool) {
	s := strings.TrimSpace(input)
	if s == "" {
		return 0, false
	}
	// Require at least one operator or function call so plain numbers like "2026" don't pop up calculator
	hasOp := strings.ContainsAny(s, "+-*/^()")
	if !hasOp {
		return 0, false
	}
	p := &mathParser{src: strings.ReplaceAll(s, " ", "")}
	val, ok := p.parseAddSub()
	if !ok || p.pos != len(p.src) || math.IsNaN(val) || math.IsInf(val, 0) {
		return 0, false
	}
	return val, true
}

func formatCalcResult(v float64) string {
	if math.Abs(v-math.Round(v)) < 1e-10 {
		return strconv.FormatInt(int64(math.Round(v)), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

type mathParser struct {
	src string
	pos int
}

func (p *mathParser) parseAddSub() (float64, bool) {
	left, ok := p.parseMulDiv()
	if !ok {
		return 0, false
	}
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch != '+' && ch != '-' {
			break
		}
		p.pos++
		right, ok := p.parseMulDiv()
		if !ok {
			return 0, false
		}
		if ch == '+' {
			left += right
		} else {
			left -= right
		}
	}
	return left, true
}

func (p *mathParser) parseMulDiv() (float64, bool) {
	left, ok := p.parsePow()
	if !ok {
		return 0, false
	}
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch != '*' && ch != '/' {
			break
		}
		p.pos++
		right, ok := p.parsePow()
		if !ok {
			return 0, false
		}
		if ch == '*' {
			left *= right
		} else {
			if right == 0 {
				return 0, false
			}
			left /= right
		}
	}
	return left, true
}

func (p *mathParser) parsePow() (float64, bool) {
	base, ok := p.parseUnary()
	if !ok {
		return 0, false
	}
	if p.pos < len(p.src) && p.src[p.pos] == '^' {
		p.pos++
		exp, ok := p.parsePow()
		if !ok {
			return 0, false
		}
		return math.Pow(base, exp), true
	}
	return base, true
}

func (p *mathParser) parseUnary() (float64, bool) {
	if p.pos < len(p.src) && p.src[p.pos] == '-' {
		p.pos++
		v, ok := p.parseUnary()
		return -v, ok
	}
	if p.pos < len(p.src) && p.src[p.pos] == '+' {
		p.pos++
		return p.parseUnary()
	}
	return p.parsePrimary()
}

func (p *mathParser) parsePrimary() (float64, bool) {
	if p.pos >= len(p.src) {
		return 0, false
	}
	if p.src[p.pos] == '(' {
		p.pos++
		v, ok := p.parseAddSub()
		if !ok || p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, false
		}
		p.pos++
		return v, true
	}
	// Functions & constants
	start := p.pos
	for p.pos < len(p.src) && unicode.IsLetter(rune(p.src[p.pos])) {
		p.pos++
	}
	if p.pos > start {
		name := strings.ToLower(p.src[start:p.pos])
		if name == "pi" {
			return math.Pi, true
		}
		if name == "e" {
			return math.E, true
		}
		if p.pos >= len(p.src) || p.src[p.pos] != '(' {
			return 0, false
		}
		p.pos++
		arg, ok := p.parseAddSub()
		if !ok || p.pos >= len(p.src) || p.src[p.pos] != ')' {
			return 0, false
		}
		p.pos++
		switch name {
		case "sqrt":
			return math.Sqrt(arg), true
		case "sin":
			return math.Sin(arg), true
		case "cos":
			return math.Cos(arg), true
		case "tan":
			return math.Tan(arg), true
		case "ln":
			return math.Log(arg), true
		case "log":
			return math.Log10(arg), true
		case "abs":
			return math.Abs(arg), true
		default:
			return 0, false
		}
	}

	// Number
	numStart := p.pos
	hasDot := false
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch >= '0' && ch <= '9' {
			p.pos++
		} else if ch == '.' && !hasDot {
			hasDot = true
			p.pos++
		} else {
			break
		}
	}
	if p.pos == numStart {
		return 0, false
	}
	v, err := strconv.ParseFloat(p.src[numStart:p.pos], 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
