import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AppWindow,
  ArrowLeft,
  ArrowUp,
  Calculator,
  ChevronRight,
  CircleMinus,
  CornerDownLeft,
  FolderOpen,
  Globe,
  Pin,
  Pipette,
  Scissors,
  Search,
  Shield,
  Terminal,
  X,
} from 'lucide-react';
import { main } from '../../wailsjs/go/models';
import { EventsOn } from '../../wailsjs/runtime/runtime';
import logoMark from '../assets/images/logo-mark.png';
import baiduIcon from '../assets/images/engines/baidu.svg';
import bilibiliIcon from '../assets/images/engines/bilibili.svg';
import bingIcon from '../assets/images/engines/bing.svg';
import githubIcon from '../assets/images/engines/github.svg';
import googleIcon from '../assets/images/engines/google.svg';

export interface LauncherAppearanceConfig {
  hotkeyLabel: string;
  theme: 'heroui-default' | 'obsidian' | 'graphite' | string;
  selectionStyle: 'accent-fill' | 'border' | 'soft' | string;
  radius: 'full' | '2xl' | 'xl' | string;
  width: number;
  maxResults: number;
  showSubtitle: boolean;
}

export const DEFAULT_LAUNCHER_CONFIG: LauncherAppearanceConfig = {
  hotkeyLabel: 'Ctrl+Space',
  theme: 'heroui-default',
  selectionStyle: 'accent-fill',
  radius: 'full',
  width: 660,
  maxResults: 7,
  showSubtitle: true,
};

type ContextActionKey = 'runas' | 'open-folder' | 'hide' | 'toggle-pin';

interface ContextMenuAction {
  key: ContextActionKey;
  title: string;
  subtitle: string;
  aliases: string;
  shortcut: string;
}

interface SavedSearchState {
  query: string;
  results: main.LauncherItem[];
  selectedIdx: number;
}

interface LauncherShowPayload {
  config?: Partial<LauncherAppearanceConfig>;
}

interface LauncherViewProps {
  initialConfig: LauncherAppearanceConfig;
  onSearch: (query: string) => Promise<main.LauncherItem[]>;
  onExecute: (item: main.LauncherItem) => Promise<void>;
  onExecuteAction: (
    actionType: ContextActionKey,
    item: main.LauncherItem,
    currentQuery: string
  ) => Promise<void>;
  onClose: () => void;
}

export function getLauncherStyleClasses(cfg: LauncherAppearanceConfig) {
  const radiusClass =
    cfg.radius === 'xl'
      ? 'rounded-xl'
      : cfg.radius === '2xl'
      ? 'rounded-2xl'
      : 'rounded-full';

  // Pure unmodified HeroUI dark theme surfaces (Vibrant Palette OFF)
  let barBg = 'bg-background border-white/[0.14]';
  let itemBg = 'bg-background border-white/[0.11] hover:bg-surface hover:border-white/[0.18]';

  if (cfg.theme === 'obsidian') {
    barBg = 'bg-[#0b0b0d] border-white/[0.14]';
    itemBg = 'bg-[#0e0e11] border-white/[0.10] hover:bg-[#17171b] hover:border-white/[0.18]';
  } else if (cfg.theme === 'graphite') {
    barBg = 'bg-surface border-white/[0.15]';
    itemBg = 'bg-surface border-white/[0.11] hover:bg-surface-secondary hover:border-white/[0.18]';
  }

  let activeItemClass = 'bg-accent border-accent text-accent-foreground';
  let activeSubClass = 'text-white/80';
  let activeBadgeClass = 'bg-white/20 text-white';
  let activeHintClass = 'bg-white/20 text-white';

  if (cfg.selectionStyle === 'border') {
    activeItemClass =
      cfg.theme === 'obsidian'
        ? 'bg-[#16161a] border-accent text-foreground'
        : 'bg-surface border-accent text-foreground';
    activeSubClass = 'text-muted';
    activeBadgeClass = 'bg-default text-default-foreground';
    activeHintClass = 'bg-accent/20 text-foreground';
  } else if (cfg.selectionStyle === 'soft') {
    activeItemClass = 'bg-surface-secondary border-white/[0.20] text-foreground';
    activeSubClass = 'text-muted';
    activeBadgeClass = 'bg-default text-default-foreground';
    activeHintClass = 'bg-accent text-accent-foreground';
  }

  return {
    radiusClass,
    barBg,
    itemBg,
    activeItemClass,
    activeSubClass,
    activeBadgeClass,
    activeHintClass,
  };
}

