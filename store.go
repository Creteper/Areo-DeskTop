package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Store struct {
	mu       sync.RWMutex
	filePath string
	state    AppState
}

func DefaultBlocks() []ScheduleBlock {
	return []ScheduleBlock{
		{
			ID:            "morning-learn",
			StartTime:     "10:00",
			EndTime:       "12:00",
			Title:         "学新知识 · 推导理解",
			Subtitle:      "上午黄金深度专注时段",
			Description:   "跟着学新知识、推导理解（上午精力最干净，适合啃新概念）。",
			Tip:           "保持手机静音，优先把核心概念与公式推导链条吃透，不急于刷题。",
			Category:      "learn",
			AccentColor:   "#007AFF",
			DurationLabel: "2h",
			Enabled:       true,
		},
		{
			ID:            "afternoon-practice-1",
			StartTime:     "14:00",
			EndTime:       "15:15",
			Title:         "独立做题 · 上半场",
			Subtitle:      "巩固当天与前几天的计算套路",
			Description:   "独立做题巩固当天和前几天的计算套路，刻意不看答案独立推演。",
			Tip:           "遇到卡壳超过 5 分钟先标记到「复盘结账」，留到 16:30 统一拆解。",
			Category:      "practice",
			AccentColor:   "#5856D6",
			DurationLabel: "1h 15m",
			Enabled:       true,
		},
		{
			ID:            "afternoon-break",
			StartTime:     "15:15",
			EndTime:       "15:30",
			Title:         "中场休息 · 15 分钟",
			Subtitle:      "短暂抽离，恢复计算专注度",
			Description:   "15:15 左右休 10～15 分钟：起身活动、喝杯水、远眺放松眼睛。",
			Tip:           "避免刷高刺激短视频，让工作记忆自然整理刚才做过的题型。",
			Category:      "break",
			AccentColor:   "#34C759",
			DurationLabel: "15m",
			Enabled:       true,
		},
		{
			ID:            "afternoon-practice-2",
			StartTime:     "15:30",
			EndTime:       "16:30",
			Title:         "独立做题 · 下半场",
			Subtitle:      "延续手感，强化计算速度与准确率",
			Description:   "继续独立做题，巩固当天和前几天的计算套路，保持完整解题步骤。",
			Tip:           "注重每一步变形的严谨性，把容易算错的符号或边界条件随手记下。",
			Category:      "practice",
			AccentColor:   "#5856D6",
			DurationLabel: "1h",
			Enabled:       true,
		},
		{
			ID:            "evening-review",
			StartTime:     "16:30",
			EndTime:       "17:00",
			Title:         "每日复盘 · 当天结账",
			Subtitle:      "只做复盘，绝不留债到明天",
			Description:   "只做复盘——把当天卡壳和算错的题重算一遍，当天结账。",
			Tip:           "合上答案从头重算一遍错题，全部打勾结账后就可以安心结束今天！",
			Category:      "review",
			AccentColor:   "#FF9500",
			DurationLabel: "0.5h",
			Enabled:       true,
		},
	}
}

func DefaultAIProviders() []AIProvider {
	return []AIProvider{
		{
			ID:          "openai",
			Name:        "OpenAI",
			Protocol:    "openai",
			BaseURL:     "https://api.openai.com/v1",
			RequiresKey: true,
		},
		{
			ID:          "anthropic",
			Name:        "Anthropic",
			Protocol:    "anthropic",
			BaseURL:     "https://api.anthropic.com",
			RequiresKey: true,
		},
		{
			ID:          "gemini",
			Name:        "Gemini",
			Protocol:    "gemini",
			BaseURL:     "https://generativelanguage.googleapis.com/v1beta",
			RequiresKey: true,
		},
		{
			ID:          "deepseek",
			Name:        "DeepSeek",
			Protocol:    "openai",
			BaseURL:     "https://api.deepseek.com/v1",
			RequiresKey: true,
		},
		{
			ID:          "ollama",
			Name:        "Ollama",
			Protocol:    "ollama",
			BaseURL:     "http://localhost:11434",
			RequiresKey: false,
		},
	}
}

func mergeDefaultAIProviders(existing []AIProvider) []AIProvider {
	defaults := DefaultAIProviders()
	byID := make(map[string]AIProvider, len(existing))
	var customs []AIProvider
	for _, p := range existing {
		if p.IsCustom {
			if p.Protocol != "anthropic" {
				p.Protocol = "openai"
			}
			customs = append(customs, p)
		} else {
			byID[p.ID] = p
		}
	}
	out := make([]AIProvider, 0, len(defaults)+len(customs))
	for _, d := range defaults {
		if cur, ok := byID[d.ID]; ok {
			cur.Name = d.Name
			cur.Protocol = d.Protocol
			cur.RequiresKey = d.RequiresKey
			cur.IsCustom = false
			if cur.BaseURL == "" {
				cur.BaseURL = d.BaseURL
			}
			out = append(out, cur)
		} else {
			out = append(out, d)
		}
	}
	out = append(out, customs...)
	return out
}

