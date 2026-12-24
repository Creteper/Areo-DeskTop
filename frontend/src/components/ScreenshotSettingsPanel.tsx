import React, { useEffect, useMemo, useState } from 'react';
import {
  Button,
  Card,
  Chip,
  Kbd,
  ListBox,
  Select,
  Separator,
  Switch,
} from '@heroui/react';
import { Languages, RefreshCw, Scissors } from 'lucide-react';
import { main } from '../../wailsjs/go/models';

interface ScreenshotSettingsPanelProps {
  settings: main.AppSettings;
  hotkeyRegistered: boolean;
  onUpdateSetting: (patch: Partial<main.AppSettings>) => Promise<void>;
  onOpenHotkeyModal: () => void;
  onTriggerScreenshot: () => void;
  onFetchModels: () => Promise<main.AIModelOption[]>;
  onGoAIProviders: () => void;
}

const TARGET_LANGUAGES = ['简体中文', 'English', '日本語', '한국어', 'Français', 'Deutsch'] as const;

function parseKeys(spec: string): string[] {
  return (spec || '')
    .split('+')
    .map((s) => s.trim())
    .filter(Boolean);
}

export const ScreenshotSettingsPanel: React.FC<ScreenshotSettingsPanelProps> = ({
  settings,
  hotkeyRegistered,
  onUpdateSetting,
  onOpenHotkeyModal,
  onTriggerScreenshot,
  onFetchModels,
  onGoAIProviders,
}) => {
  const [models, setModels] = useState<main.AIModelOption[]>([]);
  const [loadingModels, setLoadingModels] = useState(false);

  const loadModels = async () => {
    setLoadingModels(true);
    try {
      const list = await onFetchModels();
      setModels(list || []);
    } finally {
      setLoadingModels(false);
    }
  };

  useEffect(() => {
    void loadModels();
  }, [settings.aiProviders]);

  const currentModelKey =
    settings.translateProviderId && settings.translateModel
      ? `${settings.translateProviderId}::${settings.translateModel}`
      : '';

  const disabledKeys = useMemo(() => {
    return models
      .filter((m) => m.disabled)
      .map((m) => `${m.providerId}::${m.modelId || '__disabled__'}`);
  }, [models]);

  return (
    <div className="flex flex-col gap-3.5">
      {/* Screenshot Hotkey Card */}
      <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
        <Card.Header className="flex flex-row items-center justify-between gap-3 p-5 pb-3">
          <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
            <Scissors size={16} className="text-accent" />
            <span>屏幕截图</span>
          </Card.Title>
          <div className="flex items-center gap-2">
            <Chip
              size="sm"
              variant="soft"
              color={
                !settings.screenshotEnabled
                  ? 'default'
                  : hotkeyRegistered
                  ? 'success'
                  : 'warning'
              }
              className="h-6 text-[11px]"
            >
              {!settings.screenshotEnabled
                ? '已关闭'
                : hotkeyRegistered
                ? '快捷键已就绪'
                : '快捷键被占用'}
            </Chip>
            <Button size="sm" variant="primary" onPress={onTriggerScreenshot}>
              <Scissors size={13} />
              <span>立即截图</span>
            </Button>
          </div>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4 p-5 pt-2">
          <div className="flex items-center justify-between gap-4 rounded-xl border border-border bg-surface-secondary px-4 py-3.5">
            <div className="flex items-center gap-3">
              <span className="text-sm font-medium text-foreground">全局截图快捷键</span>
            </div>

            <div className="flex items-center gap-3">
              <Switch
                isSelected={settings.screenshotEnabled}
                onChange={(checked) => onUpdateSetting({ screenshotEnabled: checked })}
                aria-label="启用全局截图快捷键"
              >
                <Switch.Content>
                  <Switch.Control>
                    <Switch.Thumb />
                  </Switch.Control>
                </Switch.Content>
              </Switch>

              <button
                type="button"
                onClick={onOpenHotkeyModal}
                className="flex shrink-0 cursor-pointer items-center gap-1.5 rounded-xl border border-border bg-background/80 px-2.5 py-1.5 transition-colors hover:border-white/25"
              >
                {settings.screenshotEnabled ? (
                  parseKeys(settings.screenshotHotkey || 'Ctrl+Shift+A').map((k) => (
                    <Kbd
                      key={k}
                      className="min-w-[36px] justify-center rounded-md bg-accent/85 px-2.5 py-1 text-xs font-semibold text-white"
                    >
                      <Kbd.Content>{k}</Kbd.Content>
                    </Kbd>
                  ))
                ) : (
                  <span className="px-2 py-0.5 text-xs text-muted">未设置</span>
                )}
              </button>
            </div>
          </div>
        </Card.Content>
      </Card>

      {/* AI Real-Time Translation Card */}
      <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
        <Card.Header className="flex flex-row items-center justify-between gap-3 p-5 pb-3">
          <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
            <Languages size={16} className="text-emerald-400" />
            <span>截图实时翻译</span>
          </Card.Title>
          <div className="flex items-center gap-2">
            <Button size="sm" variant="ghost" onPress={onGoAIProviders}>
              <span>配置提供商</span>
            </Button>
            <Button
              size="sm"
              variant="secondary"
              isDisabled={loadingModels}
              onPress={loadModels}
            >
              <RefreshCw size={13} className={loadingModels ? 'animate-spin' : ''} />
              <span>刷新模型</span>
            </Button>
          </div>
        </Card.Header>

        <Card.Content className="flex flex-col gap-4 p-5 pt-2">
          {/* Translation Model Select (All Providers; Unconfigured Non-Custom Providers Disabled) */}
          <div className="flex items-center justify-between gap-4">
            <span className="text-sm font-medium text-foreground">翻译模型</span>
            <Select
              aria-label="翻译模型"
              className="w-[300px] shrink-0"
              placeholder={loadingModels ? '加载模型中...' : '选择翻译模型'}
              value={currentModelKey || null}
              disabledKeys={disabledKeys}
              onChange={(val) => {
                if (!val) return;
                const str = String(val);
                const sep = str.indexOf('::');
                if (sep <= 0) return;
                const providerId = str.slice(0, sep);
                const modelId = str.slice(sep + 2);
                void onUpdateSetting({
                  translateProviderId: providerId,
                  translateModel: modelId,
                });
              }}
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox className="max-h-[300px] overflow-y-auto">
                  {models.map((m) => {
                    const key = `${m.providerId}::${m.modelId || '__disabled__'}`;
                    const label = m.modelId
                      ? `${m.providerName} / ${m.modelId}`
                      : `${m.providerName}（${m.reason || '未配置 Key'}）`;
                    return (
                      <ListBox.Item
                        key={key}
                        id={key}
                        textValue={label}
                        isDisabled={m.disabled}
                      >
                        <div className="flex w-full items-center justify-between gap-2">
                          {m.modelId ? (
                            <span className="truncate text-xs">
                              <span className="text-muted">{m.providerName}</span>
                              <span className="mx-1 text-zinc-600">/</span>
                              <span className={m.disabled ? 'text-zinc-500' : 'text-foreground'}>
                                {m.modelId}
                              </span>
                            </span>
                          ) : (
                            <span className="truncate text-xs text-zinc-500">{m.providerName}</span>
                          )}
                          {m.disabled && (
                            <span className="shrink-0 text-[10px] text-zinc-500">
                              {m.reason || '未配置 Key'}
                            </span>
                          )}
                        </div>
                        <ListBox.ItemIndicator />
                      </ListBox.Item>
                    );
                  })}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>

          <Separator />

          {/* Target Language Select */}
          <div className="flex items-center justify-between gap-4">
            <span className="text-sm font-medium text-foreground">目标语言</span>
            <Select
              aria-label="目标语言"
              className="w-[180px] shrink-0"
              value={settings.translateTargetLang || '简体中文'}
              onChange={(val) => {
                if (!val) return;
                void onUpdateSetting({ translateTargetLang: String(val) });
              }}
            >
              <Select.Trigger>
                <Select.Value />
                <Select.Indicator />
              </Select.Trigger>
              <Select.Popover>
                <ListBox>
                  {TARGET_LANGUAGES.map((lang) => (
                    <ListBox.Item key={lang} id={lang} textValue={lang}>
                      {lang}
                      <ListBox.ItemIndicator />
                    </ListBox.Item>
                  ))}
                </ListBox>
              </Select.Popover>
            </Select>
          </div>
        </Card.Content>
      </Card>
    </div>
  );
};
