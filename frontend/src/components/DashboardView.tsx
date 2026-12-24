import React, { useEffect, useMemo, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Chip,
  Input,
  Kbd,
  ListBox,
  Modal,
  Select,
  Separator,
  Switch,
  Tabs,
} from '@heroui/react';
import {
  Bell,
  BellRing,
  BookOpen,
  Bot,
  CalendarClock,
  CalendarRange,
  Check,
  CheckCircle2,
  Clock,
  Coffee,
  CornerDownLeft,
  Download,
  ExternalLink,
  Info,
  Keyboard,
  ListTodo,
  Minus,
  Moon,
  Palette,
  PenTool,
  PictureInPicture2,
  Pipette,
  Plus,
  Power,
  RefreshCw,
  RotateCcw,
  Scissors,
  Search,
  Settings,
  SlidersHorizontal,
  Sparkles,
  Trash2,
  Volume2,
  X,
} from 'lucide-react';
import {
  CheckForUpdate,
  DownloadAndInstallUpdate,
  GetUpdateStatus,
} from '../../wailsjs/go/main/App';
import { main } from '../../wailsjs/go/models';
import { BrowserOpenURL, EventsOn } from '../../wailsjs/runtime/runtime';
import logoIcon from '../assets/images/logo-icon.png';
import baiduIcon from '../assets/images/engines/baidu.svg';
import bilibiliIcon from '../assets/images/engines/bilibili.svg';
import bingIcon from '../assets/images/engines/bing.svg';
import githubIcon from '../assets/images/engines/github.svg';
import googleIcon from '../assets/images/engines/google.svg';
import {
  categoryMeta,
  formatCountdown,
  formatDateCN,
  formatReadableDuration,
} from '../utils/format';
import { playAppleChime } from '../utils/sound';
import { AIProvidersPanel } from './AIProvidersPanel';
import { BrandLogo } from './BrandLogo';
import {
  DEFAULT_LAUNCHER_CONFIG,
  getLauncherStyleClasses,
  LauncherAppearanceConfig,
} from './LauncherView';
import { MonthlyActivityCard } from './MonthlyActivityCard';
import { ScreenshotSettingsPanel } from './ScreenshotSettingsPanel';
import { WeekTimelineView } from './WeekTimelineView';

type TabKey =
  | 'preferences'
  | 'about'
  | 'today'
  | 'review'
  | 'focus-settings'
  | 'launcher-general'
  | 'launcher-appearance'
  | 'screenshot-settings'
  | 'ai-providers';
type TodayViewMode = 'list' | 'timeline';

function parseHotkeyTokens(spec: string): string[] {
  return (spec || '')
    .split('+')
    .map((s) => s.trim())
    .filter(Boolean);
}

function captureKeyPreview(e: KeyboardEvent): {
  keys: string[];
  combo: string | null;
  valid: boolean;
} {
  const mods: string[] = [];
  if (e.ctrlKey) mods.push('Ctrl');
  if (e.altKey) mods.push('Alt');
  if (e.shiftKey) mods.push('Shift');
  if (e.metaKey) mods.push('Win');

  const key = e.key;
  if (key === 'Control' || key === 'Alt' || key === 'Shift' || key === 'Meta') {
    const label =
      e.code === 'AltLeft'
        ? 'LeftAlt'
        : e.code === 'AltRight'
        ? 'RightAlt'
        : e.code === 'ControlLeft'
        ? 'LeftCtrl'
        : e.code === 'ControlRight'
        ? 'RightCtrl'
        : mods.length > 0
        ? mods[mods.length - 1]
        : key;
    return { keys: mods.length > 1 ? mods : [label], combo: null, valid: false };
  }

  let mainKey = '';
  if (e.code === 'Space' || key === ' ') {
    mainKey = 'Space';
  } else if (key === 'Tab') {
    mainKey = 'Tab';
  } else if (key === 'Enter') {
    mainKey = 'Enter';
  } else if (key === 'Backspace') {
    mainKey = 'Backspace';
  } else if (key === 'PrintScreen' || e.code === 'PrintScreen') {
    mainKey = 'PrintScreen';
  } else if (/^F([1-9]|1[0-2])$/i.test(key)) {
    mainKey = key.toUpperCase();
  } else if (e.code.startsWith('Key') && e.code.length === 4) {
    mainKey = e.code.slice(3).toUpperCase();
  } else if (e.code.startsWith('Digit') && e.code.length === 6) {
    mainKey = e.code.slice(5);
  } else if (e.code === 'Backquote') {
    mainKey = '`';
  } else if (['-', '=', '[', ']', '\\', ';', "'", ',', '.', '/'].includes(key)) {
    mainKey = key;
  } else {
    return { keys: [...mods, key], combo: null, valid: false };
  }

  if (mods.length === 0) {
    if (/^F([1-9]|1[0-2])$/.test(mainKey) || mainKey === 'PrintScreen') {
      return { keys: [mainKey], combo: mainKey, valid: true };
    }
    return { keys: [mainKey], combo: null, valid: false };
  }
  const all = [...mods, mainKey];
  return { keys: all, combo: all.join('+'), valid: true };
}

interface DashboardViewProps {
  state: main.AppState;
  status: main.RuntimeStatus;
  externalTab?: string | null;
  onConsumeExternalTab?: () => void;
  onOpenLauncher: () => void;
  onTriggerScreenshot: () => void;
  onFetchAIModels: () => Promise<main.AIModelOption[]>;
  onRebuildLauncherIndex: () => Promise<void>;
  onRestoreHiddenLauncherItems: () => Promise<void>;
  onPreviewPopup: (blockId: string) => void;
  onRestToday: () => Promise<void>;
  onResumeTodayFocus: () => Promise<void>;
  onEnterPill: () => void;
  onHideToTray: () => void;
  onMinimize: () => void;
  onToggleBlockDone: (blockId: string, date?: string) => void;
  onAddTodo: (blockId: string, title: string) => void;
  onToggleTodo: (todoId: string) => void;
  onDeleteTodo: (todoId: string) => void;
  onAddReview: (topic: string, reason: string) => void;
  onToggleReview: (reviewId: string) => void;
  onDeleteReview: (reviewId: string) => void;
  onSaveSettings: (settings: main.AppSettings) => Promise<void>;
  onSaveBlocks: (blocks: main.ScheduleBlock[]) => Promise<void>;
  onResetBlocks: () => Promise<void>;
  onQuit: () => void;
}

function renderCategoryIcon(category: string) {
  switch (category) {
    case 'learn':
      return <BookOpen size={13} />;
    case 'practice':
      return <PenTool size={13} />;
    case 'break':
      return <Coffee size={13} />;
    case 'review':
      return <RotateCcw size={13} />;
    default:
      return <Clock size={13} />;
  }
}

