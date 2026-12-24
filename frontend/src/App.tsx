import { useCallback, useEffect, useRef, useState } from 'react';
import { motion } from 'framer-motion';
import {
  AddReviewItem,
  AddTodo,
  CloseLauncher,
  CloseOCRView,
  CopyDataURIImage,
  CopyOCRImage,
  CopyTextToClipboard,
  DeleteReviewItem,
  DeleteTodo,
  DismissPopup,
  ExecuteLauncherAction,
  ExecuteLauncherItem,
  FetchAllAIModels,
  GetActiveOCR,
  GetActivePopup,
  GetAppState,
  GetRuntimeStatus,
  HideToTray,
  MinimizeWindow,
  OpenLauncher,
  QuitApp,
  RebuildLauncherIndex,
  ResetDefaultBlocks,
  RestToday,
  RestoreHiddenLauncherItems,
  ResumeTodayFocus,
  SaveBlocks,
  SaveDataURIImage,
  SaveOCRImage,
  SaveSettings,
  SearchLauncher,
  SetPillHover,
  SetWindowMode,
  SkipCurrentBlock,
  SnoozePopup,
  ToggleBlockCompleted,
  ToggleReviewResolved,
  ToggleTodo,
  TranslateCurrentOCR,
  TriggerPreviewPopup,
  TriggerScreenshot,
} from '../wailsjs/go/main/App';
import { main } from '../wailsjs/go/models';
import { EventsOn } from '../wailsjs/runtime/runtime';
import { DashboardView } from './components/DashboardView';
import { GlobalPopupView } from './components/GlobalPopupView';
import { LauncherView } from './components/LauncherView';
import { MiniPillView } from './components/MiniPillView';
import { OcrResultView } from './components/OcrResultView';
import { playAppleChime } from './utils/sound';

const DEFAULT_PILL_STATE = main.PillState.createFrom({
  dock: 'top-center',
  collapsed: false,
});

