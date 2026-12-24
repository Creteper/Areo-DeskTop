package main

type ScheduleBlock struct {
	ID            string `json:"id"`
	StartTime     string `json:"startTime"`
	EndTime       string `json:"endTime"`
	Title         string `json:"title"`
	Subtitle      string `json:"subtitle"`
	Description   string `json:"description"`
	Tip           string `json:"tip"`
	Category      string `json:"category"` // learn | practice | break | review
	AccentColor   string `json:"accentColor"`
	DurationLabel string `json:"durationLabel"`
	Enabled       bool   `json:"enabled"`
}

type TodoItem struct {
	ID        string `json:"id"`
	BlockID   string `json:"blockId"`
	Title     string `json:"title"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"createdAt"`
}

type ReviewItem struct {
	ID        string `json:"id"`
	Date      string `json:"date"`
	Topic     string `json:"topic"`
	Reason    string `json:"reason"`
	Resolved  bool   `json:"resolved"`
	CreatedAt string `json:"createdAt"`
}

type TimelineItem struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	StartDate string `json:"startDate"` // YYYY-MM-DD
	EndDate   string `json:"endDate"`   // YYYY-MM-DD (inclusive)
	Color     string `json:"color"`
	Done      bool   `json:"done"`
}

type AppSettings struct {
	StartDate             string `json:"startDate"` // YYYY-MM-DD, default 2026-12-14 (Next Monday)
	AutoStart             bool   `json:"autoStart"`
	AutoUpdate            bool   `json:"autoUpdate"`
	GlobalPopupEnabled           bool   `json:"globalPopupEnabled"`
	ReminderStyle                string `json:"reminderStyle"` // "modal" | "toast"
	ToastPosition                string `json:"toastPosition"` // "top-center" | "top-left" | "top-right" | "bottom-left" | "bottom-right"
	SoundEnabled                 bool   `json:"soundEnabled"`
	SnoozeMinutes         int    `json:"snoozeMinutes"`
	WorkdaysOnly          bool   `json:"workdaysOnly"`
	MinimizeToTrayOnClose bool   `json:"minimizeToTrayOnClose"`
	CloseBehavior         string `json:"closeBehavior"` // "ask" | "tray" | "quit"
	LauncherEnabled              bool   `json:"launcherEnabled"`
	LauncherHotkey               string `json:"launcherHotkey"`               // preset or custom hotkey, e.g. "Ctrl+Space", "Alt+Q"
	ScreenshotEnabled            bool         `json:"screenshotEnabled"`            // global screenshot hotkey toggle
	ScreenshotHotkey             string       `json:"screenshotHotkey"`             // preset or custom hotkey, e.g. "Ctrl+Shift+A", "F1"
	AIProviders                  []AIProvider `json:"aiProviders"`                  // built-in & custom AI providers
	TranslateProviderID          string       `json:"translateProviderId"`          // selected provider ID for screenshot translation
	TranslateModel               string       `json:"translateModel"`               // selected model ID for screenshot translation
	TranslateTargetLang          string       `json:"translateTargetLang"`          // e.g. "简体中文" | "English" | "日本語" | "한국어"
	LauncherTheme          string `json:"launcherTheme"`          // "heroui-default" | "obsidian" | "graphite"
	LauncherSelectionStyle string `json:"launcherSelectionStyle"` // "accent-fill" | "border" | "soft"
	LauncherRadius         string `json:"launcherRadius"`         // "full" | "2xl" | "xl"
	LauncherWidth          int    `json:"launcherWidth"`          // 580 | 660 | 740
	LauncherMaxResults           int    `json:"launcherMaxResults"`           // 5..8
	LauncherShowSubtitle         bool   `json:"launcherShowSubtitle"`         // show subtitle path/description
	LauncherDefaultSearchEngine  string `json:"launcherDefaultSearchEngine"`  // engine for `s <query>`: bing | google | baidu | bilibili | github
	LauncherFallbackSearchEngine string `json:"launcherFallbackSearchEngine"` // default shown fallback engine: bing | google | baidu | bilibili | github | none
}

type DailyLog struct {
	Date              string       `json:"date"`
	CompletedBlockIDs []string     `json:"completedBlockIds"`
	SkippedBlockIDs   []string     `json:"skippedBlockIds"`
	UncheckedBlockIDs []string     `json:"uncheckedBlockIds"`
	Rested            bool         `json:"rested"`
	TriggeredKeys     []string     `json:"triggeredKeys"`
	Todos             []TodoItem   `json:"todos"`
	Reviews           []ReviewItem `json:"reviews"`
}