export const DashboardView: React.FC<DashboardViewProps> = ({
  state,
  status,
  externalTab,
  onConsumeExternalTab,
  onOpenLauncher,
  onTriggerScreenshot,
  onFetchAIModels,
  onRebuildLauncherIndex,
  onRestoreHiddenLauncherItems,
  onPreviewPopup,
  onRestToday,
  onResumeTodayFocus,
  onEnterPill,
  onHideToTray,
  onMinimize,
  onToggleBlockDone,
  onAddTodo,
  onToggleTodo,
  onDeleteTodo,
  onAddReview,
  onToggleReview,
  onDeleteReview,
  onSaveSettings,
  onSaveBlocks,
  onResetBlocks,
  onQuit,
}) => {
  const [tab, setTab] = useState<TabKey>('today');
  const [todayView, setTodayView] = useState<TodayViewMode>('list');
  const [expandedBlock, setExpandedBlock] = useState<string | null>(null);
  const [todoDrafts, setTodoDrafts] = useState<Record<string, string>>({});
  const [reviewTopic, setReviewTopic] = useState('');
  const [reviewReason, setReviewReason] = useState('');
  const [editingBlocks, setEditingBlocks] = useState<main.ScheduleBlock[] | null>(null);
  const [showClosePrompt, setShowClosePrompt] = useState(false);
  const [rememberCloseChoice, setRememberCloseChoice] = useState(true);
  const [hotkeyModalTarget, setHotkeyModalTarget] = useState<'launcher' | 'screenshot' | null>(
    null
  );
  const [draftHotkeyKeys, setDraftHotkeyKeys] = useState<string[]>([]);
  const [draftHotkeyCombo, setDraftHotkeyCombo] = useState<string | null>(null);
  const [draftHotkeyValid, setDraftHotkeyValid] = useState(true);
  const [updateInfo, setUpdateInfo] = useState<main.UpdateStatus | null>(null);

  useEffect(() => {
    void GetUpdateStatus().then((st) => setUpdateInfo(st)).catch(() => {});
    const off = EventsOn('areo:update-status', (st: main.UpdateStatus) => {
      if (st) setUpdateInfo(main.UpdateStatus.createFrom(st));
    });
    return () => off();
  }, []);

  const openHotkeyModal = (target: 'launcher' | 'screenshot') => {
    const current =
      target === 'screenshot'
        ? state.settings.screenshotHotkey || 'Ctrl+Shift+A'
        : state.settings.launcherHotkey || 'Ctrl+Space';
    setDraftHotkeyKeys(parseHotkeyTokens(current));
    setDraftHotkeyCombo(current);
    setDraftHotkeyValid(true);
    setHotkeyModalTarget(target);
  };

  useEffect(() => {
    if (
      externalTab === 'today' ||
      externalTab === 'review' ||
      externalTab === 'focus-settings' ||
      externalTab === 'preferences' ||
      externalTab === 'about' ||
      externalTab === 'launcher-general' ||
      externalTab === 'launcher-appearance' ||
      externalTab === 'screenshot-settings' ||
      externalTab === 'ai-providers'
    ) {
      setTab(externalTab);
      onConsumeExternalTab?.();
    }
  }, [externalTab, onConsumeExternalTab]);

  // Listen for live key presses while the Flow-Launcher-style Hotkey Modal is open
  useEffect(() => {
    if (!hotkeyModalTarget) return;
    const onKeyDown = (e: KeyboardEvent) => {
      e.preventDefault();
      e.stopPropagation();
      if (e.key === 'Escape') {
        setHotkeyModalTarget(null);
        return;
      }
      const captured = captureKeyPreview(e);
      setDraftHotkeyKeys(captured.keys);
      setDraftHotkeyCombo(captured.combo);
      setDraftHotkeyValid(captured.valid);
    };
    window.addEventListener('keydown', onKeyDown, true);
    return () => window.removeEventListener('keydown', onKeyDown, true);
  }, [hotkeyModalTarget]);

  const todayLog = useMemo(() => {
    return (
      state.logs?.[status.todayDate] ||
      main.DailyLog.createFrom({
        date: status.todayDate,
        completedBlockIds: [],
        triggeredKeys: [],
        todos: [],
        reviews: [],
      })
    );
  }, [state.logs, status.todayDate]);

  const completedSet = useMemo(
    () => new Set(todayLog.completedBlockIds || []),
    [todayLog.completedBlockIds]
  );

  const skippedSet = useMemo(
    () => new Set(todayLog.skippedBlockIds || []),
    [todayLog.skippedBlockIds]
  );

  const enabledBlocks = useMemo(
    () => (state.blocks || []).filter((b) => b.enabled),
    [state.blocks]
  );

  const completedCount = enabledBlocks.filter((b) => completedSet.has(b.id)).length;
  const resolvedReviews = (todayLog.reviews || []).filter((r) => r.resolved).length;
  const totalReviews = (todayLog.reviews || []).length;

  const ringRadius = 38;
  const ringCircumference = 2 * Math.PI * ringRadius;
  const ringProgress = status.activeBlock
    ? status.activeProgress
    : enabledBlocks.length > 0
    ? completedCount / enabledBlocks.length
    : 0;
  const ringDashOffset = ringCircumference * (1 - Math.min(1, Math.max(0, ringProgress)));

  const updateSetting = async (patch: Partial<main.AppSettings>) => {
    const next = main.AppSettings.createFrom({
      ...state.settings,
      ...patch,
    });
    await onSaveSettings(next);
  };

  const currentCloseBehavior = state.settings.closeBehavior || 'ask';

  const handleRedCloseClick = () => {
    if (currentCloseBehavior === 'tray') {
      onHideToTray();
    } else if (currentCloseBehavior === 'quit') {
      onQuit();
    } else {
      setRememberCloseChoice(true);
      setShowClosePrompt(true);
    }
  };

  const handleConfirmClose = async (choice: 'tray' | 'quit') => {
    setShowClosePrompt(false);
    if (rememberCloseChoice) {
      await updateSetting({
        closeBehavior: choice,
        minimizeToTrayOnClose: choice === 'tray',
      });
    }
    if (choice === 'tray') {
      onHideToTray();
    } else {
      onQuit();
    }
  };

  const handleAddSubTodo = (blockId: string) => {
    const text = (todoDrafts[blockId] || '').trim();
    if (!text) return;
    onAddTodo(blockId, text);
    setTodoDrafts((prev) => ({ ...prev, [blockId]: '' }));
  };

  const handleAddReviewSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (!reviewTopic.trim()) return;
    onAddReview(reviewTopic.trim(), reviewReason.trim());
    setReviewTopic('');
    setReviewReason('');
  };

  const blocksForEdit = editingBlocks || state.blocks || [];

  const handleEditBlockField = (
    idx: number,
    field: keyof main.ScheduleBlock,
    value: string | boolean
  ) => {
    const draft = blocksForEdit.map((b, i) =>
      i === idx ? main.ScheduleBlock.createFrom({ ...b, [field]: value }) : b
    );
    setEditingBlocks(draft);
  };

  const handleCommitBlocks = async () => {
    if (!editingBlocks) return;
    await onSaveBlocks(editingBlocks);
    setEditingBlocks(null);
  };

  const focusGroupItems: Array<{
    key: TabKey;
    label: string;
    icon: React.ReactNode;
    badge?: string;
    badgeSuccess?: boolean;
  }> = [
    {
      key: 'today',
      label: '今日专注',
      icon: <CalendarClock size={15} />,
      badge: `${completedCount}/${enabledBlocks.length}`,
      badgeSuccess: enabledBlocks.length > 0 && completedCount === enabledBlocks.length,
    },
    {
      key: 'review',
      label: '复盘结账',
      icon: <RotateCcw size={15} />,
      badge: totalReviews > 0 ? `${resolvedReviews}/${totalReviews}` : undefined,
      badgeSuccess: totalReviews > 0 && resolvedReviews === totalReviews,
    },
    {
      key: 'focus-settings',
      label: '专注设置',
      icon: <SlidersHorizontal size={15} />,
    },
  ];

  const launcherGroupItems: Array<{
    key: TabKey;
    label: string;
    icon: React.ReactNode;
    badge?: string;
    badgeSuccess?: boolean;
  }> = [
    {
      key: 'launcher-general',
      label: '快捷键与索引',
      icon: <Keyboard size={15} />,
      badge: state.settings.launcherEnabled ? `${status.launcherIndexCount}` : '已关闭',
      badgeSuccess: state.settings.launcherEnabled && status.launcherHotkeyRegistered,
    },
    {
      key: 'launcher-appearance',
      label: '外观配置',
      icon: <Palette size={15} />,
    },
  ];

  const launcherPreviewCfg: LauncherAppearanceConfig = {
    hotkeyLabel: state.settings.launcherHotkey || DEFAULT_LAUNCHER_CONFIG.hotkeyLabel,
    theme: state.settings.launcherTheme || DEFAULT_LAUNCHER_CONFIG.theme,
    selectionStyle: state.settings.launcherSelectionStyle || DEFAULT_LAUNCHER_CONFIG.selectionStyle,
    radius: state.settings.launcherRadius || DEFAULT_LAUNCHER_CONFIG.radius,
    width: state.settings.launcherWidth || DEFAULT_LAUNCHER_CONFIG.width,
    maxResults: state.settings.launcherMaxResults || DEFAULT_LAUNCHER_CONFIG.maxResults,
    showSubtitle: state.settings.launcherShowSubtitle ?? DEFAULT_LAUNCHER_CONFIG.showSubtitle,
  };
  const previewStyles = getLauncherStyleClasses(launcherPreviewCfg);
  const previewSolidAccent = launcherPreviewCfg.selectionStyle === 'accent-fill';

  return (
    <div className="areo-acrylic-base relative flex h-full w-full overflow-hidden rounded-[24px] border border-white/[0.11] text-foreground">
      {/* Persistent macOS Traffic Lights — stays crisp & clickable above any Modal Backdrop */}
      <div className="traffic-lights no-drag fixed left-[24px] top-[24px] z-[120] flex items-center gap-2">
        <button
          type="button"
          onClick={handleRedCloseClick}
          title="关闭窗口"
          className="flex h-3 w-3 cursor-pointer items-center justify-center rounded-full bg-[#ff5f57] text-black/75 transition-transform active:scale-90"
        >
          <X size={7.5} strokeWidth={3} className="traffic-icon" />
        </button>
        <button
          type="button"
          onClick={onMinimize}
          title="最小化窗口"
          className="flex h-3 w-3 cursor-pointer items-center justify-center rounded-full bg-[#febc2e] text-black/75 transition-transform active:scale-90"
        >
          <Minus size={7.5} strokeWidth={3} className="traffic-icon" />
        </button>
        <button
          type="button"
          onClick={onEnterPill}
          title="切换为迷你专注浮窗"
          className="flex h-3 w-3 cursor-pointer items-center justify-center rounded-full bg-[#28c840] text-black/75 transition-transform active:scale-90"
        >
          <PictureInPicture2 size={6.5} strokeWidth={3} className="traffic-icon" />
        </button>
      </div>

      {/* ==================== COMPACT FLOATING HEROUI SIDEBAR ==================== */}
      <aside className="relative z-20 flex h-full w-[232px] shrink-0 p-2.5 pr-1.5">
        <Card className="flex h-full w-full flex-col justify-between rounded-[14px] border border-border bg-surface p-0 shadow-none">
          <Card.Content className="flex h-full w-full flex-col justify-between p-3">
            {/* Top: macOS Traffic lights + Minimalist Brand Logo + Scrollable Grouped Nav */}
            <div className="flex min-h-0 w-full flex-1 flex-col gap-2.5 overflow-hidden">
              <div className="drag-region flex items-center justify-between px-0.5">
                <div className="h-3 w-14 shrink-0" />

                <Chip size="sm" variant="soft" color="default" className="tabular h-5 px-2 text-[10.5px]">
                  {status.weekdayLabel}
                </Chip>
              </div>

              <div className="drag-region px-0.5 py-0.5">
                <BrandLogo size="sm" />
              </div>

              <Separator className="opacity-45" />

              {/* Scrollable Sidebar Navigation Groups */}
              <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto pb-2 pr-0.5">
              {/* Top-level Root Items (Outside Groups: Preferences & About) */}
              <div className="no-drag flex w-full flex-col gap-1">
                <button
                  type="button"
                  onClick={() => setTab('preferences')}
                  className={`group flex w-full cursor-pointer items-center justify-between rounded-[9px] px-2.5 py-2 text-left transition-colors duration-150 ${
                    tab === 'preferences'
                      ? 'bg-accent/18 text-white'
                      : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                  }`}
                >
                  <div className="flex items-center gap-2.5">
                    <span
                      className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                        tab === 'preferences'
                          ? 'bg-accent text-white'
                          : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                      }`}
                    >
                      <Settings size={15} />
                    </span>
                    <span className="text-[13px] font-medium leading-none">首选项</span>
                  </div>
                </button>

                <button
                  type="button"
                  onClick={() => setTab('about')}
                  className={`group flex w-full cursor-pointer items-center justify-between rounded-[9px] px-2.5 py-2 text-left transition-colors duration-150 ${
                    tab === 'about'
                      ? 'bg-accent/18 text-white'
                      : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                  }`}
                >
                  <div className="flex items-center gap-2.5">
                    <span
                      className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                        tab === 'about'
                          ? 'bg-accent text-white'
                          : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                      }`}
                    >
                      <Info size={15} />
                    </span>
                    <span className="text-[13px] font-medium leading-none">关于</span>
                  </div>
                </button>
              </div>

              {/* Focus Group */}
              <div className="no-drag flex w-full flex-col gap-1 pt-1">
                <div className="px-2 pb-0.5 text-[11px] font-semibold tracking-wider text-zinc-500">
                  专注计划
                </div>
                <nav className="flex w-full flex-col gap-1 rounded-[10px] border border-white/[0.06] bg-white/[0.02] p-1">
                  {focusGroupItems.map((item) => {
                    const active = tab === item.key;
                    return (
                      <button
                        key={item.key}
                        type="button"
                        onClick={() => setTab(item.key)}
                        className={`group flex w-full cursor-pointer items-center justify-between rounded-[8px] px-2 py-1.5 text-left transition-colors duration-150 ${
                          active
                            ? 'bg-accent/18 text-white'
                            : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                        }`}
                      >
                        <div className="flex items-center gap-2.5">
                          <span
                            className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                              active
                                ? 'bg-accent text-white'
                                : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                            }`}
                          >
                            {item.icon}
                          </span>
                          <span className="text-[13px] font-medium leading-none">{item.label}</span>
                        </div>

                        {item.badge && (
                          <Chip
                            size="sm"
                            variant="soft"
                            color={item.badgeSuccess ? 'success' : 'default'}
                            className="tabular h-5 px-1.5 text-[10.5px]"
                          >
                            {item.badge}
                          </Chip>
                        )}
                      </button>
                    );
                  })}
                </nav>
              </div>

              {/* Quick Launcher Group */}
              <div className="no-drag flex w-full flex-col gap-1 pt-1">
                <div className="px-2 pb-0.5 text-[11px] font-semibold tracking-wider text-zinc-500">
                  快速启动
                </div>
                <nav className="flex w-full flex-col gap-1 rounded-[10px] border border-white/[0.06] bg-white/[0.02] p-1">
                  {launcherGroupItems.map((item) => {
                    const active = tab === item.key;
                    return (
                      <button
                        key={item.key}
                        type="button"
                        onClick={() => setTab(item.key)}
                        className={`group flex w-full cursor-pointer items-center justify-between rounded-[8px] px-2 py-1.5 text-left transition-colors duration-150 ${
                          active
                            ? 'bg-accent/18 text-white'
                            : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                        }`}
                      >
                        <div className="flex items-center gap-2.5">
                          <span
                            className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                              active
                                ? 'bg-accent text-white'
                                : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                            }`}
                          >
                            {item.icon}
                          </span>
                          <span className="text-[13px] font-medium leading-none">{item.label}</span>
                        </div>

                        {item.badge && (
                          <Chip
                            size="sm"
                            variant="soft"
                            color={item.badgeSuccess ? 'success' : 'default'}
                            className="tabular h-5 px-1.5 text-[10.5px]"
                          >
                            {item.badge}
                          </Chip>
                        )}
                      </button>
                    );
                  })}
                </nav>
              </div>

              {/* Screenshot Standalone Group */}
              <div className="no-drag flex w-full flex-col gap-1 pt-1">
                <div className="px-2 pb-0.5 text-[11px] font-semibold tracking-wider text-zinc-500">
                  屏幕截图
                </div>
                <nav className="flex w-full flex-col gap-1 rounded-[10px] border border-white/[0.06] bg-white/[0.02] p-1">
                  <button
                    type="button"
                    onClick={() => setTab('screenshot-settings')}
                    className={`group flex w-full cursor-pointer items-center justify-between rounded-[8px] px-2 py-1.5 text-left transition-colors duration-150 ${
                      tab === 'screenshot-settings'
                        ? 'bg-accent/18 text-white'
                        : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                    }`}
                  >
                    <div className="flex items-center gap-2.5">
                      <span
                        className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                          tab === 'screenshot-settings'
                            ? 'bg-accent text-white'
                            : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                        }`}
                      >
                        <Scissors size={15} />
                      </span>
                      <span className="text-[13px] font-medium leading-none">截图与翻译</span>
                    </div>
                  </button>
                </nav>
              </div>

              {/* AI Group */}
              <div className="no-drag flex w-full flex-col gap-1 pt-1">
                <div className="px-2 pb-0.5 text-[11px] font-semibold tracking-wider text-zinc-500">
                  AI
                </div>
                <nav className="flex w-full flex-col gap-1 rounded-[10px] border border-white/[0.06] bg-white/[0.02] p-1">
                  <button
                    type="button"
                    onClick={() => setTab('ai-providers')}
                    className={`group flex w-full cursor-pointer items-center justify-between rounded-[8px] px-2 py-1.5 text-left transition-colors duration-150 ${
                      tab === 'ai-providers'
                        ? 'bg-accent/18 text-white'
                        : 'text-zinc-400 hover:bg-white/[0.06] hover:text-zinc-100'
                    }`}
                  >
                    <div className="flex items-center gap-2.5">
                      <span
                        className={`flex h-6 w-6 items-center justify-center rounded-md transition-colors ${
                          tab === 'ai-providers'
                            ? 'bg-accent text-white'
                            : 'bg-white/[0.06] text-zinc-400 group-hover:text-zinc-100'
                        }`}
                      >
                        <Bot size={15} />
                      </span>
                      <span className="text-[13px] font-medium leading-none">AI 提供商</span>
                    </div>
                  </button>
                </nav>
              </div>
              </div>
            </div>

            {/* Bottom Sidebar Live Focus Status & Symmetrical Full-Width Buttons */}
            <div className="no-drag mt-2 flex w-full shrink-0 flex-col gap-2 border-t border-white/[0.06] pt-2.5">
              <div className="w-full rounded-[10px] border border-border bg-surface-secondary px-2.5 py-2">
                <div className="flex items-center justify-between">
                  <span className="flex items-center gap-1.5 text-[11px] font-medium text-zinc-400">
                    <span
                      className={`animate-pulse-soft h-1.5 w-1.5 rounded-full ${
                        status.scheduleActive ? 'bg-emerald-400' : 'bg-amber-400'
                      }`}
                    />
                    {status.restedToday
                      ? '今日休息中'
                      : status.scheduleActive
                      ? '全天提醒已开启'
                      : '提醒已关闭'}
                  </span>
                  <span className="tabular text-[11.5px] font-semibold text-zinc-200">
                    {status.currentTime}
                  </span>
                </div>
                <div className="mt-1 truncate text-[11.5px] font-medium text-zinc-300">
                  {status.activeBlock
                    ? `进行中：${status.activeBlock.title}`
                    : status.nextBlock
                    ? `下一段：${status.nextBlock.startTime} ${status.nextBlock.title}`
                    : '今日专注日程已全部结束'}
                </div>
              </div>

              <div className="grid w-full grid-cols-2 gap-2">
                <Button
                  variant="secondary"
                  size="sm"
                  fullWidth
                  className="h-8 w-full min-w-0 justify-center px-2 text-xs"
                  onPress={onEnterPill}
                >
                  <PictureInPicture2 size={13} />
                  <span>迷你浮窗</span>
                </Button>
                <Button
                  variant="primary"
                  size="sm"
                  fullWidth
                  className="h-8 w-full min-w-0 justify-center px-2 text-xs"
                  onPress={() => onPreviewPopup('')}
                >
                  <BellRing size={13} />
                  <span>预览弹窗</span>
                </Button>
              </div>
            </div>
          </Card.Content>
        </Card>
      </aside>

      {/* ==================== RIGHT MAIN HEROUI DARK WORKSPACE ==================== */}
      <div className="relative z-10 flex min-w-0 flex-1 flex-col overflow-hidden">
        {/* Clean Minimal Draggable Top Bar */}
        <header className="drag-region flex h-12 shrink-0 items-center justify-between px-5 pt-1">
          <div className="flex items-center gap-2.5">
            <img
              src={logoIcon}
              alt="Areo DeskTop"
              className="h-5 w-5 rounded-[5px] object-contain"
            />
            <span className="tabular text-xs font-medium text-zinc-300">
              {formatDateCN(status.todayDate)} · {status.weekdayLabel}
            </span>
          </div>
        </header>

        {/* Scrollable Content */}
        <main className="flex-1 overflow-y-auto px-5 pb-6 pt-1">
          <div className="mx-auto flex max-w-5xl flex-col gap-3.5">
            {tab === 'today' && (
              <Tabs
                selectedKey={todayView}
                onSelectionChange={(key) => setTodayView(String(key) as TodayViewMode)}
                className="flex w-full flex-col gap-3.5"
              >
                <div className="flex items-center justify-between">
                  <div className="flex items-center gap-2 text-sm font-semibold text-zinc-100">
                    <Clock size={15} className="text-accent" />
                    <span>今日专注</span>
                  </div>

                  <Tabs.ListContainer className="w-fit shrink-0">
                    <Tabs.List aria-label="今日专注视图切换" className="flex w-fit flex-nowrap items-center">
                      <Tabs.Tab id="list" className="!w-auto shrink-0 whitespace-nowrap px-3.5 text-xs">
                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                          <ListTodo size={13} className="shrink-0" />
                          <span>列表视图</span>
                        </span>
                        <Tabs.Indicator />
                      </Tabs.Tab>
                      <Tabs.Tab id="timeline" className="!w-auto shrink-0 whitespace-nowrap px-3.5 text-xs">
                        <span className="inline-flex items-center gap-1.5 whitespace-nowrap">
                          <CalendarRange size={13} className="shrink-0" />
                          <span>时间线视图</span>
                        </span>
                        <Tabs.Indicator />
                      </Tabs.Tab>
                    </Tabs.List>
                  </Tabs.ListContainer>
                </div>

                {/* Tab 1: Classic List View */}
                <Tabs.Panel id="list" className="flex flex-col gap-3.5 p-0">
                  {/* Hero Focus Status Card */}
                  <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                    <Card.Content className="flex flex-row items-center justify-between gap-6 p-5">
                      <div className="flex min-w-0 flex-col gap-2">
                        <div className="flex flex-wrap items-center gap-2">
                          <Chip size="sm" variant="soft" color="accent" className="text-[11px]">
                            <Sparkles size={11} className="mr-1 inline" />
                            每日 5 小时高密度学习闭环
                          </Chip>
                          <Chip size="sm" variant="soft" color="success" className="tabular text-[11px]">
                            累计学习 {status.totalStudyDays || 0} 天
                          </Chip>
                          {status.restedToday ? (
                            <Button
                              size="sm"
                              variant="secondary"
                              className="h-6 px-2.5 text-[11px]"
                              onPress={onResumeTodayFocus}
                            >
                              <Moon size={11} />
                              <span>今日休息中 · 点击恢复</span>
                            </Button>
                          ) : (
                            <Button
                              size="sm"
                              variant="ghost"
                              className="h-6 px-2 text-[11px] text-muted hover:text-foreground"
                              onPress={onRestToday}
                            >
                              <Moon size={11} />
                              <span>今日休息</span>
                            </Button>
                          )}
                        </div>

                        <div className="tabular text-4xl font-bold tracking-tight text-white">
                          {status.currentTime}
                        </div>

                        <p className="text-sm leading-relaxed text-zinc-300">
                          {status.activeBlock ? (
                            <>
                              当前时段：
                              <strong
                                className="font-semibold"
                                style={{ color: status.activeBlock.accentColor }}
                              >
                                {status.activeBlock.title}
                              </strong>
                              （剩余{' '}
                              <span className="tabular font-semibold text-white">
                                {formatCountdown(status.remainingSeconds)}
                              </span>
                              ）— {status.activeBlock.subtitle}
                            </>
                          ) : status.nextBlock ? (
                            <>
                              下一时段：
                              <strong
                                className="font-semibold"
                                style={{ color: status.nextBlock.accentColor }}
                              >
                                {status.nextBlock.startTime} {status.nextBlock.title}
                              </strong>
                              （距离开始约{' '}
                              <span className="tabular font-semibold text-white">
                                {formatReadableDuration(status.secondsToNext)}
                              </span>
                              ）
                            </>
                          ) : (
                            <>今天 10:00–17:00 的所有专注切分已结束，确认错题已结账，安心休息。</>
                          )}
                        </p>
                      </div>

                      {/* Circular Progress Ring */}
                      <div className="relative flex h-24 w-24 shrink-0 items-center justify-center">
                        <svg width="96" height="96" viewBox="0 0 96 96">
                          <circle
                            cx="48"
                            cy="48"
                            r={ringRadius}
                            fill="none"
                            stroke="rgba(255, 255, 255, 0.08)"
                            strokeWidth="7"
                          />
                          <circle
                            cx="48"
                            cy="48"
                            r={ringRadius}
                            fill="none"
                            stroke={status.activeBlock?.accentColor || '#007AFF'}
                            strokeWidth="7"
                            strokeLinecap="round"
                            strokeDasharray={ringCircumference}
                            strokeDashoffset={ringDashOffset}
                            transform="rotate(-90 48 48)"
                            style={{ transition: 'stroke-dashoffset 0.5s ease' }}
                          />
                        </svg>
                        <div className="tabular absolute flex flex-col items-center text-center">
                          <span className="text-base font-bold text-white">
                            {status.activeBlock
                              ? `${Math.round(status.activeProgress * 100)}%`
                              : `${completedCount}/${enabledBlocks.length}`}
                          </span>
                          <span className="text-[10.5px] text-zinc-400">
                            {status.activeBlock ? '本段进度' : '今日完成'}
                          </span>
                        </div>
                      </div>
                    </Card.Content>
                  </Card>

                  {/* Daily Schedule Blocks */}
                  <div className="flex flex-col gap-2.5">
                    {(state.blocks || []).map((block) => {
                      const isActive = status.activeBlock?.id === block.id;
                      const isDone = completedSet.has(block.id);
                      const isSkipped = skippedSet.has(block.id);
                      const meta = categoryMeta(block.category);
                      const blockTodos = (todayLog.todos || []).filter(
                        (t) => t.blockId === block.id
                      );
                      const isExpanded = expandedBlock === block.id || blockTodos.length > 0;

                      return (
                        <Card
                          key={block.id}
                          className={`rounded-xl border p-0 transition-colors duration-150 shadow-none ${
                            isActive
                              ? 'border-accent/50 bg-[#1b1c24]'
                              : 'border-white/[0.08] bg-[#16161c] hover:border-white/14 hover:bg-[#1a1a22]'
                          } ${isDone ? 'opacity-65' : ''}`}
                        >
                          <Card.Content className="grid grid-cols-[110px_1fr_auto] items-start gap-4 p-4">
                            <div className="tabular flex flex-col gap-1 pt-0.5">
                              <span className="text-sm font-semibold text-white">
                                {block.startTime} – {block.endTime}
                              </span>
                              <span className="text-[11.5px] text-zinc-400">
                                时长 {block.durationLabel}
                              </span>
                              {isActive && (
                                <Chip
                                  size="sm"
                                  variant="soft"
                                  color={meta.chipColor}
                                  className="mt-1 self-start text-[10.5px]"
                                >
                                  进行中
                                </Chip>
                              )}
                              {isSkipped && !isDone && (
                                <Chip
                                  size="sm"
                                  variant="soft"
                                  color="warning"
                                  className="mt-1 self-start text-[10.5px]"
                                >
                                  已跳过
                                </Chip>
                              )}
                            </div>

                            <div className="flex min-w-0 flex-col gap-1.5">
                              <div className="flex flex-wrap items-center gap-2">
                                <Chip size="sm" variant="soft" color={meta.chipColor}>
                                  <span className="inline-flex items-center gap-1">
                                    {renderCategoryIcon(block.category)}
                                    {meta.label}
                                  </span>
                                </Chip>
                                <span
                                  className={`text-[14.5px] font-semibold text-white ${
                                    isDone ? 'line-through text-zinc-400' : ''
                                  }`}
                                >
                                  {block.title}
                                </span>
                              </div>

                              <p className="text-xs leading-relaxed text-zinc-300">
                                {block.description}
                              </p>

                              {block.tip && (
                                <div className="mt-0.5 rounded-lg border border-white/[0.06] bg-white/[0.03] px-3 py-1.5 text-[11.5px] leading-relaxed text-zinc-400">
                                  💡 {block.tip}
                                </div>
                              )}

                              {isExpanded && (
                                <div className="mt-2 flex flex-col gap-1.5 border-t border-white/[0.07] pt-2.5">
                                  {blockTodos.map((todo) => (
                                    <div
                                      key={todo.id}
                                      className="flex items-center justify-between gap-2 rounded-lg bg-white/[0.04] px-2.5 py-1.5 text-xs"
                                    >
                                      <button
                                        type="button"
                                        className="flex flex-1 cursor-pointer items-center gap-2 text-left"
                                        onClick={() => onToggleTodo(todo.id)}
                                      >
                                        <CheckCircle2
                                          size={14}
                                          className={
                                            todo.done ? 'text-emerald-400' : 'text-zinc-500'
                                          }
                                        />
                                        <span
                                          className={
                                            todo.done
                                              ? 'line-through text-zinc-500'
                                              : 'text-zinc-200'
                                          }
                                        >
                                          {todo.title}
                                        </span>
                                      </button>
                                      <Button
                                        isIconOnly
                                        size="sm"
                                        variant="ghost"
                                        aria-label="删除待办"
                                        onPress={() => onDeleteTodo(todo.id)}
                                      >
                                        <Trash2 size={12} />
                                      </Button>
                                    </div>
                                  ))}

                                  <div className="flex items-center gap-1.5 pt-0.5">
                                    <Input
                                      fullWidth
                                      placeholder="添加本时段具体待办（回车保存）..."
                                      className="h-8 text-xs"
                                      value={todoDrafts[block.id] || ''}
                                      onChange={(e) =>
                                        setTodoDrafts((prev) => ({
                                          ...prev,
                                          [block.id]: e.target.value,
                                        }))
                                      }
                                      onKeyDown={(e) => {
                                        if (e.key === 'Enter') handleAddSubTodo(block.id);
                                      }}
                                    />
                                    <Button
                                      isIconOnly
                                      size="sm"
                                      variant="primary"
                                      aria-label="新增待办"
                                      onPress={() => handleAddSubTodo(block.id)}
                                    >
                                      <Plus size={14} />
                                    </Button>
                                  </div>
                                </div>
                              )}
                            </div>

                            <div className="flex items-center gap-1.5">
                              <Button
                                size="sm"
                                variant="ghost"
                                onPress={() =>
                                  setExpandedBlock(expandedBlock === block.id ? null : block.id)
                                }
                              >
                                <Plus size={13} />
                                <span>待办</span>
                              </Button>

                              <Button
                                size="sm"
                                variant="secondary"
                                onPress={() => onPreviewPopup(block.id)}
                              >
                                <Bell size={12.5} />
                                <span>弹窗</span>
                              </Button>

                              <button
                                type="button"
                                title={isDone ? '取消完成标记' : '标记本时段已完成'}
                                onClick={() => onToggleBlockDone(block.id)}
                                className={`flex h-6 w-6 cursor-pointer items-center justify-center rounded-full border transition-all ${
                                  isDone
                                    ? 'border-emerald-500 bg-emerald-500 text-zinc-950'
                                    : 'border-white/25 bg-white/5 text-transparent hover:border-accent'
                                }`}
                              >
                                <Check size={13} strokeWidth={3} />
                              </button>
                            </div>
                          </Card.Content>
                        </Card>
                      );
                    })}
                  </div>

                  {/* GitHub-style Monthly Study Activity Heatmap */}
                  <MonthlyActivityCard
                    logs={state.logs || {}}
                    todayDate={status.todayDate}
                    totalStagesPerDay={Math.max(1, enabledBlocks.length)}
                    totalStudyDays={status.totalStudyDays || 0}
                    currentStreakDays={status.currentStreakDays || 0}
                  />
                </Tabs.Panel>

                {/* Tab 2: 24-Hour Horizontal Layered Day Timeline View */}
                <Tabs.Panel id="timeline" className="p-0">
                  <WeekTimelineView
                    todayDate={status.todayDate}
                    currentTime={status.currentTime}
                    blocks={state.blocks || []}
                    logs={state.logs || {}}
                    onToggleBlockDone={(date, blockId) => onToggleBlockDone(blockId, date)}
                    onPreviewPopup={onPreviewPopup}
                    onAddScheduleBlock={async (newBlock) => {
                      await onSaveBlocks([...(state.blocks || []), newBlock]);
                    }}
                  />
                </Tabs.Panel>
              </Tabs>
            )}

            {tab === 'review' && (
              <Card className="rounded-xl border border-white/[0.08] bg-[#16161c] p-0 shadow-none">
                <Card.Header className="flex flex-row items-center justify-between gap-4 p-5 pb-3">
                  <div>
                    <Card.Title className="flex items-center gap-2 text-base font-semibold text-white">
                      <RotateCcw size={16} className="text-amber-400" />
                      <span>16:30 – 17:00 每日复盘结账本</span>
                    </Card.Title>
                    <Card.Description className="mt-1 text-xs text-zinc-400">
                      白天独立做题遇到卡壳或算错的题先记在这里；16:30 弹窗响起时合上答案逐道重算打勾，做到当天结账、不留债。
                    </Card.Description>
                  </div>

                  <Chip
                    size="sm"
                    variant="soft"
                    color={
                      totalReviews > 0 && resolvedReviews === totalReviews
                        ? 'success'
                        : 'warning'
                    }
                  >
                    {totalReviews === 0
                      ? '今日暂无卡壳记录'
                      : resolvedReviews === totalReviews
                      ? `今日 ${totalReviews} 题已全部结账`
                      : `待重算 ${totalReviews - resolvedReviews} / 共 ${totalReviews} 题`}
                  </Chip>
                </Card.Header>

                <Card.Content className="flex flex-col gap-4 p-5 pt-2">
                  <form
                    className="grid grid-cols-[1fr_1fr_auto] items-center gap-2.5"
                    onSubmit={handleAddReviewSubmit}
                  >
                    <Input
                      fullWidth
                      placeholder="卡壳 / 算错的题目或知识点（如：分部积分第 4 题）"
                      value={reviewTopic}
                      onChange={(e) => setReviewTopic(e.target.value)}
                    />
                    <Input
                      fullWidth
                      placeholder="错因 / 卡壳点（如：负号漏翻、边界条件遗漏）"
                      value={reviewReason}
                      onChange={(e) => setReviewReason(e.target.value)}
                    />
                    <Button type="submit" variant="primary" size="md">
                      <Plus size={14} />
                      <span>记入结账本</span>
                    </Button>
                  </form>

                  <Separator />

                  <div className="flex flex-col gap-2.5">
                    {(todayLog.reviews || []).length === 0 ? (
                      <div className="py-10 text-center text-xs text-zinc-500">
                        还没有记入卡壳题。14:00–16:30 独立做题遇到卡壳时，随时来这里随手记一笔。
                      </div>
                    ) : (
                      (todayLog.reviews || []).map((rev) => (
                        <div
                          key={rev.id}
                          className={`flex items-start justify-between gap-3 rounded-xl border p-3.5 transition-all ${
                            rev.resolved
                              ? 'border-emerald-500/25 bg-emerald-500/[0.06]'
                              : 'border-white/[0.08] bg-white/[0.03]'
                          }`}
                        >
                          <button
                            type="button"
                            className="flex flex-1 cursor-pointer items-start gap-3 text-left"
                            onClick={() => onToggleReview(rev.id)}
                          >
                            <span
                              className={`mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full border transition-all ${
                                rev.resolved
                                  ? 'border-emerald-500 bg-emerald-500 text-zinc-950'
                                  : 'border-white/25 text-transparent'
                              }`}
                            >
                              <Check size={12} strokeWidth={3} />
                            </span>
                            <div>
                              <div
                                className={`text-sm font-semibold ${
                                  rev.resolved ? 'line-through text-zinc-400' : 'text-white'
                                }`}
                              >
                                {rev.topic}
                              </div>
                              {rev.reason && (
                                <div className="mt-0.5 text-xs text-zinc-400">
                                  卡壳点：{rev.reason}
                                </div>
                              )}
                              <div className="mt-1 text-[11px] text-zinc-500">
                                记录于 {rev.createdAt} ·{' '}
                                {rev.resolved ? '已重算结账' : '待 16:30 重算'}
                              </div>
                            </div>
                          </button>

                          <Button
                            isIconOnly
                            size="sm"
                            variant="ghost"
                            aria-label="删除记录"
                            onPress={() => onDeleteReview(rev.id)}
                          >
                            <Trash2 size={13} />
                          </Button>
                        </div>
                      ))
                    )}
                  </div>
                </Card.Content>
              </Card>
            )}

            {/* Focus-Specific Settings (Inside Focus Group) */}
            {tab === 'focus-settings' && (
              <>
                <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                  <Card.Header className="p-5 pb-2">
                    <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
                      <SlidersHorizontal size={16} className="text-accent" />
                      <span>专注定时与提醒设置</span>
                    </Card.Title>
                  </Card.Header>

                  <Card.Content className="flex flex-col gap-3.5 p-5 pt-2">
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">全天专注提醒开关</div>
                        <div className="mt-0.5 text-xs text-muted">
                          开启后全天按每日时段自动提醒，且时段结束后自动勾选计入学习天数；关闭后不再提醒。
                        </div>
                      </div>
                      <Switch
                        isSelected={state.settings.globalPopupEnabled}
                        onChange={(checked) => updateSetting({ globalPopupEnabled: checked })}
                        aria-label="全天专注提醒开关"
                      >
                        <Switch.Content>
                          <Switch.Control>
                            <Switch.Thumb />
                          </Switch.Control>
                        </Switch.Content>
                      </Switch>
                    </div>

                    <Separator />

                    {/* Reminder Presentation Style: Modal vs Desktop Toast */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">提醒展现方式</div>
                        <div className="mt-0.5 text-xs text-muted">
                          可选择醒目的居中大弹窗，或更轻巧不打断视线的桌面 Toast 提醒。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {(
                          [
                            { key: 'modal', label: '大弹窗提醒' },
                            { key: 'toast', label: 'Toast 轻提示' },
                          ] as const
                        ).map((opt) => (
                          <Button
                            key={opt.key}
                            size="sm"
                            variant={
                              (state.settings.reminderStyle || 'modal') === opt.key
                                ? 'primary'
                                : 'secondary'
                            }
                            onPress={() => updateSetting({ reminderStyle: opt.key })}
                          >
                            {opt.label}
                          </Button>
                        ))}
                        <Button
                          size="sm"
                          variant="secondary"
                          onPress={() => onPreviewPopup('')}
                        >
                          <BellRing size={13} />
                          <span>预览</span>
                        </Button>
                      </div>
                    </div>

                    {/* Toast Position Selector */}
                    {(state.settings.reminderStyle || 'modal') === 'toast' && (
                      <>
                        <Separator />
                        <div className="flex items-center justify-between gap-4">
                          <div>
                            <div className="text-sm font-medium text-foreground">Toast 提醒位置</div>
                            <div className="mt-0.5 text-xs text-muted">
                              设置桌面 Toast 提醒弹出时停靠在屏幕上方居中或四角位置。
                            </div>
                          </div>
                          <div className="flex flex-wrap items-center gap-1.5">
                            {(
                              [
                                { key: 'top-center', label: '上方居中' },
                                { key: 'top-left', label: '左上角' },
                                { key: 'top-right', label: '右上角' },
                                { key: 'bottom-left', label: '左下角' },
                                { key: 'bottom-right', label: '右下角' },
                              ] as const
                            ).map((pos) => (
                              <Button
                                key={pos.key}
                                size="sm"
                                variant={
                                  (state.settings.toastPosition || 'top-center') === pos.key
                                    ? 'primary'
                                    : 'secondary'
                                }
                                onPress={() => updateSetting({ toastPosition: pos.key })}
                              >
                                {pos.label}
                              </Button>
                            ))}
                          </div>
                        </div>
                      </>
                    )}

                    <Separator />

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">提醒提示音</div>
                        <div className="mt-0.5 text-xs text-muted">
                          提醒出现时自动播放柔和的和弦提示音。
                        </div>
                      </div>
                      <div className="flex items-center gap-2.5">
                        <Button size="sm" variant="secondary" onPress={() => playAppleChime('start')}>
                          <Volume2 size={13} />
                          <span>试听</span>
                        </Button>
                        <Switch
                          isSelected={state.settings.soundEnabled}
                          onChange={(checked) => updateSetting({ soundEnabled: checked })}
                          aria-label="提示音"
                        >
                          <Switch.Content>
                            <Switch.Control>
                              <Switch.Thumb />
                            </Switch.Control>
                          </Switch.Content>
                        </Switch>
                      </div>
                    </div>

                    <Separator />

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">稍后提醒间隔</div>
                        <div className="mt-0.5 text-xs text-muted">
                          点击「稍后提醒」后再次弹出的分钟数。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {[3, 5, 10].map((min) => (
                          <Button
                            key={min}
                            size="sm"
                            variant={state.settings.snoozeMinutes === min ? 'primary' : 'secondary'}
                            onPress={() => updateSetting({ snoozeMinutes: min })}
                          >
                            {min} 分钟
                          </Button>
                        ))}
                      </div>
                    </div>
                  </Card.Content>
                </Card>

                {/* Schedule Editor */}
                <Card className="rounded-xl border border-white/[0.08] bg-[#16161c] p-0 shadow-none">
                  <Card.Header className="flex flex-row items-center justify-between p-5 pb-3">
                    <Card.Title className="flex items-center gap-2 text-base font-semibold text-white">
                      <CalendarClock size={16} className="text-indigo-400" />
                      <span>自定义时段安排</span>
                    </Card.Title>
                    <div className="flex items-center gap-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onPress={async () => {
                          await onResetBlocks();
                          setEditingBlocks(null);
                        }}
                      >
                        恢复默认建议
                      </Button>
                      {editingBlocks && (
                        <Button size="sm" variant="primary" onPress={handleCommitBlocks}>
                          保存时段修改
                        </Button>
                      )}
                    </div>
                  </Card.Header>

                  <Card.Content className="flex flex-col gap-2.5 p-5 pt-1">
                    {blocksForEdit.map((b, idx) => (
                      <div
                        key={b.id}
                        className="grid grid-cols-[76px_76px_1.15fr_1.65fr_auto] items-center gap-2"
                      >
                        <Input
                          className="tabular text-xs"
                          value={b.startTime}
                          onChange={(e) => handleEditBlockField(idx, 'startTime', e.target.value)}
                        />
                        <Input
                          className="tabular text-xs"
                          value={b.endTime}
                          onChange={(e) => handleEditBlockField(idx, 'endTime', e.target.value)}
                        />
                        <Input
                          className="text-xs"
                          value={b.title}
                          onChange={(e) => handleEditBlockField(idx, 'title', e.target.value)}
                        />
                        <Input
                          className="text-xs"
                          value={b.description}
                          onChange={(e) =>
                            handleEditBlockField(idx, 'description', e.target.value)
                          }
                        />
                        <Switch
                          isSelected={b.enabled}
                          onChange={(checked) => handleEditBlockField(idx, 'enabled', checked)}
                          aria-label={`启用 ${b.title}`}
                        >
                          <Switch.Content>
                            <Switch.Control>
                              <Switch.Thumb />
                            </Switch.Control>
                          </Switch.Content>
                        </Switch>
                      </div>
                    ))}
                  </Card.Content>
                </Card>
              </>
            )}

            {/* Screenshot Standalone Section */}
            {tab === 'screenshot-settings' && (
              <ScreenshotSettingsPanel
                settings={state.settings}
                hotkeyRegistered={status.screenshotHotkeyRegistered}
                onUpdateSetting={updateSetting}
                onOpenHotkeyModal={() => openHotkeyModal('screenshot')}
                onTriggerScreenshot={onTriggerScreenshot}
                onFetchModels={onFetchAIModels}
                onGoAIProviders={() => setTab('ai-providers')}
              />
            )}

            {/* AI Providers Standalone Section */}
            {tab === 'ai-providers' && (
              <AIProvidersPanel
                providers={state.settings.aiProviders || []}
                onSaveProviders={(next) => updateSetting({ aiProviders: next })}
                onFetchModels={onFetchAIModels}
              />
            )}

            {/* Quick Launcher Group: General & Custom Hotkey */}
            {tab === 'launcher-general' && (
              <>
                <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                  <Card.Header className="p-5 pb-2">
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
                          <Keyboard size={16} className="text-accent" />
                          <span>快速启动 · 快捷键与索引</span>
                        </Card.Title>
                        <Card.Description className="mt-1 text-xs text-muted">
                          独立悬浮搜索窗口，随时秒搜本机应用、计算数学算式与快捷网页搜索。
                        </Card.Description>
                      </div>
                      <Chip
                        size="sm"
                        variant="soft"
                        color={status.launcherHotkeyRegistered ? 'success' : 'warning'}
                        className="h-6 text-[11px]"
                      >
                        {status.launcherHotkeyRegistered
                          ? `快捷键已就绪 · 已索引 ${status.launcherIndexCount} 项`
                          : '快捷键未注册 / 可能被占用'}
                      </Chip>
                    </div>
                  </Card.Header>

                  <Card.Content className="flex flex-col gap-4 p-5 pt-2">
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">启用全局快速启动</div>
                        <div className="mt-0.5 text-xs text-muted">
                          开启后在任意软件界面按快捷键即可于屏幕中央唤出独立搜索胶囊。
                        </div>
                      </div>
                      <div className="flex items-center gap-2">
                        {(state.launcherHiddenIds?.length || 0) > 0 && (
                          <Button
                            size="sm"
                            variant="secondary"
                            onPress={onRestoreHiddenLauncherItems}
                          >
                            <RotateCcw size={13} />
                            <span>恢复隐藏 ({state.launcherHiddenIds.length})</span>
                          </Button>
                        )}
                        <Button size="sm" variant="secondary" onPress={onOpenLauncher}>
                          <Search size={13} />
                          <span>立即呼出</span>
                        </Button>
                        <Button size="sm" variant="secondary" onPress={onRebuildLauncherIndex}>
                          <RefreshCw size={13} />
                          <span>重建索引</span>
                        </Button>
                        <Switch
                          isSelected={state.settings.launcherEnabled}
                          onChange={(checked) => updateSetting({ launcherEnabled: checked })}
                          aria-label="启用全局快速启动"
                        >
                          <Switch.Content>
                            <Switch.Control>
                              <Switch.Thumb />
                            </Switch.Control>
                          </Switch.Content>
                        </Switch>
                      </div>
                    </div>

                    <Separator />

                    {/* Flow-Launcher-style Hotkey Setting Row with HeroUI Kbd Keycaps */}
                    <div
                      role="button"
                      tabIndex={0}
                      onClick={() => openHotkeyModal('launcher')}
                      onKeyDown={(e) => {
                        if (e.key === 'Enter' || e.key === ' ') {
                          e.preventDefault();
                          openHotkeyModal('launcher');
                        }
                      }}
                      className="flex cursor-pointer items-center justify-between gap-4 rounded-xl border border-border bg-surface-secondary px-4 py-3.5 transition-colors hover:border-white/20 hover:bg-surface-tertiary"
                    >
                      <div className="flex items-center gap-3.5">
                        <span className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-default text-foreground">
                          <Keyboard size={18} />
                        </span>
                        <div>
                          <div className="text-sm font-semibold text-foreground">
                            打开 Areo 快速启动
                          </div>
                          <div className="mt-0.5 text-xs text-muted">
                            点击设置显示/隐藏快速启动的全局快捷键。
                          </div>
                        </div>
                      </div>

                      <div className="flex shrink-0 items-center gap-1.5 rounded-xl border border-border bg-background/80 px-2.5 py-1.5">
                        {state.settings.launcherEnabled ? (
                          parseHotkeyTokens(state.settings.launcherHotkey || 'Ctrl+Space').map(
                            (keyToken) => (
                              <Kbd
                                key={keyToken}
                                className="min-w-[36px] justify-center rounded-md bg-accent/85 px-2.5 py-1 text-xs font-semibold text-white"
                              >
                                <Kbd.Content>{keyToken}</Kbd.Content>
                              </Kbd>
                            )
                          )
                        ) : (
                          <span className="px-2 py-0.5 text-xs text-muted">未设置</span>
                        )}
                      </div>
                    </div>

                    {/* Screenshot moved to its own standalone sidebar section */}

                    <Separator />

                    {/* Unified Default Search Engine Dropdown (HeroUI Select + ListBox) */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">默认搜索引擎</div>
                        <div className="mt-0.5 text-xs text-muted">
                          同时用于快捷命令{' '}
                          <code className="rounded bg-default px-1.5 py-0.5 font-mono text-[11px] text-accent">
                            s 关键词
                          </code>{' '}
                          与无本地匹配时自动显示的默认网页搜索。
                        </div>
                      </div>

                      <Select
                        aria-label="默认搜索引擎"
                        className="w-[184px] shrink-0"
                        value={state.settings.launcherDefaultSearchEngine || 'bing'}
                        onChange={(val) => {
                          if (!val) return;
                          const nextEng = String(val);
                          void updateSetting({
                            launcherDefaultSearchEngine: nextEng,
                            launcherFallbackSearchEngine: nextEng,
                          });
                        }}
                      >
                        <Select.Trigger>
                          <Select.Value />
                          <Select.Indicator />
                        </Select.Trigger>
                        <Select.Popover>
                          <ListBox>
                            {(
                              [
                                { key: 'bing', label: 'Bing 必应', icon: bingIcon },
                                { key: 'google', label: 'Google 谷歌', icon: googleIcon },
                                { key: 'baidu', label: '百度搜索', icon: baiduIcon },
                                { key: 'bilibili', label: 'Bilibili', icon: bilibiliIcon },
                                { key: 'github', label: 'GitHub', icon: githubIcon },
                              ] as const
                            ).map((eng) => (
                              <ListBox.Item key={eng.key} id={eng.key} textValue={eng.label}>
                                <span className="inline-flex items-center gap-2">
                                  <img
                                    src={eng.icon}
                                    alt={eng.label}
                                    className="h-4 w-4 shrink-0 object-contain"
                                  />
                                  <span>{eng.label}</span>
                                </span>
                                <ListBox.ItemIndicator />
                              </ListBox.Item>
                            ))}
                          </ListBox>
                        </Select.Popover>
                      </Select>
                    </div>

                    <Separator />

                    {/* Quick Command Cheat Sheet */}
                    <div className="flex flex-col gap-2">
                      <div className="text-xs font-semibold text-muted">内置快捷搜索前缀与效率工具</div>
                      <div className="grid grid-cols-3 gap-2 text-xs">
                        {[
                          { cmd: '截图 / jt', desc: '屏幕截图', icon: null, kind: 'screenshot' },
                          { cmd: 'color / ys', desc: '颜色吸管', icon: null, kind: 'color' },
                          { cmd: 'ys #006FEE', desc: '颜色预览', icon: null, kind: 'palette' },
                          { cmd: 's 关键词', desc: '默认搜索', icon: null, kind: 'search' },
                          { cmd: '(12+8)*5', desc: '数学计算器', icon: null, kind: 'calc' },
                          { cmd: 'b 关键词', desc: 'Bing 必应', icon: bingIcon, kind: 'img' },
                          { cmd: 'g 关键词', desc: 'Google 谷歌', icon: googleIcon, kind: 'img' },
                          { cmd: 'bd 关键词', desc: '百度搜索', icon: baiduIcon, kind: 'img' },
                          { cmd: 'bi 关键词', desc: 'Bilibili', icon: bilibiliIcon, kind: 'img' },
                          { cmd: 'gh 关键词', desc: 'GitHub', icon: githubIcon, kind: 'img' },
                        ].map((c) => (
                          <div
                            key={c.cmd}
                            className="flex items-center justify-between gap-2 rounded-lg border border-border bg-surface-secondary px-3 py-2"
                          >
                            <div className="flex min-w-0 items-center gap-2">
                              {c.icon ? (
                                <img
                                  src={c.icon}
                                  alt={c.desc}
                                  className="h-4 w-4 shrink-0 object-contain"
                                />
                              ) : c.kind === 'screenshot' ? (
                                <Scissors size={14} className="shrink-0 text-accent" />
                              ) : c.kind === 'color' ? (
                                <Pipette size={14} className="shrink-0 text-accent" />
                              ) : c.kind === 'palette' ? (
                                <Palette size={14} className="shrink-0 text-sky-400" />
                              ) : c.kind === 'search' ? (
                                <Search size={14} className="shrink-0 text-accent" />
                              ) : (
                                <Sparkles size={14} className="shrink-0 text-amber-400" />
                              )}
                              <code className="truncate font-mono text-[11.5px] font-semibold text-accent">
                                {c.cmd}
                              </code>
                            </div>
                            <span className="shrink-0 text-[11px] text-muted">{c.desc}</span>
                          </div>
                        ))}
                      </div>
                    </div>
                  </Card.Content>
                </Card>
              </>
            )}

            {/* Quick Launcher Group: Appearance Settings */}
            {tab === 'launcher-appearance' && (
              <>
                <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                  <Card.Header className="p-5 pb-2">
                    <div className="flex items-center justify-between gap-3">
                      <div>
                        <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
                          <Palette size={16} className="text-accent" />
                          <span>快速启动 · 外观配置</span>
                        </Card.Title>
                        <Card.Description className="mt-1 text-xs text-muted">
                          基于 HeroUI 原生深色主题（未开启 Vibrant Palette），修改后实时同步到独立启动器窗口。
                        </Card.Description>
                      </div>
                      <div className="flex items-center gap-2">
                        <Button size="sm" variant="secondary" onPress={onOpenLauncher}>
                          <Search size={13} />
                          <span>真机预览</span>
                        </Button>
                        <Button
                          size="sm"
                          variant="secondary"
                          onPress={() =>
                            updateSetting({
                              launcherTheme: DEFAULT_LAUNCHER_CONFIG.theme,
                              launcherSelectionStyle: DEFAULT_LAUNCHER_CONFIG.selectionStyle,
                              launcherRadius: DEFAULT_LAUNCHER_CONFIG.radius,
                              launcherWidth: DEFAULT_LAUNCHER_CONFIG.width,
                              launcherMaxResults: DEFAULT_LAUNCHER_CONFIG.maxResults,
                              launcherShowSubtitle: DEFAULT_LAUNCHER_CONFIG.showSubtitle,
                            })
                          }
                        >
                          <RotateCcw size={13} />
                          <span>恢复默认</span>
                        </Button>
                      </div>
                    </div>
                  </Card.Header>

                  <Card.Content className="flex flex-col gap-4 p-5 pt-2">
                    {/* Live Visual Preview */}
                    <div className="flex flex-col items-center justify-center rounded-2xl border border-border bg-background/80 px-6 py-6">
                      <div className="flex w-full max-w-[540px] flex-col">
                        <div
                          className={`flex h-[48px] w-full items-center gap-2.5 border px-4 shadow-[0_8px_20px_rgba(0,0,0,0.4)] ${previewStyles.radiusClass} ${previewStyles.barBg}`}
                        >
                          <Search size={15} className="shrink-0 text-muted" />
                          <span className="flex-1 text-sm font-medium text-foreground">wx</span>
                          <span className="rounded-full border border-white/[0.12] bg-surface px-2 py-0.5 text-[10px] text-muted">
                            {launcherPreviewCfg.hotkeyLabel}
                          </span>
                        </div>

                        <div className="mt-2 flex flex-col gap-1.5">
                          <div
                            className={`flex h-[44px] w-full items-center justify-between border px-3.5 ${previewStyles.radiusClass} ${previewStyles.activeItemClass}`}
                          >
                            <div className="flex min-w-0 items-center gap-2.5">
                              <img src={logoIcon} alt="Areo" className="h-6 w-6 object-contain" />
                              <div className="flex min-w-0 flex-col">
                                <span
                                  className={`truncate text-[13px] font-semibold leading-tight ${
                                    previewSolidAccent ? 'text-white' : 'text-foreground'
                                  }`}
                                >
                                  Areo DeskTop · 今日专注
                                </span>
                                {launcherPreviewCfg.showSubtitle && (
                                  <span className={`truncate text-[10.5px] ${previewStyles.activeSubClass}`}>
                                    打开今日专注日程与 24 小时时间线
                                  </span>
                                )}
                              </div>
                            </div>
                            <div className="flex shrink-0 items-center gap-1.5">
                              <span
                                className={`inline-flex h-5 items-center rounded-full px-2 text-[10px] font-medium ${previewStyles.activeBadgeClass}`}
                              >
                                专注
                              </span>
                              <span
                                className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10px] font-semibold ${previewStyles.activeHintClass}`}
                              >
                                <CornerDownLeft size={10} />
                                <span>打开</span>
                              </span>
                            </div>
                          </div>

                          <div
                            className={`flex h-[44px] w-full items-center justify-between border px-3.5 ${previewStyles.radiusClass} ${previewStyles.itemBg}`}
                          >
                            <div className="flex min-w-0 items-center gap-2.5">
                              <span className="flex h-6 w-6 shrink-0 items-center justify-center">
                                <img src={bingIcon} alt="Bing" className="h-5 w-5 object-contain" />
                              </span>
                              <div className="flex min-w-0 flex-col">
                                <span className="truncate text-[13px] font-semibold leading-tight text-foreground">
                                  搜索「wx」
                                </span>
                                {launcherPreviewCfg.showSubtitle && (
                                  <span className="truncate text-[10.5px] text-muted">
                                    使用 Bing 必应在线搜索
                                  </span>
                                )}
                              </div>
                            </div>
                            <span className="inline-flex h-5 items-center rounded-full bg-default px-2 text-[10px] font-medium text-muted">
                              Bing
                            </span>
                          </div>
                        </div>
                      </div>
                    </div>

                    {/* Selection Highlight Style */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">选中项高亮样式</div>
                        <div className="mt-0.5 text-xs text-muted">
                          默认为 HeroUI 原生蓝底胶囊选中（与参考图一致）。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {(
                          [
                            { key: 'accent-fill', label: '蓝底胶囊（默认）' },
                            { key: 'border', label: '极简边框' },
                            { key: 'soft', label: '柔和暗底' },
                          ] as const
                        ).map((opt) => (
                          <Button
                            key={opt.key}
                            size="sm"
                            variant={
                              launcherPreviewCfg.selectionStyle === opt.key ? 'primary' : 'secondary'
                            }
                            onPress={() => updateSetting({ launcherSelectionStyle: opt.key })}
                          >
                            {opt.label}
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    {/* Surface Tone */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">胶囊面板底色</div>
                        <div className="mt-0.5 text-xs text-muted">
                          使用标准 HeroUI 深色中性灰阶，关闭 Vibrant Palette 过饱和偏色。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {(
                          [
                            { key: 'heroui-default', label: 'HeroUI 默认深黑' },
                            { key: 'obsidian', label: '极深纯黑' },
                            { key: 'graphite', label: '石墨灰' },
                          ] as const
                        ).map((opt) => (
                          <Button
                            key={opt.key}
                            size="sm"
                            variant={launcherPreviewCfg.theme === opt.key ? 'primary' : 'secondary'}
                            onPress={() => updateSetting({ launcherTheme: opt.key })}
                          >
                            {opt.label}
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    {/* Corner Radius */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">搜索与列表圆角</div>
                        <div className="mt-0.5 text-xs text-muted">
                          控制顶部搜索栏与候选列表项的胶囊圆角曲率。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {(
                          [
                            { key: 'full', label: '全圆角胶囊' },
                            { key: '2xl', label: '大圆角' },
                            { key: 'xl', label: '标准圆角' },
                          ] as const
                        ).map((opt) => (
                          <Button
                            key={opt.key}
                            size="sm"
                            variant={launcherPreviewCfg.radius === opt.key ? 'primary' : 'secondary'}
                            onPress={() => updateSetting({ launcherRadius: opt.key })}
                          >
                            {opt.label}
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    {/* Width & Max Results */}
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">胶囊宽度</div>
                        <div className="mt-0.5 text-xs text-muted">
                          按屏幕分辨率选择最顺手的横向宽度。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {[
                          { val: 580, label: '紧凑 580px' },
                          { val: 660, label: '标准 660px' },
                          { val: 740, label: '宽屏 740px' },
                        ].map((opt) => (
                          <Button
                            key={opt.val}
                            size="sm"
                            variant={launcherPreviewCfg.width === opt.val ? 'primary' : 'secondary'}
                            onPress={() => updateSetting({ launcherWidth: opt.val })}
                          >
                            {opt.label}
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">最大显示结果条数</div>
                        <div className="mt-0.5 text-xs text-muted">
                          输入关键词后展开展示的候选上限。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {[5, 6, 7, 8].map((n) => (
                          <Button
                            key={n}
                            size="sm"
                            variant={launcherPreviewCfg.maxResults === n ? 'primary' : 'secondary'}
                            onPress={() => updateSetting({ launcherMaxResults: n })}
                          >
                            {n} 条
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">显示结果路径与副标题</div>
                        <div className="mt-0.5 text-xs text-muted">
                          关闭后只保留应用图标、主标题与右侧标签，视觉更精简。
                        </div>
                      </div>
                      <Switch
                        isSelected={launcherPreviewCfg.showSubtitle}
                        onChange={(checked) => updateSetting({ launcherShowSubtitle: checked })}
                        aria-label="显示结果路径与副标题"
                      >
                        <Switch.Content>
                          <Switch.Control>
                            <Switch.Thumb />
                          </Switch.Control>
                        </Switch.Content>
                      </Switch>
                    </div>
                  </Card.Content>
                </Card>
              </>
            )}

            {/* Root Page: About Areo DeskTop */}
            {tab === 'about' && (
              <div className="flex flex-col gap-4">
                <Card className="rounded-2xl border border-border bg-surface p-0 shadow-none">
                  <Card.Content className="flex flex-col items-center px-6 py-8 text-center">
                    <img
                      src={logoIcon}
                      alt="Areo DeskTop"
                      className="h-16 w-16 rounded-2xl object-contain"
                    />

                    <div className="mt-4 flex flex-col items-center gap-2">
                      <BrandLogo size="md" />
                      <div className="flex flex-wrap items-center justify-center gap-1.5">
                        <Chip size="sm" variant="soft" color="accent" className="tabular h-5 px-2 text-[11px]">
                          {status.appVersion || 'v0.2.0'}
                        </Chip>
                        <Chip size="sm" variant="soft" color="default" className="h-5 px-2 text-[11px]">
                          MIT License
                        </Chip>
                        <Chip size="sm" variant="soft" color="default" className="h-5 px-2 text-[11px]">
                          Windows 10 / 11
                        </Chip>
                      </div>
                    </div>

                    <p className="mt-3 max-w-md text-sm leading-relaxed text-muted">
                      一个软件搞定大部分快捷工具的 Windows 桌面效率软件。集快速启动、屏幕颜色吸管、颜色预览与全天专注提醒于一体。
                    </p>

                    <div className="mt-5 flex flex-wrap items-center justify-center gap-2.5">
                      <Button
                        size="sm"
                        variant="primary"
                        onPress={() => BrowserOpenURL('https://github.com/Creteper')}
                      >
                        <img src={githubIcon} alt="GitHub" className="h-3.5 w-3.5 object-contain" />
                        <span>Creteper</span>
                        <ExternalLink size={12} />
                      </Button>

                      <Button
                        size="sm"
                        variant="secondary"
                        onPress={() => BrowserOpenURL('https://github.com/Creteper/Areo-DeskTop')}
                      >
                        <span>GitHub 开源仓库</span>
                        <ExternalLink size={12} />
                      </Button>

                      <Button
                        size="sm"
                        variant={updateInfo?.state === 'available' ? 'primary' : 'secondary'}
                        isDisabled={
                          updateInfo?.state === 'checking' ||
                          updateInfo?.state === 'downloading' ||
                          updateInfo?.state === 'installing'
                        }
                        onPress={() => {
                          if (updateInfo?.state === 'available') {
                            void DownloadAndInstallUpdate();
                          } else {
                            void CheckForUpdate();
                          }
                        }}
                      >
                        {updateInfo?.state === 'available' ? (
                          <>
                            <Download size={12.5} />
                            <span>更新到 {updateInfo.latestVersion}</span>
                          </>
                        ) : updateInfo?.state === 'downloading' ? (
                          <span>下载中 {updateInfo.progress}%</span>
                        ) : updateInfo?.state === 'installing' ? (
                          <span>校验通过，安装中...</span>
                        ) : updateInfo?.state === 'checking' ? (
                          <span>检查中...</span>
                        ) : (
                          <>
                            <RefreshCw size={12.5} />
                            <span>检查更新</span>
                          </>
                        )}
                      </Button>

                      <Button
                        size="sm"
                        variant="secondary"
                        onPress={() =>
                          BrowserOpenURL('https://github.com/Creteper/Areo-DeskTop/releases')
                        }
                      >
                        <span>Releases 版本发布</span>
                        <ExternalLink size={12} />
                      </Button>
                    </div>
                  </Card.Content>
                </Card>

                <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                  <Card.Content className="flex flex-col gap-4 p-5">
                    <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
                      <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-surface-secondary p-3.5">
                        <div className="flex items-center gap-2 text-xs font-semibold text-foreground">
                          <Search size={14} className="text-accent" />
                          <span>独立快速启动</span>
                        </div>
                        <p className="text-[11.5px] leading-relaxed text-muted">
                          原生独立悬浮窗口、内存模糊检索、右键更多菜单、快捷网页搜索与实时数学计算。
                        </p>
                      </div>

                      <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-surface-secondary p-3.5">
                        <div className="flex items-center gap-2 text-xs font-semibold text-foreground">
                          <Pipette size={14} className="text-sky-400" />
                          <span>桌面效率工具</span>
                        </div>
                        <p className="text-[11.5px] leading-relaxed text-muted">
                          原生 11×11 像素级屏幕颜色吸管与 HEX / RGB / HSL 快捷颜色实时预览复制。
                        </p>
                      </div>

                      <div className="flex flex-col gap-1.5 rounded-xl border border-border bg-surface-secondary p-3.5">
                        <div className="flex items-center gap-2 text-xs font-semibold text-foreground">
                          <CalendarClock size={14} className="text-emerald-400" />
                          <span>专注计划与活跃</span>
                        </div>
                        <p className="text-[11.5px] leading-relaxed text-muted">
                          大弹窗与桌面 Toast 双模式提醒、过时自动勾选、灵动岛浮窗与月度学习热力图。
                        </p>
                      </div>
                    </div>

                    <Separator />

                    <div className="flex flex-wrap items-center justify-between gap-3 text-xs text-muted">
                      <div className="flex items-center gap-2">
                        <span>作者：</span>
                        <button
                          type="button"
                          onClick={() => BrowserOpenURL('https://github.com/Creteper')}
                          className="inline-flex cursor-pointer items-center gap-1 font-semibold text-foreground transition-colors hover:text-accent"
                        >
                          <span>Creteper</span>
                          <ExternalLink size={11} />
                        </button>
                      </div>

                      <div className="flex items-center gap-2">
                        <span>Wails v2 · Go · React 19 · HeroUI v3</span>
                        <span className="opacity-40">|</span>
                        <span>MIT © 2026 Creteper</span>
                      </div>
                    </div>
                  </Card.Content>
                </Card>
              </div>
            )}

            {/* Software-level General Preferences (Outside Group, Top of Sidebar) */}
            {tab === 'preferences' && (
              <>
                <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
                  <Card.Header className="p-5 pb-2">
                    <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
                      <Settings size={16} className="text-accent" />
                      <span>软件首选项</span>
                    </Card.Title>
                    <Card.Description className="mt-1 text-xs text-muted">
                      管理 Areo DeskTop 的启动行为、窗口关闭动作与退出控制。
                    </Card.Description>
                  </Card.Header>

                  <Card.Content className="flex flex-col gap-3.5 p-5 pt-2">
                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">
                          开机自动运行（Windows 登录自启）
                        </div>
                        <div className="mt-0.5 text-xs text-muted">
                          开机自动静默驻留系统托盘。当前注册表状态：
                          <strong className="ml-1 text-foreground">
                            {status.autoStartReg ? '已开启' : '未开启'}
                          </strong>
                        </div>
                      </div>
                      <Switch
                        isSelected={state.settings.autoStart}
                        onChange={(checked) => updateSetting({ autoStart: checked })}
                        aria-label="开机自动运行"
                      >
                        <Switch.Content>
                          <Switch.Control>
                            <Switch.Thumb />
                          </Switch.Control>
                        </Switch.Content>
                      </Switch>
                    </div>

                    <Separator />

                    {/* Automatic GitHub Release Update with SHA-256 Verification */}
                    <div className="flex flex-col gap-2.5">
                      <div className="flex items-center justify-between gap-4">
                        <div className="flex items-center gap-2.5">
                          <span className="text-sm font-medium text-foreground">
                            自动检查并更新（SHA-256 校验）
                          </span>
                          <Chip
                            size="sm"
                            variant="soft"
                            color={
                              updateInfo?.state === 'available'
                                ? 'accent'
                                : updateInfo?.state === 'error'
                                ? 'danger'
                                : updateInfo?.state === 'up-to-date'
                                ? 'success'
                                : 'default'
                            }
                            className="h-5 text-[10.5px]"
                          >
                            {updateInfo?.state === 'checking'
                              ? '检查中...'
                              : updateInfo?.state === 'available'
                              ? `新版本 ${updateInfo.latestVersion}`
                              : updateInfo?.state === 'downloading'
                              ? `下载中 ${updateInfo.progress}%`
                              : updateInfo?.state === 'installing'
                              ? 'SHA-256 通过，安装中...'
                              : updateInfo?.state === 'up-to-date'
                              ? `已是最新 (${status.appVersion || 'v0.2.0'})`
                              : updateInfo?.state === 'error'
                              ? '更新失败'
                              : status.appVersion || 'v0.2.0'}
                          </Chip>
                        </div>

                        <div className="flex items-center gap-2.5">
                          <Button
                            size="sm"
                            variant={updateInfo?.state === 'available' ? 'primary' : 'secondary'}
                            isDisabled={
                              updateInfo?.state === 'checking' ||
                              updateInfo?.state === 'downloading' ||
                              updateInfo?.state === 'installing'
                            }
                            onPress={() => {
                              if (updateInfo?.state === 'available') {
                                void DownloadAndInstallUpdate();
                              } else {
                                void CheckForUpdate();
                              }
                            }}
                          >
                            {updateInfo?.state === 'available' ? (
                              <>
                                <Download size={13} />
                                <span>立即更新</span>
                              </>
                            ) : (
                              <>
                                <RefreshCw
                                  size={13}
                                  className={updateInfo?.state === 'checking' ? 'animate-spin' : ''}
                                />
                                <span>检查更新</span>
                              </>
                            )}
                          </Button>

                          <Switch
                            isSelected={state.settings.autoUpdate ?? true}
                            onChange={(checked) => updateSetting({ autoUpdate: checked })}
                            aria-label="自动检查并更新"
                          >
                            <Switch.Content>
                              <Switch.Control>
                                <Switch.Thumb />
                              </Switch.Control>
                            </Switch.Content>
                          </Switch>
                        </div>
                      </div>

                      {updateInfo?.state === 'downloading' && (
                        <div className="h-1.5 w-full overflow-hidden rounded-full bg-surface-secondary">
                          <div
                            className="h-full rounded-full bg-accent transition-all duration-150"
                            style={{ width: `${Math.max(2, updateInfo.progress || 0)}%` }}
                          />
                        </div>
                      )}

                      {updateInfo?.state === 'error' && updateInfo.error && (
                        <div className="text-xs text-danger">{updateInfo.error}</div>
                      )}
                    </div>

                    <Separator />

                    <div className="flex items-center justify-between gap-4">
                      <div>
                        <div className="text-sm font-medium text-foreground">点击红色关闭按钮时</div>
                        <div className="mt-0.5 text-xs text-muted">
                          选择点击左上角红色关闭按钮后的默认行为，默认首次询问。
                        </div>
                      </div>
                      <div className="flex items-center gap-1.5">
                        {(
                          [
                            { key: 'ask', label: '每次询问' },
                            { key: 'tray', label: '最小化到托盘' },
                            { key: 'quit', label: '完全退出' },
                          ] as const
                        ).map((opt) => (
                          <Button
                            key={opt.key}
                            size="sm"
                            variant={currentCloseBehavior === opt.key ? 'primary' : 'secondary'}
                            onPress={() =>
                              updateSetting({
                                closeBehavior: opt.key,
                                minimizeToTrayOnClose: opt.key !== 'quit',
                              })
                            }
                          >
                            {opt.label}
                          </Button>
                        ))}
                      </div>
                    </div>

                    <Separator />

                    <div className="flex items-center justify-between gap-4 pt-0.5">
                      <div>
                        <div className="text-sm font-medium text-foreground">退出应用</div>
                        <div className="mt-0.5 text-xs text-muted">
                          完全终止 Areo DeskTop 进程与后台定时提醒。
                        </div>
                      </div>
                      <Button variant="danger-soft" size="sm" onPress={onQuit}>
                        <Power size={13.5} />
                        <span>彻底退出</span>
                      </Button>
                    </div>
                  </Card.Content>
                </Card>
              </>
            )}
          </div>
        </main>
      </div>

      {/* Flow-Launcher-style Interactive Hotkey Recorder Modal (Official HeroUI Modal + Kbd + Alert) */}
      <Modal
        isOpen={hotkeyModalTarget !== null}
        onOpenChange={(open) => {
          if (!open) setHotkeyModalTarget(null);
        }}
      >
        <Modal.Backdrop variant="blur" className="rounded-[24px] overflow-hidden">
          <Modal.Container placement="center" size="sm">
            <Modal.Dialog className="rounded-2xl border border-border bg-surface p-0">
              <Modal.Header className="px-6 pt-5 pb-2">
                <Modal.Heading className="text-base font-bold text-foreground">
                  {hotkeyModalTarget === 'screenshot' ? '屏幕截图快捷键' : '打开 Areo 快速启动'}
                </Modal.Heading>
                <p className="mt-1 text-xs text-muted">按下您想要用于此功能的键。</p>
              </Modal.Header>

              <Modal.Body className="flex flex-col items-center gap-5 px-6 py-6">
                {/* Large Centered Live Keycap Preview */}
                <div className="flex min-h-[56px] items-center justify-center gap-2.5">
                  {draftHotkeyKeys.length > 0 ? (
                    draftHotkeyKeys.map((k, idx) => (
                      <Kbd
                        key={`${k}-${idx}`}
                        className="min-w-[54px] justify-center rounded-lg bg-accent px-4 py-2 text-base font-bold text-white shadow-sm"
                      >
                        <Kbd.Content>{k}</Kbd.Content>
                      </Kbd>
                    ))
                  ) : (
                    <span className="text-sm text-muted">请按下组合键...</span>
                  )}
                </div>

                {/* Preset Quick-Fill Row */}
                <div className="flex flex-wrap items-center justify-center gap-1.5">
                  {(hotkeyModalTarget === 'screenshot'
                    ? (['Ctrl+Shift+A', 'Alt+A', 'F1', 'PrintScreen'] as const)
                    : (['Ctrl+Space', 'Alt+Space', 'Ctrl+Shift+Space'] as const)
                  ).map((preset) => (
                    <Button
                      key={preset}
                      size="sm"
                      variant={draftHotkeyCombo === preset ? 'primary' : 'secondary'}
                      className="h-7 px-2.5 text-[11.5px]"
                      onPress={() => {
                        setDraftHotkeyKeys(parseHotkeyTokens(preset));
                        setDraftHotkeyCombo(preset);
                        setDraftHotkeyValid(true);
                      }}
                    >
                      {preset}
                    </Button>
                  ))}
                </div>

                {/* Invalid Hotkey Warning Banner (Official HeroUI Alert) */}
                {!draftHotkeyValid && (
                  <Alert status="warning" className="w-full">
                    <Alert.Indicator />
                    <Alert.Content>
                      <Alert.Title className="text-xs font-medium">
                        当前热键不可用。（需包含 Ctrl / Alt / Shift / Win 之一 + 主键，或单独 F1–F12）
                      </Alert.Title>
                    </Alert.Content>
                  </Alert>
                )}
              </Modal.Body>

              <Modal.Footer className="grid w-full grid-cols-4 gap-2 border-t border-border bg-surface-secondary/60 px-5 py-3.5">
                <Button
                  size="sm"
                  variant="primary"
                  fullWidth
                  className="w-full"
                  isDisabled={!draftHotkeyValid || !draftHotkeyCombo}
                  onPress={async () => {
                    if (!draftHotkeyCombo) return;
                    if (hotkeyModalTarget === 'screenshot') {
                      await updateSetting({
                        screenshotHotkey: draftHotkeyCombo,
                        screenshotEnabled: true,
                      });
                    } else {
                      await updateSetting({
                        launcherHotkey: draftHotkeyCombo,
                        launcherEnabled: true,
                      });
                    }
                    setHotkeyModalTarget(null);
                  }}
                >
                  保存
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  fullWidth
                  className="w-full"
                  onPress={() => {
                    const def = hotkeyModalTarget === 'screenshot' ? 'Ctrl+Shift+A' : 'Ctrl+Space';
                    setDraftHotkeyKeys(parseHotkeyTokens(def));
                    setDraftHotkeyCombo(def);
                    setDraftHotkeyValid(true);
                  }}
                >
                  重置
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  fullWidth
                  className="w-full"
                  onPress={async () => {
                    if (hotkeyModalTarget === 'screenshot') {
                      await updateSetting({ screenshotEnabled: false });
                    } else {
                      await updateSetting({ launcherEnabled: false });
                    }
                    setHotkeyModalTarget(null);
                  }}
                >
                  删除
                </Button>
                <Button
                  size="sm"
                  variant="secondary"
                  fullWidth
                  className="w-full"
                  onPress={() => setHotkeyModalTarget(null)}
                >
                  取消
                </Button>
              </Modal.Footer>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>

      {/* First-click Red Close Button Prompt Dialog */}
      {showClosePrompt && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center rounded-[24px] bg-black/60 p-4 backdrop-blur-xs"
          onClick={() => setShowClosePrompt(false)}
        >
          <Card
            className="animate-popup-spring w-full max-w-[400px] rounded-2xl border border-white/[0.12] bg-[#18181f] p-0 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <Card.Header className="p-5 pb-2">
              <Card.Title className="text-base font-semibold text-white">
                关闭 Areo DeskTop
              </Card.Title>
              <Card.Description className="mt-1 text-xs leading-relaxed text-zinc-400">
                请选择点击关闭按钮时的操作。若最小化到系统托盘，后台定时弹窗提醒会继续运行；后续可随时在「首选项」中修改。
              </Card.Description>
            </Card.Header>

            <Card.Content className="flex flex-col gap-4 p-5 pt-3">
              <div className="flex items-center justify-between rounded-lg border border-white/[0.08] bg-white/[0.03] px-3 py-2">
                <span className="text-xs text-zinc-300">记住我的选择，下次不再提示</span>
                <Switch
                  size="sm"
                  isSelected={rememberCloseChoice}
                  onChange={setRememberCloseChoice}
                  aria-label="记住我的选择"
                >
                  <Switch.Content>
                    <Switch.Control>
                      <Switch.Thumb />
                    </Switch.Control>
                  </Switch.Content>
                </Switch>
              </div>

              <div className="grid w-full grid-cols-2 gap-2">
                <Button
                  variant="primary"
                  size="md"
                  fullWidth
                  className="w-full"
                  onPress={() => handleConfirmClose('tray')}
                >
                  最小化到托盘
                </Button>
                <Button
                  variant="danger-soft"
                  size="md"
                  fullWidth
                  className="w-full"
                  onPress={() => handleConfirmClose('quit')}
                >
                  完全退出
                </Button>
              </div>

              <Button
                variant="ghost"
                size="sm"
                fullWidth
                className="w-full text-zinc-400"
                onPress={() => setShowClosePrompt(false)}
              >
                取消
              </Button>
            </Card.Content>
          </Card>
        </div>
      )}
    </div>
  );
};