function buildContextActions(item: main.LauncherItem, savedQuery: string): ContextMenuAction[] {
  const actLower = (item.action || '').toLowerCase();
  const isFileBacked =
    (item.kind === 'app' || item.kind === 'system' || item.kind === 'folder') &&
    !actLower.startsWith('ms-') &&
    !actLower.startsWith('http');

  const isTransient =
    item.kind === 'calc' ||
    item.kind === 'web' ||
    item.kind === 'colorpreview' ||
    item.kind === 'colorvalue' ||
    !item.id ||
    item.id.startsWith('web:fallback:');

  const actions: ContextMenuAction[] = [];

  if (isFileBacked) {
    actions.push({
      key: 'runas',
      title: '以管理员身份运行',
      subtitle: '通过 UAC 提权启动当前程序',
      aliases: 'admin runas gly guanliyuan 管理员 提权 运行',
      shortcut: 'Alt+1',
    });
    actions.push({
      key: 'open-folder',
      title: '打开文件所在文件夹',
      subtitle: '在资源管理器中定位并选中目标文件',
      aliases: 'folder dir path explorer dakai wenjianjia 文件夹 位置 目录 打开',
      shortcut: 'Alt+2',
    });
  }

  if (!isTransient) {
    actions.push({
      key: 'hide',
      title: '隐藏',
      subtitle: '从快速启动搜索结果中隐藏此项（可在设置中恢复）',
      aliases: 'hide yincang yc pingbi 隐藏 屏蔽 忽略',
      shortcut: `Alt+${actions.length + 1}`,
    });
  }

  if (!isTransient && savedQuery.trim() !== '') {
    actions.push({
      key: 'toggle-pin',
      title: item.pinned ? '取消在当前查询中置顶' : '在当前查询中置顶',
      subtitle: item.pinned
        ? `取消「${savedQuery.trim()}」查询下的置顶固定`
        : `每次输入「${savedQuery.trim()}」时自动排在首位`,
      aliases: 'pin top zhiding zd guding quxiao 置顶 固定 首位 取消',
      shortcut: `Alt+${actions.length + 1}`,
    });
  }

  return actions;
}

function matchesMenuFilter(action: ContextMenuAction, rawFilter: string): boolean {
  const f = rawFilter.trim().toLowerCase();
  if (!f) return true;
  const fNoSpace = f.replace(/\s+/g, '');
  const hay = `${action.title} ${action.subtitle} ${action.aliases}`.toLowerCase();
  if (hay.includes(f) || hay.includes(fNoSpace)) return true;

  // Subsequence fuzzy check for quick pinyin typing
  let fi = 0;
  for (let i = 0; i < hay.length && fi < fNoSpace.length; i++) {
    if (hay[i] === fNoSpace[fi]) fi++;
  }
  return fi === fNoSpace.length;
}

function renderContextActionIcon(key: ContextActionKey, activeSolidAccent: boolean) {
  const cls = activeSolidAccent ? 'text-white' : 'text-foreground';
  switch (key) {
    case 'runas':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <Shield size={19} className={cls} />
        </span>
      );
    case 'open-folder':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <FolderOpen size={19} className={cls} />
        </span>
      );
    case 'hide':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <CircleMinus size={19} className={cls} />
        </span>
      );
    case 'toggle-pin':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <ArrowUp size={19} className={cls} />
        </span>
      );
  }
}