type AppState struct {
	Blocks                []ScheduleBlock      `json:"blocks"`
	Settings              AppSettings          `json:"settings"`
	Logs                  map[string]*DailyLog `json:"logs"`
	TimelineItems         []TimelineItem       `json:"timelineItems"`
	LauncherCounts        map[string]int       `json:"launcherCounts"`
	LauncherHiddenIDs     []string             `json:"launcherHiddenIds"`
	LauncherPinnedByQuery map[string]string    `json:"launcherPinnedByQuery"`
}

type PopupPayload struct {
	TriggerID   string        `json:"triggerId"`
	Block       ScheduleBlock `json:"block"`
	Kind        string        `json:"kind"`  // start | break | wrapup | snooze | preview
	Style       string        `json:"style"` // modal | toast
	Title       string        `json:"title"`
	Message     string        `json:"message"`
	TriggeredAt string        `json:"triggeredAt"`
	IsPreview   bool          `json:"isPreview"`
}

type PillState struct {
	Dock      string `json:"dock"`      // "top-center" | "top-left" | "top-right" | "left" | "right"
	Collapsed bool   `json:"collapsed"` // true when retracted into Dynamic Island notch / side edge handle
}

type RuntimeStatus struct {
	NowISO           string         `json:"nowIso"`
	TodayDate        string         `json:"todayDate"`
	WeekdayLabel     string         `json:"weekdayLabel"`
	CurrentTime      string         `json:"currentTime"`
	ScheduleActive           bool           `json:"scheduleActive"`
	RestedToday              bool           `json:"restedToday"`
	TotalStudyDays           int            `json:"totalStudyDays"`
	CurrentStreakDays        int            `json:"currentStreakDays"`
	DaysUntilStart           int            `json:"daysUntilStart"`
	ActiveBlock      *ScheduleBlock `json:"activeBlock"`
	ActiveProgress   float64        `json:"activeProgress"`
	RemainingSeconds int            `json:"remainingSeconds"`
	NextBlock        *ScheduleBlock `json:"nextBlock"`
	SecondsToNext    int            `json:"secondsToNext"`
	WindowMode               string         `json:"windowMode"`
	PillState                PillState      `json:"pillState"`
	ActivePopup              *PopupPayload  `json:"activePopup"`
	AutoStartReg             bool           `json:"autoStartReg"`
	LauncherIndexCount         int            `json:"launcherIndexCount"`
	LauncherHotkeyRegistered   bool           `json:"launcherHotkeyRegistered"`
	ScreenshotHotkeyRegistered bool           `json:"screenshotHotkeyRegistered"`
	ExecutablePath           string         `json:"executablePath"`
	DataFilePath             string         `json:"dataFilePath"`
	AppVersion               string         `json:"appVersion"`
}

type OCRWord struct {
	Text   string  `json:"text"`
	X      float64 `json:"x"`
	Y      float64 `json:"y"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

type AIProvider struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Protocol        string `json:"protocol"` // "openai" | "anthropic" | "gemini" | "ollama"
	BaseURL         string `json:"baseUrl"`
	APIKey          string `json:"apiKey"`
	IsCustom        bool   `json:"isCustom"`
	RequiresKey     bool   `json:"requiresKey"`
	AccountLoggedIn bool   `json:"accountLoggedIn,omitempty"`
	AccountLabel    string `json:"accountLabel,omitempty"`
	AccountToken    string `json:"accountToken,omitempty"` // DPAPI-encrypted on disk, scrubbed before sending to frontend
}

type AIModelOption struct {
	ProviderID   string `json:"providerId"`
	ProviderName string `json:"providerName"`
	ModelID      string `json:"modelId"`
	Disabled     bool   `json:"disabled"`
	Reason       string `json:"reason,omitempty"`
}

type OCRLine struct {
	Text           string    `json:"text"`
	TranslatedText string    `json:"translatedText,omitempty"`
	X              float64   `json:"x"`
	Y              float64   `json:"y"`
	Width          float64   `json:"width"`
	Height         float64   `json:"height"`
	Words          []OCRWord `json:"words"`
}

type OCRResult struct {
	ImageDataURI     string    `json:"imageDataUri"`
	ImageWidth       int       `json:"imageWidth"`
	ImageHeight      int       `json:"imageHeight"`
	Language         string    `json:"language"`
	FullText         string    `json:"fullText"`
	TranslatedFull   string    `json:"translatedFull,omitempty"`
	Lines            []OCRLine `json:"lines"`
	Loading          bool      `json:"loading"`
	Translating      bool      `json:"translating"`
	Mode             string    `json:"mode"` // "ocr" | "translate"
	TargetLang       string    `json:"targetLang,omitempty"`
	Error            string    `json:"error,omitempty"`
	TranslateError   string    `json:"translateError,omitempty"`
}