func DefaultSettings() AppSettings {
	return AppSettings{
		StartDate:             "2026-12-14", // 下周一
		AutoStart:             true,
		AutoUpdate:            true,
		GlobalPopupEnabled:           true,
		ReminderStyle:                "modal",
		ToastPosition:                "top-center",
		SoundEnabled:                 true,
		SnoozeMinutes:         5,
		WorkdaysOnly:          false,
		MinimizeToTrayOnClose: true,
		CloseBehavior:         "ask",
		LauncherEnabled:              true,
		LauncherHotkey:               "Ctrl+Space",
		ScreenshotEnabled:            true,
		ScreenshotHotkey:             "Ctrl+Shift+A",
		AIProviders:                  DefaultAIProviders(),
		TranslateTargetLang:          "简体中文",
		LauncherTheme:          "heroui-default",
		LauncherSelectionStyle: "accent-fill",
		LauncherRadius:         "full",
		LauncherWidth:          660,
		LauncherMaxResults:           7,
		LauncherShowSubtitle:         true,
		LauncherDefaultSearchEngine:  "bing",
		LauncherFallbackSearchEngine: "bing",
	}
}

func NewStore() (*Store, error) {
	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = "."
	}
	appDir := filepath.Join(configDir, "Areo DeskTop")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		// Fallback to workspace/current directory if AppData is unavailable
		appDir = filepath.Join(".", ".areo-desktop-data")
		_ = os.MkdirAll(appDir, 0o755)
	}

	filePath := filepath.Join(appDir, "state.json")

	// Migrate state.json from legacy "Areo TODO" directory if new file doesn't exist yet
	if _, statErr := os.Stat(filePath); os.IsNotExist(statErr) {
		legacyPath := filepath.Join(configDir, "Areo TODO", "state.json")
		if raw, readErr := os.ReadFile(legacyPath); readErr == nil && len(raw) > 0 {
			_ = os.WriteFile(filePath, raw, 0o644)
		}
	}
	s := &Store{
		filePath: filePath,
		state: AppState{
			Blocks:                DefaultBlocks(),
			Settings:              DefaultSettings(),
			Logs:                  map[string]*DailyLog{},
			TimelineItems:         []TimelineItem{},
			LauncherCounts:        map[string]int{},
			LauncherHiddenIDs:     []string{},
			LauncherPinnedByQuery: map[string]string{},
		},
	}

	if err := s.load(); err != nil {
		_ = s.saveLocked()
	}
	return s, nil
}

func (s *Store) FilePath() string {
	return s.filePath
}

func (s *Store) load() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	var loaded AppState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return err
	}
	if len(loaded.Blocks) == 0 {
		loaded.Blocks = DefaultBlocks()
	}
	if loaded.Settings.StartDate == "" {
		loaded.Settings.StartDate = DefaultSettings().StartDate
	}
	if loaded.Settings.SnoozeMinutes <= 0 {
		loaded.Settings.SnoozeMinutes = 5
	}
	if loaded.Settings.CloseBehavior == "" {
		loaded.Settings.CloseBehavior = "ask"
	}
	if loaded.Settings.ReminderStyle == "" {
		loaded.Settings.ReminderStyle = "modal"
	}
	if loaded.Settings.ToastPosition == "" {
		loaded.Settings.ToastPosition = "top-center"
	}
	if loaded.Settings.LauncherHotkey == "" {
		loaded.Settings.LauncherHotkey = "Ctrl+Space"
		loaded.Settings.LauncherEnabled = true
	}
	if loaded.Settings.ScreenshotHotkey == "" {
		loaded.Settings.ScreenshotHotkey = "Ctrl+Shift+A"
		loaded.Settings.ScreenshotEnabled = true
	}
	loaded.Settings.AIProviders = mergeDefaultAIProviders(loaded.Settings.AIProviders)
	for i := range loaded.Settings.AIProviders {
		loaded.Settings.AIProviders[i].APIKey = decryptLocalSecret(loaded.Settings.AIProviders[i].APIKey)
		loaded.Settings.AIProviders[i].AccountToken = decryptLocalSecret(loaded.Settings.AIProviders[i].AccountToken)
		loaded.Settings.AIProviders[i].AccountLoggedIn = loaded.Settings.AIProviders[i].AccountToken != ""
	}
	if loaded.Settings.TranslateTargetLang == "" {
		loaded.Settings.TranslateTargetLang = "简体中文"
	}
	if loaded.Settings.LauncherTheme == "" {
		loaded.Settings.LauncherTheme = "heroui-default"
		loaded.Settings.LauncherShowSubtitle = true
	}
	if loaded.Settings.LauncherSelectionStyle == "" {
		loaded.Settings.LauncherSelectionStyle = "accent-fill"
	}
	if loaded.Settings.LauncherRadius == "" {
		loaded.Settings.LauncherRadius = "full"
	}
	if loaded.Settings.LauncherWidth < 500 || loaded.Settings.LauncherWidth > 860 {
		loaded.Settings.LauncherWidth = 660
	}
	if loaded.Settings.LauncherMaxResults < 3 || loaded.Settings.LauncherMaxResults > 10 {
		loaded.Settings.LauncherMaxResults = 7
	}
	if loaded.Settings.LauncherDefaultSearchEngine == "" {
		loaded.Settings.LauncherDefaultSearchEngine = "bing"
	}
	if loaded.Settings.LauncherFallbackSearchEngine == "" {
		loaded.Settings.LauncherFallbackSearchEngine = "bing"
	}
	if loaded.Logs == nil {
		loaded.Logs = map[string]*DailyLog{}
	}
	if loaded.TimelineItems == nil {
		loaded.TimelineItems = []TimelineItem{}
	}
	if loaded.LauncherCounts == nil {
		loaded.LauncherCounts = map[string]int{}
	}
	if loaded.LauncherHiddenIDs == nil {
		loaded.LauncherHiddenIDs = []string{}
	}
	if loaded.LauncherPinnedByQuery == nil {
		loaded.LauncherPinnedByQuery = map[string]string{}
	}
	s.state = loaded
	return nil
}