function renderItemIcon(item: main.LauncherItem, activeSolidAccent: boolean) {
  if (item.iconData) {
    return (
      <span className="flex h-8 w-8 shrink-0 items-center justify-center">
        <img src={item.iconData} alt={item.title} className="h-7 w-7 object-contain" />
      </span>
    );
  }
  const fallbackBg = activeSolidAccent ? 'bg-white/20 text-white' : 'bg-default text-foreground';

  switch (item.kind) {
    case 'areo':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <img src={logoMark} alt="Areo" className="h-6 w-6 object-contain" />
        </span>
      );
    case 'screenshot':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <Scissors size={20} className={activeSolidAccent ? 'text-white' : 'text-accent'} />
        </span>
      );
    case 'colorpicker':
      return (
        <span className="flex h-8 w-8 shrink-0 items-center justify-center">
          <Pipette size={21} className={activeSolidAccent ? 'text-white' : 'text-accent'} />
        </span>
      );
    case 'colorpreview':
    case 'colorvalue':
      return (
        <span
          className="relative flex h-8 w-8 shrink-0 items-center justify-center overflow-hidden rounded-full border border-white/25"
          style={{
            backgroundImage:
              'linear-gradient(45deg, rgba(255,255,255,0.16) 25%, transparent 25%, transparent 75%, rgba(255,255,255,0.16) 75%), linear-gradient(45deg, rgba(255,255,255,0.16) 25%, transparent 25%, transparent 75%, rgba(255,255,255,0.16) 75%)',
            backgroundSize: '8px 8px',
            backgroundPosition: '0 0, 4px 4px',
          }}
        >
          <span
            className="h-full w-full"
            style={{ backgroundColor: item.colorHex || '#006FEE' }}
          />
        </span>
      );
    case 'calc':
      return (
        <span
          className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full ${
            activeSolidAccent ? 'bg-white/20 text-white' : 'bg-warning-soft text-warning'
          }`}
        >
          <Calculator size={15} />
        </span>
      );
    case 'web': {
      const badge = (item.badge || '').toLowerCase();
      const act = (item.action || '').toLowerCase();
      let engineSrc: string | null = null;
      let isMonochromeBlue = false;

      if (badge === 'bing' || act.includes('bing.com')) {
        engineSrc = bingIcon;
      } else if (badge === 'google' || act.includes('google.com')) {
        engineSrc = googleIcon;
      } else if (badge === '百度' || act.includes('baidu.com')) {
        engineSrc = baiduIcon;
        isMonochromeBlue = true;
      } else if (badge === 'b站' || act.includes('bilibili.com')) {
        engineSrc = bilibiliIcon;
      } else if (badge === 'github' || act.includes('github.com')) {
        engineSrc = githubIcon;
      }

      if (engineSrc) {
        return (
          <span className="flex h-8 w-8 shrink-0 items-center justify-center">
            <img
              src={engineSrc}
              alt={item.badge || 'Web'}
              className={`h-6 w-6 object-contain ${
                activeSolidAccent && isMonochromeBlue
                  ? 'brightness-0 invert'
                  : activeSolidAccent
                  ? 'drop-shadow-[0_1px_2px_rgba(0,0,0,0.35)]'
                  : ''
              }`}
            />
          </span>
        );
      }
      return (
        <span
          className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full ${
            activeSolidAccent ? 'bg-white/20 text-white' : 'bg-accent-soft text-accent'
          }`}
        >
          <Globe size={15} />
        </span>
      );
    }
    case 'folder':
      return (
        <span
          className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full ${
            activeSolidAccent ? 'bg-white/20 text-white' : 'bg-success-soft text-success'
          }`}
        >
          <FolderOpen size={15} />
        </span>
      );
    case 'system':
      return (
        <span className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full ${fallbackBg}`}>
          <Terminal size={15} />
        </span>
      );
    default:
      return (
        <span className={`flex h-8 w-8 shrink-0 items-center justify-center rounded-full ${fallbackBg}`}>
          <AppWindow size={15} />
        </span>
      );
  }
}