function App() {
  const [state, setState] = useState<main.AppState | null>(null);
  const [status, setStatus] = useState<main.RuntimeStatus | null>(null);
  const [windowMode, setWindowMode] = useState<
    'loading' | 'dashboard' | 'popup' | 'pill' | 'launcher' | 'ocr'
  >('loading');
  const [externalTab, setExternalTab] = useState<string | null>(null);
  const [pillState, setPillState] = useState<main.PillState>(DEFAULT_PILL_STATE);
  const [popup, setPopup] = useState<main.PopupPayload | null>(null);
  const [ocrResult, setOcrResult] = useState<main.OCRResult | null>(null);
  const [toast, setToast] = useState<string | null>(null);
  const soundEnabledRef = useRef(true);
  const lastChimeTriggerRef = useRef<string>('');
  const isLauncherWindowRef = useRef(false);

  const showToast = useCallback((msg: string) => {
    setToast(msg);
    setTimeout(() => {
      setToast((curr) => (curr === msg ? null : curr));
    }, 2600);
  }, []);

  const activatePopup = useCallback((rawPayload: main.PopupPayload) => {
    const parsed = main.PopupPayload.createFrom(rawPayload);
    setPopup(parsed);
    setWindowMode('popup');
    if (
      soundEnabledRef.current &&
      parsed.triggerId &&
      lastChimeTriggerRef.current !== parsed.triggerId
    ) {
      lastChimeTriggerRef.current = parsed.triggerId;
      const kind = (parsed.kind as 'start' | 'break' | 'wrapup' | 'snooze' | 'preview') || 'start';
      playAppleChime(kind);
    }
  }, []);

  const refreshAll = useCallback(async () => {
    try {
      const [s, rt, activePop] = await Promise.all([
        GetAppState(),
        GetRuntimeStatus(),
        GetActivePopup(),
      ]);
      setState(s);
      setStatus(rt);
      if (rt.pillState) {
        setPillState(main.PillState.createFrom(rt.pillState));
      }
      soundEnabledRef.current = s.settings?.soundEnabled ?? true;
      const pop = rt.activePopup || activePop;
      if (rt.windowMode === 'launcher') {
        isLauncherWindowRef.current = true;
        setWindowMode('launcher');
      } else if (rt.windowMode === 'ocr') {
        const ocr = await GetActiveOCR();
        if (ocr) {
          setOcrResult(main.OCRResult.createFrom(ocr));
          setWindowMode('ocr');
        } else {
          setWindowMode('dashboard');
        }
      } else if (rt.windowMode === 'popup' && pop) {
        activatePopup(pop);
      } else if (rt.windowMode === 'pill') {
        setWindowMode('pill');
      } else {
        setWindowMode('dashboard');
      }
    } catch (err) {
      console.error('Failed to initialize Areo DeskTop state:', err);
    }
  }, [activatePopup]);

  useEffect(() => {
    refreshAll();

    const offPopup = EventsOn('areo:popup', (payload: main.PopupPayload) => {
      activatePopup(payload);
    });

    const offMode = EventsOn('areo:mode', (mode: string) => {
      if (isLauncherWindowRef.current) return;
      if (mode === 'pill' || mode === 'popup' || mode === 'dashboard' || mode === 'ocr') {
        setWindowMode(mode);
        if (mode !== 'popup') {
          setPopup(null);
        }
      }
    });

    const offOcrResult = EventsOn('areo:ocr-result', (payload: main.OCRResult) => {
      if (isLauncherWindowRef.current) return;
      if (payload) {
        setOcrResult(main.OCRResult.createFrom(payload));
        setWindowMode('ocr');
      }
    });

    const offPillState = EventsOn('areo:pill-state', (ps: main.PillState) => {
      if (isLauncherWindowRef.current) return;
      setPillState(main.PillState.createFrom(ps));
    });

    const offNavigate = EventsOn('areo:navigate', (tabName: string) => {
      if (isLauncherWindowRef.current) return;
      setExternalTab(tabName);
    });

    const offStateUpdated = EventsOn('areo:state-updated', (updated: main.AppState) => {
      if (isLauncherWindowRef.current) return;
      if (updated) {
        setState(main.AppState.createFrom(updated));
      }
    });

    const timer = setInterval(async () => {
      if (isLauncherWindowRef.current) return;
      try {
        const rt = await GetRuntimeStatus();
        setStatus(rt);
        if (rt.pillState) {
          setPillState(main.PillState.createFrom(rt.pillState));
        }
        if (rt.windowMode === 'popup' && rt.activePopup) {
          activatePopup(rt.activePopup);
        } else if (rt.windowMode === 'pill') {
          setWindowMode('pill');
        }
      } catch {
        // Ignore transient poll errors
      }
    }, 1000);

    return () => {
      offPopup();
      offMode();
      offOcrResult();
      offPillState();
      offNavigate();
      offStateUpdated();
      clearInterval(timer);
    };
  }, [refreshAll, activatePopup]);

  const handleSaveSettings = async (next: main.AppSettings) => {
    try {
      const updated = await SaveSettings(next);
      setState(updated);
      soundEnabledRef.current = updated.settings.soundEnabled;
      const rt = await GetRuntimeStatus();
      setStatus(rt);
      showToast('设置已保存');
    } catch (err) {
      showToast(`保存失败：${String(err)}`);
    }
  };

  const handleSaveBlocks = async (blocks: main.ScheduleBlock[]) => {
    try {
      const updated = await SaveBlocks(blocks);
      setState(updated);
      const rt = await GetRuntimeStatus();
      setStatus(rt);
      showToast('每日时段切分已更新');
    } catch (err) {
      showToast(`保存时段失败：${String(err)}`);
    }
  };

  const handleResetBlocks = async () => {
    const updated = await ResetDefaultBlocks();
    setState(updated);
    const rt = await GetRuntimeStatus();
    setStatus(rt);
    showToast('已恢复默认 10:00–17:00 学习切分');
  };

  const handleSearchLauncher = useCallback(async (q: string) => {
    return await SearchLauncher(q);
  }, []);

  const handleExecuteLauncher = useCallback(async (item: main.LauncherItem) => {
    await ExecuteLauncherItem(item);
  }, []);

  const handleExecuteLauncherAction = useCallback(
    async (actionType: string, item: main.LauncherItem, currentQuery: string) => {
      await ExecuteLauncherAction(actionType, item, currentQuery);
    },
    []
  );

  return (
    <div className="h-full w-full overflow-hidden bg-transparent">
      {windowMode === 'loading' ? (
        <div className="h-full w-full bg-transparent" />
      ) : windowMode === 'launcher' ? (
        <LauncherView
          initialConfig={{
            hotkeyLabel: state?.settings?.launcherHotkey || 'Ctrl+Space',
            theme: state?.settings?.launcherTheme || 'heroui-default',
            selectionStyle: state?.settings?.launcherSelectionStyle || 'accent-fill',
            radius: state?.settings?.launcherRadius || 'full',
            width: state?.settings?.launcherWidth || 660,
            maxResults: state?.settings?.launcherMaxResults || 7,
            showSubtitle: state?.settings?.launcherShowSubtitle ?? true,
          }}
          onSearch={handleSearchLauncher}
          onExecute={handleExecuteLauncher}
          onExecuteAction={handleExecuteLauncherAction}
          onClose={() => CloseLauncher()}
        />
      ) : windowMode === 'ocr' && ocrResult ? (
        <motion.div
          key="view-ocr"
          className="h-full w-full"
          initial={{ opacity: 0, scale: 0.98 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.14, ease: [0.16, 1, 0.3, 1] }}
        >
          <OcrResultView
            result={ocrResult}
            onCopyText={async (txt) => {
              await CopyTextToClipboard(txt);
              showToast('文字已复制到剪贴板');
            }}
            onCopyImage={async (dataUri) => {
              if (dataUri) {
                await CopyDataURIImage(dataUri);
              } else {
                await CopyOCRImage();
              }
              showToast('图片已复制到剪贴板');
            }}
            onSaveImage={async (dataUri) => {
              const saved = dataUri ? await SaveDataURIImage(dataUri) : await SaveOCRImage();
              if (saved) showToast('图片已保存');
            }}
            onTranslate={async (targetLang) => {
              await TranslateCurrentOCR(targetLang);
            }}
            onMinimize={() => MinimizeWindow()}
            onClose={() => CloseOCRView()}
          />
        </motion.div>
      ) : windowMode === 'popup' && popup ? (
        <motion.div
          key="view-popup"
          className="h-full w-full"
          initial={{ opacity: 0, scale: 0.96 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.16, ease: [0.16, 1, 0.3, 1] }}
        >
          <GlobalPopupView
            payload={popup}
            snoozeMinutes={state?.settings?.snoozeMinutes || 5}
            onStartFocusPill={() => DismissPopup(true)}
            onSkipBlock={async (blockId) => {
              const updated = await SkipCurrentBlock(blockId);
              setState(updated);
              const rt = await GetRuntimeStatus();
              setStatus(rt);
            }}
            onSnooze={() => SnoozePopup(state?.settings?.snoozeMinutes || 5)}
            onRestToday={async () => {
              const updated = await RestToday();
              setState(updated);
              const rt = await GetRuntimeStatus();
              setStatus(rt);
            }}
          />
        </motion.div>
      ) : windowMode === 'pill' ? (
        <motion.div
          key="view-pill"
          className="h-full w-full"
          initial={{ opacity: 0, scale: 0.96 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.15, ease: [0.16, 1, 0.3, 1] }}
        >
          <MiniPillView
            status={status}
            pillState={pillState}
            onHoverChange={(hovered) => SetPillHover(hovered)}
            onOpenPopup={() => TriggerPreviewPopup('')}
            onExpandDashboard={() => SetWindowMode('dashboard')}
            onHideToTray={() => HideToTray()}
          />
        </motion.div>
      ) : !state || !status ? (
        <div className="areo-acrylic-base flex h-full w-full items-center justify-center rounded-[24px] border border-white/[0.11] text-sm text-zinc-400">
          正在加载 Areo DeskTop...
        </div>
      ) : (
        <motion.div
          key="view-dashboard"
          className="h-full w-full"
          initial={{ opacity: 0.6, scale: 0.985 }}
          animate={{ opacity: 1, scale: 1 }}
          transition={{ duration: 0.15, ease: [0.16, 1, 0.3, 1] }}
        >
          <DashboardView
            state={state}
            status={status}
            externalTab={externalTab}
            onConsumeExternalTab={() => setExternalTab(null)}
            onOpenLauncher={() => OpenLauncher()}
            onTriggerScreenshot={() => TriggerScreenshot()}
            onFetchAIModels={() => FetchAllAIModels()}
            onRebuildLauncherIndex={async () => {
              const n = await RebuildLauncherIndex();
              const rt = await GetRuntimeStatus();
              setStatus(rt);
              showToast(`已重新索引 ${n} 个应用与命令`);
            }}
            onRestoreHiddenLauncherItems={async () => {
              const updated = await RestoreHiddenLauncherItems();
              setState(updated);
              showToast('已恢复全部被隐藏的快速启动项');
            }}
            onPreviewPopup={(blockId) => TriggerPreviewPopup(blockId)}
            onRestToday={async () => {
              const updated = await RestToday();
              setState(updated);
              const rt = await GetRuntimeStatus();
              setStatus(rt);
              showToast('已开启今日休息，今天剩余时段不再提醒');
            }}
            onResumeTodayFocus={async () => {
              const updated = await ResumeTodayFocus();
              setState(updated);
              const rt = await GetRuntimeStatus();
              setStatus(rt);
              showToast('已恢复今日专注提醒');
            }}
            onEnterPill={() => SetWindowMode('pill')}
            onHideToTray={() => HideToTray()}
            onMinimize={() => MinimizeWindow()}
            onToggleBlockDone={async (blockId, date) => {
              const updated = await ToggleBlockCompleted(date || status.todayDate, blockId);
              setState(updated);
            }}
            onAddTodo={async (blockId, title) => {
              const updated = await AddTodo(status.todayDate, blockId, title);
              setState(updated);
            }}
            onToggleTodo={async (todoId) => {
              const updated = await ToggleTodo(status.todayDate, todoId);
              setState(updated);
            }}
            onDeleteTodo={async (todoId) => {
              const updated = await DeleteTodo(status.todayDate, todoId);
              setState(updated);
            }}
            onAddReview={async (topic, reason) => {
              const updated = await AddReviewItem(status.todayDate, topic, reason);
              setState(updated);
              showToast('已记入今日复盘结账本');
            }}
            onToggleReview={async (reviewId) => {
              const updated = await ToggleReviewResolved(status.todayDate, reviewId);
              setState(updated);
            }}
            onDeleteReview={async (reviewId) => {
              const updated = await DeleteReviewItem(status.todayDate, reviewId);
              setState(updated);
            }}
            onSaveSettings={handleSaveSettings}
            onSaveBlocks={handleSaveBlocks}
            onResetBlocks={handleResetBlocks}
            onQuit={() => QuitApp()}
          />
        </motion.div>
      )}

      {toast && (
        <div className="animate-popup-spring fixed bottom-5 left-1/2 z-50 -translate-x-1/2 rounded-full border border-white/15 bg-zinc-900/95 px-4 py-2 text-xs font-medium text-white shadow-2xl">
          {toast}
        </div>
      )}
    </div>
  );
}

export default App;