func (s *Store) saveLocked() error {
	// Never persist plaintext AI API keys to disk: encrypt with Windows DPAPI before marshaling.
	diskState := s.state
	if len(s.state.Settings.AIProviders) > 0 {
		encProviders := make([]AIProvider, len(s.state.Settings.AIProviders))
		copy(encProviders, s.state.Settings.AIProviders)
		for i := range encProviders {
			if encProviders[i].APIKey != "" {
				encProviders[i].APIKey = encryptLocalSecret(encProviders[i].APIKey)
			}
			if encProviders[i].AccountToken != "" {
				encProviders[i].AccountToken = encryptLocalSecret(encProviders[i].AccountToken)
			}
		}
		diskState.Settings.AIProviders = encProviders
	}
	data, err := json.MarshalIndent(diskState, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := s.filePath + ".tmp"
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmpPath, s.filePath)
}

func (s *Store) ensureLogLocked(date string) *DailyLog {
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	log, ok := s.state.Logs[date]
	if !ok || log == nil {
		log = &DailyLog{
			Date:              date,
			CompletedBlockIDs: []string{},
			SkippedBlockIDs:   []string{},
			UncheckedBlockIDs: []string{},
			TriggeredKeys:     []string{},
			Todos:             []TodoItem{},
			Reviews:           []ReviewItem{},
		}
		s.state.Logs[date] = log
	}
	if log.CompletedBlockIDs == nil {
		log.CompletedBlockIDs = []string{}
	}
	if log.SkippedBlockIDs == nil {
		log.SkippedBlockIDs = []string{}
	}
	if log.UncheckedBlockIDs == nil {
		log.UncheckedBlockIDs = []string{}
	}
	if log.TriggeredKeys == nil {
		log.TriggeredKeys = []string{}
	}
	if log.Todos == nil {
		log.Todos = []TodoItem{}
	}
	if log.Reviews == nil {
		log.Reviews = []ReviewItem{}
	}
	return log
}

func (s *Store) Snapshot() AppState {
	s.mu.Lock()
	defer s.mu.Unlock()
	today := time.Now().Format("2006-01-02")
	s.ensureLogLocked(today)

	// Deep copy via JSON to ensure safe concurrency; scrub raw AccountToken so frontend JS never receives it.
	raw, _ := json.Marshal(s.state)
	var cp AppState
	_ = json.Unmarshal(raw, &cp)
	for i := range cp.Settings.AIProviders {
		cp.Settings.AIProviders[i].AccountLoggedIn = cp.Settings.AIProviders[i].AccountToken != ""
		cp.Settings.AIProviders[i].AccountToken = ""
	}
	return cp
}

// GetProviderAccountToken reads the decrypted account token directly in Go memory (never exposed to JS).
func (s *Store) GetProviderAccountToken(providerID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, p := range s.state.Settings.AIProviders {
		if p.ID == providerID {
			return p.AccountToken
		}
	}
	return ""
}

func (s *Store) Update(fn func(state *AppState) error) (AppState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := fn(&s.state); err != nil {
		return s.state, err
	}
	if err := s.saveLocked(); err != nil {
		return s.state, err
	}

	raw, _ := json.Marshal(s.state)
	var cp AppState
	_ = json.Unmarshal(raw, &cp)
	for i := range cp.Settings.AIProviders {
		cp.Settings.AIProviders[i].AccountLoggedIn = cp.Settings.AIProviders[i].AccountToken != ""
		cp.Settings.AIProviders[i].AccountToken = ""
	}
	return cp, nil
}