export const LauncherView: React.FC<LauncherViewProps> = ({
  initialConfig,
  onSearch,
  onExecute,
  onExecuteAction,
  onClose,
}) => {
  const [shown, setShown] = useState(false);
  const [config, setConfig] = useState<LauncherAppearanceConfig>({
    ...DEFAULT_LAUNCHER_CONFIG,
    ...initialConfig,
  });
  const [query, setQuery] = useState('');
  const [results, setResults] = useState<main.LauncherItem[]>([]);
  const [selectedIdx, setSelectedIdx] = useState(0);

  // More Menu (right-arrow context actions) state + temporary saved search state + directional cross-slide snapshots
  const [menuTarget, setMenuTarget] = useState<main.LauncherItem | null>(null);
  const [menuSelectedIdx, setMenuSelectedIdx] = useState(0);
  const [transitionDir, setTransitionDir] = useState<'none' | 'to-menu' | 'to-search'>('none');
  const [exitingSearch, setExitingSearch] = useState<{
    items: main.LauncherItem[];
    selectedIdx: number;
  } | null>(null);
  const [exitingMenu, setExitingMenu] = useState<{
    actions: ContextMenuAction[];
    selectedIdx: number;
  } | null>(null);

  const savedSearchRef = useRef<SavedSearchState | null>(null);
  const exitTimerRef = useRef<number | null>(null);
  const inputRef = useRef<HTMLInputElement>(null);
  const reqIdRef = useRef(0);
  const rafRef = useRef<number | null>(null);

  useEffect(() => {
    setConfig((prev) => ({ ...prev, ...initialConfig }));
  }, [initialConfig]);

  const clearTransitionSnapshots = () => {
    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
      exitTimerRef.current = null;
    }
    setExitingSearch(null);
    setExitingMenu(null);
    setTransitionDir('none');
  };

  // Listen to standalone Launcher window lifecycle + live appearance config updates
  useEffect(() => {
    const offConfig = EventsOn('areo:launcher-config', (next: Partial<LauncherAppearanceConfig>) => {
      if (next) {
        setConfig((prev) => ({ ...prev, ...next }));
      }
    });

    const offShow = EventsOn('areo:launcher-show', (payload: LauncherShowPayload) => {
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
      clearTransitionSnapshots();
      savedSearchRef.current = null;
      setMenuTarget(null);
      setMenuSelectedIdx(0);
      setShown(false);
      setQuery('');
      setResults([]);
      setSelectedIdx(0);
      if (payload?.config) {
        setConfig((prev) => ({ ...prev, ...payload.config }));
      }
    });

    const offAnimate = EventsOn('areo:launcher-animate', () => {
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current);
      }
      rafRef.current = requestAnimationFrame(() => {
        rafRef.current = null;
        setShown(true);
        inputRef.current?.focus();
      });
    });

    const offHide = EventsOn('areo:launcher-hide', () => {
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = null;
      }
      clearTransitionSnapshots();
      savedSearchRef.current = null;
      setMenuTarget(null);
      setMenuSelectedIdx(0);
      setShown(false);
      setQuery('');
      setResults([]);
      setSelectedIdx(0);
    });

    return () => {
      offConfig();
      offShow();
      offAnimate();
      offHide();
      if (rafRef.current !== null) {
        cancelAnimationFrame(rafRef.current);
      }
      if (exitTimerRef.current !== null) {
        window.clearTimeout(exitTimerRef.current);
      }
    };
  }, []);

  const allMenuActions = useMemo(() => {
    if (!menuTarget) return [];
    const savedQ = savedSearchRef.current?.query || '';
    return buildContextActions(menuTarget, savedQ);
  }, [menuTarget]);

  const filteredMenuActions = useMemo(() => {
    if (!menuTarget) return [];
    return allMenuActions.filter((a) => matchesMenuFilter(a, query));
  }, [menuTarget, allMenuActions, query]);

  const runSearch = (nextQuery: string, forceRecent = false, preserveSelectedId?: string) => {
    const reqId = ++reqIdRef.current;
    if (!forceRecent && nextQuery.trim() === '') {
      setResults([]);
      setSelectedIdx(0);
      return;
    }
    onSearch(nextQuery)
      .then((items) => {
        if (reqId !== reqIdRef.current) return;
        const list = items || [];
        setResults(list);
        if (preserveSelectedId) {
          const foundIdx = list.findIndex((it) => it.id === preserveSelectedId);
          setSelectedIdx(foundIdx >= 0 ? foundIdx : 0);
        } else {
          setSelectedIdx(0);
        }
      })
      .catch(() => {});
  };

  const enterMoreMenu = (item: main.LauncherItem) => {
    const actions = buildContextActions(item, query);
    if (actions.length === 0) return;

    // Save current search query, result list, and selected index for exact restoration on ArrowLeft
    savedSearchRef.current = {
      query,
      results,
      selectedIdx,
    };

    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
    }
    setExitingMenu(null);
    setExitingSearch({ items: results, selectedIdx });
    setTransitionDir('to-menu');

    setMenuTarget(item);
    setMenuSelectedIdx(0);
    setQuery('');

    exitTimerRef.current = window.setTimeout(() => {
      setExitingSearch(null);
      setTransitionDir('none');
      exitTimerRef.current = null;
    }, 360);

    requestAnimationFrame(() => {
      inputRef.current?.focus();
    });
  };

  const exitMoreMenu = (refreshResults: boolean, preserveId?: string) => {
    const saved = savedSearchRef.current;
    savedSearchRef.current = null;

    if (exitTimerRef.current !== null) {
      window.clearTimeout(exitTimerRef.current);
    }
    setExitingSearch(null);
    setExitingMenu({ actions: filteredMenuActions, selectedIdx: menuSelectedIdx });
    setTransitionDir('to-search');

    setMenuTarget(null);
    setMenuSelectedIdx(0);

    const restoredQuery = saved?.query ?? '';
    const restoredResults = saved?.results ?? [];
    const restoredIdx = saved ? Math.min(saved.selectedIdx, Math.max(0, restoredResults.length - 1)) : 0;

    setQuery(restoredQuery);
    setResults(restoredResults);
    setSelectedIdx(restoredIdx);

    if (refreshResults) {
      runSearch(restoredQuery, restoredQuery.trim() === '' && restoredResults.length > 0, preserveId);
    }

    exitTimerRef.current = window.setTimeout(() => {
      setExitingMenu(null);
      setTransitionDir('none');
      exitTimerRef.current = null;
    }, 360);

    requestAnimationFrame(() => {
      const inp = inputRef.current;
      if (inp) {
        inp.focus();
        const len = restoredQuery.length;
        inp.setSelectionRange(len, len);
      }
    });
  };

  const handleRunContextAction = async (act: ContextMenuAction) => {
    if (!menuTarget) return;
    const savedQuery = savedSearchRef.current?.query || '';
    const targetItem = menuTarget;
    await onExecuteAction(act.key, targetItem, savedQuery);

    if (act.key === 'hide') {
      exitMoreMenu(true);
    } else if (act.key === 'toggle-pin') {
      exitMoreMenu(true, targetItem.id);
    }
  };

  const handleQueryChange = (nextQuery: string) => {
    setQuery(nextQuery);
    setTransitionDir('none');
    if (menuTarget) {
      setMenuSelectedIdx(0);
      return;
    }
    runSearch(nextQuery, false);
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    // Alt+1..4 quick execute inside More Menu
    if (menuTarget && e.altKey && e.key >= '1' && e.key <= '4') {
      const idx = Number(e.key) - 1;
      const act = filteredMenuActions[idx];
      if (act) {
        e.preventDefault();
        void handleRunContextAction(act);
        return;
      }
    }

    if (e.key === 'Escape') {
      e.preventDefault();
      if (menuTarget) {
        exitMoreMenu(false);
      } else {
        onClose();
      }
      return;
    }

    // Right Arrow at rightmost cursor position -> enter More Menu for selected item
    if (e.key === 'ArrowRight' && !menuTarget) {
      const inp = inputRef.current;
      const atEnd =
        !inp || (inp.selectionStart === query.length && inp.selectionEnd === query.length);
      const current = results[selectedIdx];
      if (atEnd && current) {
        const actions = buildContextActions(current, query);
        if (actions.length > 0) {
          e.preventDefault();
          enterMoreMenu(current);
        }
      }
      return;
    }

    // Left Arrow at leftmost cursor position -> return from More Menu & restore search state
    if (e.key === 'ArrowLeft' && menuTarget) {
      const inp = inputRef.current;
      const atStart = !inp || (inp.selectionStart === 0 && inp.selectionEnd === 0);
      if (atStart) {
        e.preventDefault();
        exitMoreMenu(false);
      }
      return;
    }

    if (e.key === 'ArrowDown' || (e.key === 'Tab' && !e.shiftKey)) {
      e.preventDefault();
      if (menuTarget) {
        if (filteredMenuActions.length > 0) {
          setMenuSelectedIdx((i) => (i + 1) % filteredMenuActions.length);
        }
        return;
      }
      if (results.length === 0 && query.trim() === '') {
        runSearch('', true);
        return;
      }
      if (results.length > 0) {
        setSelectedIdx((i) => (i + 1) % results.length);
      }
      return;
    }

    if (e.key === 'ArrowUp' || (e.key === 'Tab' && e.shiftKey)) {
      e.preventDefault();
      if (menuTarget) {
        if (filteredMenuActions.length > 0) {
          setMenuSelectedIdx(
            (i) => (i - 1 + filteredMenuActions.length) % filteredMenuActions.length
          );
        }
        return;
      }
      if (results.length > 0) {
        setSelectedIdx((i) => (i - 1 + results.length) % results.length);
      }
      return;
    }

    if (e.key === 'Enter') {
      e.preventDefault();
      if (menuTarget) {
        const act = filteredMenuActions[menuSelectedIdx];
        if (act) {
          void handleRunContextAction(act);
        }
        return;
      }
      const target = results[selectedIdx];
      if (target) {
        void onExecute(target);
      }
    }
  };

  const styles = getLauncherStyleClasses(config);
  const hasListVisible = menuTarget !== null || results.length > 0;
  const isSolidAccent = config.selectionStyle === 'accent-fill';

  // Appears upper-center (56px inside the centered 640px canvas),
  // then smoothly nudges slightly upward by 16px (to 40px) once search results or More Menu appear.
  // Never reverts transform to 'none' so Chromium WebView2 never tears down the GPU layer (zero flash).
  const baseY = 56;
  const expandedY = 40;
  const targetY = shown ? (hasListVisible ? expandedY : baseY) : baseY - 6;
  const targetScale = shown ? 1 : 0.97;
  const boxWidth = Math.min(740, Math.max(540, config.width || 660));

  const renderSearchRows = (
    items: main.LauncherItem[],
    activeIdx: number,
    interactive: boolean,
    itemAnim: 'none' | 'enter-left' | 'exit-left'
  ) => (
    <div className="flex w-full flex-col gap-1.5">
      {items.map((item, idx) => {
        const active = idx === activeIdx;
        const solidActive = active && isSolidAccent;
        const hasMore = interactive && buildContextActions(item, query).length > 0;
        const animClass =
          itemAnim === 'enter-left'
            ? 'launcher-item-enter-left'
            : itemAnim === 'exit-left'
            ? 'launcher-item-exit-left'
            : '';
        const animStyle =
          itemAnim === 'enter-left'
            ? { animationDelay: `${26 + idx * 24}ms` }
            : itemAnim === 'exit-left'
            ? { animationDelay: `${idx * 20}ms` }
            : undefined;

        const isColorPreview = item.kind === 'colorpreview' && Boolean(item.colorHex);
        const isCopyAction =
          item.kind === 'calc' || item.kind === 'colorpreview' || item.kind === 'colorvalue';

        return (
          <button
            key={item.id}
            type="button"
            style={animStyle}
            onMouseEnter={interactive ? () => setSelectedIdx(idx) : undefined}
            onClick={interactive ? () => onExecute(item) : undefined}
            className={`flex w-full cursor-pointer items-center justify-between gap-3 border px-3.5 text-left transition-colors duration-75 ${
              isColorPreview ? 'h-[62px]' : 'h-[48px]'
            } ${styles.radiusClass} ${animClass} ${
              active ? styles.activeItemClass : styles.itemBg
            }`}
          >
            <div className="flex min-w-0 flex-1 items-center gap-3">
              {isColorPreview ? (
                <span
                  className="relative flex h-10 w-10 shrink-0 overflow-hidden rounded-full border border-white/30"
                  style={{
                    backgroundImage:
                      'linear-gradient(45deg, rgba(255,255,255,0.18) 25%, transparent 25%, transparent 75%, rgba(255,255,255,0.18) 75%), linear-gradient(45deg, rgba(255,255,255,0.18) 25%, transparent 25%, transparent 75%, rgba(255,255,255,0.18) 75%)',
                    backgroundSize: '8px 8px',
                    backgroundPosition: '0 0, 4px 4px',
                  }}
                >
                  <span className="h-full w-full" style={{ backgroundColor: item.colorHex }} />
                </span>
              ) : (
                renderItemIcon(item, solidActive)
              )}

              <div className="flex min-w-0 flex-col">
                <div className="flex items-center gap-1.5">
                  <span
                    className={`truncate font-semibold leading-tight ${
                      isColorPreview ? 'font-mono text-[15px]' : 'text-[13.5px]'
                    } ${solidActive ? 'text-white' : 'text-foreground'}`}
                  >
                    {item.title}
                  </span>
                  {item.pinned && (
                    <Pin
                      size={11}
                      className={`shrink-0 ${solidActive ? 'text-white/90' : 'text-accent'}`}
                    />
                  )}
                </div>
                {config.showSubtitle && (
                  <span
                    className={`truncate text-[11px] ${
                      active ? styles.activeSubClass : 'text-muted'
                    }`}
                  >
                    {item.subtitle}
                  </span>
                )}
              </div>
            </div>

            <div className="flex shrink-0 items-center gap-1.5 pr-1">
              {isColorPreview && (
                <span
                  className="h-6 w-16 shrink-0 rounded-full border border-white/25"
                  style={{ backgroundColor: item.colorHex }}
                  title={item.colorHex}
                />
              )}
              {item.badge && (
                <span
                  className={`inline-flex h-5 items-center rounded-full px-2 text-[10.5px] font-medium ${
                    active ? styles.activeBadgeClass : 'bg-default text-muted'
                  }`}
                >
                  {item.badge}
                </span>
              )}
              {active && (
                <span
                  className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${styles.activeHintClass}`}
                >
                  <CornerDownLeft size={11} />
                  <span>{isCopyAction ? '复制' : '打开'}</span>
                </span>
              )}
              {active && hasMore && (
                <span
                  onClick={(e) => {
                    e.stopPropagation();
                    enterMoreMenu(item);
                  }}
                  title="按 → 进入更多操作菜单"
                  className={`inline-flex h-5 w-5 items-center justify-center rounded-full transition-opacity hover:opacity-100 ${styles.activeBadgeClass} opacity-80`}
                >
                  <ChevronRight size={12} />
                </span>
              )}
            </div>
          </button>
        );
      })}
    </div>
  );

  const renderMenuRows = (
    actions: ContextMenuAction[],
    activeIdx: number,
    interactive: boolean,
    itemAnim: 'none' | 'enter-right' | 'exit-right'
  ) => (
    <div className="flex w-full flex-col gap-1.5">
      {actions.length === 0 ? (
        <div
          className={`flex h-[48px] w-full items-center justify-center border px-4 text-xs text-muted ${styles.radiusClass} ${styles.itemBg}`}
        >
          未匹配到更多菜单操作（按 ← 返回搜索）
        </div>
      ) : (
        actions.map((act, idx) => {
          const active = idx === activeIdx;
          const solidActive = active && isSolidAccent;
          const animClass =
            itemAnim === 'enter-right'
              ? 'launcher-item-enter-right'
              : itemAnim === 'exit-right'
              ? 'launcher-item-exit-right'
              : '';
          const animStyle =
            itemAnim === 'enter-right'
              ? { animationDelay: `${28 + idx * 28}ms` }
              : itemAnim === 'exit-right'
              ? { animationDelay: `${idx * 22}ms` }
              : undefined;

          return (
            <button
              key={act.key}
              type="button"
              style={animStyle}
              onMouseEnter={interactive ? () => setMenuSelectedIdx(idx) : undefined}
              onClick={interactive ? () => void handleRunContextAction(act) : undefined}
              className={`flex h-[48px] w-full cursor-pointer items-center justify-between gap-3 border px-3.5 text-left transition-colors duration-75 ${styles.radiusClass} ${animClass} ${
                active ? styles.activeItemClass : styles.itemBg
              }`}
            >
              <div className="flex min-w-0 flex-1 items-center gap-3">
                {renderContextActionIcon(act.key, solidActive)}

                <div className="flex min-w-0 flex-col">
                  <span
                    className={`truncate text-[13.5px] font-semibold leading-tight ${
                      solidActive ? 'text-white' : 'text-foreground'
                    }`}
                  >
                    {act.title}
                  </span>
                  {config.showSubtitle && (
                    <span
                      className={`truncate text-[11px] ${
                        active ? styles.activeSubClass : 'text-muted'
                      }`}
                    >
                      {act.subtitle}
                    </span>
                  )}
                </div>
              </div>

              <div className="flex shrink-0 items-center gap-1.5 pr-1">
                <span
                  className={`inline-flex h-5 items-center rounded-full px-2 text-[10.5px] font-medium ${
                    active ? styles.activeBadgeClass : 'bg-default text-muted'
                  }`}
                >
                  {act.shortcut}
                </span>
                {active && (
                  <span
                    className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[10.5px] font-semibold ${styles.activeHintClass}`}
                  >
                    <CornerDownLeft size={11} />
                    <span>执行</span>
                  </span>
                )}
              </div>
            </button>
          );
        })
      )}
    </div>
  );

  return (
    <div
      className="flex h-full w-full flex-col items-center bg-transparent px-10 pt-8 pb-8 text-foreground"
      onClick={onClose}
      onKeyDown={handleKeyDown}
    >
      <div
        onClick={(e) => e.stopPropagation()}
        className="flex flex-col"
        style={{
          width: `${boxWidth}px`,
          maxWidth: '100%',
          willChange: 'transform, opacity',
          backfaceVisibility: 'hidden',
          transform: `translate3d(0, ${targetY}px, 0) scale(${targetScale})`,
          opacity: shown ? 1 : 0,
          transition: shown
            ? 'opacity 155ms cubic-bezier(0.16, 1, 0.3, 1), transform 230ms cubic-bezier(0.16, 1, 0.3, 1)'
            : 'none',
        }}
      >
        {/* Top Search Capsule (HeroUI unmodified dark default + crisp subtle edge ring) */}
        <div
          className={`flex h-[56px] w-full items-center gap-2.5 border px-5 shadow-[0_10px_28px_rgba(0,0,0,0.45)] ${styles.radiusClass} ${styles.barBg}`}
        >
          {menuTarget ? (
            <button
              type="button"
              onClick={() => exitMoreMenu(false)}
              title="按 ← 返回快速启动"
              className="flex shrink-0 cursor-pointer items-center gap-1.5 rounded-full border border-white/[0.14] bg-surface px-2.5 py-1 text-xs font-medium text-foreground transition-colors hover:bg-surface-secondary"
            >
              <ArrowLeft size={13} className="text-muted" />
              <span className="max-w-[140px] truncate">{menuTarget.title}</span>
            </button>
          ) : (
            <Search size={18} className="shrink-0 text-muted" />
          )}

          <input
            ref={inputRef}
            type="text"
            value={query}
            onChange={(e) => handleQueryChange(e.target.value)}
            placeholder={
              menuTarget
                ? '在更多菜单中搜索操作...（光标在最左按 ← 返回）'
                : '搜索应用、输入 截图 / color 取色、算式计算、或 s / b / g 搜网页...'
            }
            className="h-full w-full flex-1 bg-transparent text-[15.5px] font-medium text-foreground placeholder:text-muted focus:outline-none"
            autoFocus
          />

          {query ? (
            <button
              type="button"
              onClick={() => {
                handleQueryChange('');
                inputRef.current?.focus();
              }}
              className="flex h-6 w-6 shrink-0 cursor-pointer items-center justify-center rounded-full bg-default text-muted transition-colors hover:text-foreground"
              aria-label="清空"
            >
              <X size={13} />
            </button>
          ) : menuTarget ? (
            <button
              type="button"
              onClick={() => exitMoreMenu(false)}
              className="inline-flex h-6 shrink-0 cursor-pointer items-center gap-1 rounded-full border border-white/[0.12] bg-surface px-2.5 text-[11px] font-medium text-muted transition-colors hover:bg-surface-secondary hover:text-foreground"
            >
              <ArrowLeft size={11.5} className="shrink-0" />
              <span>返回</span>
            </button>
          ) : (
            <span className="shrink-0 rounded-full border border-white/[0.12] bg-surface px-2.5 py-0.5 text-[11px] font-medium text-muted">
              {config.hotkeyLabel || 'Ctrl+Space'}
            </span>
          )}
        </div>

        {/* Cross-Sliding Capsule List Stage (Per-item staggered GPU slide/fade, zero layout jump) */}
        {(hasListVisible || exitingSearch || exitingMenu) && (
          <div className="relative mt-2.5 w-full">
            {/* Exiting staggered items (overlays cleanly during fade/slide out) */}
            {exitingSearch && (
              <div className="pointer-events-none absolute inset-x-0 top-0">
                {renderSearchRows(exitingSearch.items, exitingSearch.selectedIdx, false, 'exit-left')}
              </div>
            )}
            {exitingMenu && (
              <div className="pointer-events-none absolute inset-x-0 top-0">
                {renderMenuRows(exitingMenu.actions, exitingMenu.selectedIdx, false, 'exit-right')}
              </div>
            )}

            {/* Active staggered items */}
            {menuTarget ? (
              <div key={`menu-${menuTarget.id}`}>
                {renderMenuRows(
                  filteredMenuActions,
                  menuSelectedIdx,
                  true,
                  transitionDir === 'to-menu' ? 'enter-right' : 'none'
                )}
              </div>
            ) : results.length > 0 ? (
              <div key={transitionDir === 'to-search' ? 'search-returned' : 'search-live'}>
                {renderSearchRows(
                  results,
                  selectedIdx,
                  true,
                  transitionDir === 'to-search' ? 'enter-left' : 'none'
                )}
              </div>
            ) : null}
          </div>
        )}
      </div>
    </div>
  );
};
