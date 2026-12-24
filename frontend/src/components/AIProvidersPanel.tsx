import React, { useEffect, useState } from 'react';
import {
  Button,
  Card,
  Chip,
  Input,
  ListBox,
  Modal,
  Select,
  Separator,
} from '@heroui/react';
import {
  Bot,
  Check,
  ExternalLink,
  Eye,
  EyeOff,
  Loader2,
  LogIn,
  LogOut,
  Plus,
  RefreshCw,
  Server,
  ShieldCheck,
  Trash2,
} from 'lucide-react';
import {
  CancelDeepSeekLogin,
  LogoutDeepSeek,
  StartDeepSeekLogin,
} from '../../wailsjs/go/main/App';
import { main } from '../../wailsjs/go/models';
import { BrowserOpenURL, EventsOn } from '../../wailsjs/runtime/runtime';

interface AIProvidersPanelProps {
  providers: main.AIProvider[];
  onSaveProviders: (next: main.AIProvider[]) => Promise<void>;
  onFetchModels: () => Promise<main.AIModelOption[]>;
}

export const AIProvidersPanel: React.FC<AIProvidersPanelProps> = ({
  providers,
  onSaveProviders,
  onFetchModels,
}) => {
  const [selectedId, setSelectedId] = useState<string>(providers[0]?.id || 'openai');
  const [draftBaseUrl, setDraftBaseUrl] = useState('');
  const [draftApiKey, setDraftApiKey] = useState('');
  const [draftName, setDraftName] = useState('');
  const [draftProtocol, setDraftProtocol] = useState<'openai' | 'anthropic'>('openai');
  const [showKey, setShowKey] = useState(false);
  const [saving, setSaving] = useState(false);
  const [testing, setTesting] = useState(false);
  const [fetchedCount, setFetchedCount] = useState<number | null>(null);
  const [dsLoginStatus, setDsLoginStatus] = useState<
    'idle' | 'waiting' | 'exchanging' | 'error'
  >('idle');
  const [dsLoginMsg, setDsLoginMsg] = useState('');

  useEffect(() => {
    const off = EventsOn(
      'areo:deepseek-auth',
      (ev: { status?: string; message?: string }) => {
        if (!ev?.status) return;
        if (ev.status === 'waiting') {
          setDsLoginStatus('waiting');
          setDsLoginMsg(ev.message || '');
        } else if (ev.status === 'exchanging') {
          setDsLoginStatus('exchanging');
          setDsLoginMsg('');
        } else if (ev.status === 'success' || ev.status === 'cancelled') {
          setDsLoginStatus('idle');
          setDsLoginMsg('');
        } else if (ev.status === 'error') {
          setDsLoginStatus('error');
          setDsLoginMsg(ev.message || '登录失败');
        }
      }
    );
    return () => off();
  }, []);

  // Add Custom Provider Modal state
  const [showAddModal, setShowAddModal] = useState(false);
  const [customName, setCustomName] = useState('');
  const [customProtocol, setCustomProtocol] = useState<'openai' | 'anthropic'>('openai');
  const [customBaseUrl, setCustomBaseUrl] = useState('');
  const [customApiKey, setCustomApiKey] = useState('');

  const selectedProvider =
    providers.find((p) => p.id === selectedId) || providers[0] || null;

  // Automatically load the selected provider's saved BaseURL & API Key
  useEffect(() => {
    if (!selectedProvider) return;
    setDraftBaseUrl(selectedProvider.baseUrl || '');
    setDraftApiKey(selectedProvider.apiKey || '');
    setDraftName(selectedProvider.name || '');
    setDraftProtocol(selectedProvider.protocol === 'anthropic' ? 'anthropic' : 'openai');
    setShowKey(false);
    setFetchedCount(null);
  }, [selectedProvider?.id, selectedProvider?.apiKey, selectedProvider?.baseUrl]);

  const handleSaveCurrent = async () => {
    if (!selectedProvider) return;
    setSaving(true);
    try {
      const next = providers.map((p) => {
        if (p.id !== selectedProvider.id) return p;
        return main.AIProvider.createFrom({
          ...p,
          name: p.isCustom ? draftName.trim() || p.name : p.name,
          protocol: p.isCustom ? draftProtocol : p.protocol,
          baseUrl: draftBaseUrl.trim(),
          apiKey: draftApiKey.trim(),
        });
      });
      await onSaveProviders(next);
    } finally {
      setSaving(false);
    }
  };

  const handleTestFetch = async () => {
    if (!selectedProvider) return;
    await handleSaveCurrent();
    setTesting(true);
    try {
      const all = await onFetchModels();
      const mine = all.filter((m) => m.providerId === selectedProvider.id && !m.disabled);
      setFetchedCount(mine.length);
    } finally {
      setTesting(false);
    }
  };

  const handleCreateCustom = async () => {
    const name = customName.trim();
    const baseUrl = customBaseUrl.trim();
    if (!name || !baseUrl) return;
    const newId = `custom-${Date.now()}`;
    const created = main.AIProvider.createFrom({
      id: newId,
      name,
      protocol: customProtocol,
      baseUrl,
      apiKey: customApiKey.trim(),
      isCustom: true,
      requiresKey: false,
    });
    const next = [...providers, created];
    await onSaveProviders(next);
    setSelectedId(newId);
    setShowAddModal(false);
    setCustomName('');
    setCustomProtocol('openai');
    setCustomBaseUrl('');
    setCustomApiKey('');
  };

  const handleDeleteCustom = async (id: string) => {
    const next = providers.filter((p) => p.id !== id);
    await onSaveProviders(next);
    if (selectedId === id) {
      setSelectedId(next[0]?.id || 'openai');
    }
  };

  const isProviderReady = (p: main.AIProvider) => {
    if (p.isCustom) return Boolean(p.baseUrl?.trim());
    if (!p.requiresKey) return Boolean(p.baseUrl?.trim());
    if (p.id === 'deepseek' && p.accountLoggedIn) return true;
    return Boolean(p.apiKey?.trim());
  };

  return (
    <>
      <Card className="rounded-xl border border-border bg-surface p-0 shadow-none">
        <Card.Header className="flex flex-row items-center justify-between gap-3 p-5 pb-3">
          <Card.Title className="flex items-center gap-2 text-base font-semibold text-foreground">
            <Bot size={16} className="text-accent" />
            <span>AI 提供商</span>
          </Card.Title>
          <Button
            size="sm"
            variant="primary"
            onPress={() => {
              setCustomName('');
              setCustomProtocol('openai');
              setCustomBaseUrl('');
              setCustomApiKey('');
              setShowAddModal(true);
            }}
          >
            <Plus size={14} />
            <span>自定义提供商</span>
          </Button>
        </Card.Header>

        <Card.Content className="grid grid-cols-[220px_1fr] gap-4 p-5 pt-2">
          {/* Left Provider List */}
          <div className="flex flex-col gap-1.5 border-r border-border pr-3">
            {providers.map((p) => {
              const active = selectedProvider?.id === p.id;
              const ready = isProviderReady(p);
              return (
                <button
                  key={p.id}
                  type="button"
                  onClick={() => setSelectedId(p.id)}
                  className={`flex w-full cursor-pointer items-center justify-between gap-2 rounded-lg border px-3 py-2.5 text-left transition-colors ${
                    active
                      ? 'border-accent/50 bg-accent/15 text-foreground'
                      : 'border-transparent bg-surface-secondary/60 text-muted hover:border-white/10 hover:text-foreground'
                  }`}
                >
                  <div className="flex min-w-0 items-center gap-2">
                    <Server size={14} className={active ? 'text-accent' : 'text-muted'} />
                    <span className="truncate text-xs font-medium">{p.name}</span>
                  </div>
                  <Chip
                    size="sm"
                    variant="soft"
                    color={ready ? 'success' : 'default'}
                    className="h-5 shrink-0 px-1.5 text-[10px]"
                  >
                    {p.isCustom
                      ? '自定义'
                      : !p.requiresKey
                      ? '本地'
                      : p.id === 'deepseek' && p.accountLoggedIn
                      ? '已登录'
                      : ready
                      ? '已配置'
                      : '未配置'}
                  </Chip>
                </button>
              );
            })}
          </div>

          {/* Right Selected Provider Editor */}
          {selectedProvider && (
            <div className="flex flex-col gap-4 pl-1">
              <div className="flex items-center justify-between gap-2">
                <div className="flex items-center gap-2">
                  <span className="text-sm font-semibold text-foreground">
                    {selectedProvider.name}
                  </span>
                  <Chip size="sm" variant="soft" color="default" className="h-5 text-[10.5px]">
                    {selectedProvider.protocol.toUpperCase()}
                  </Chip>
                  {fetchedCount !== null && (
                    <Chip size="sm" variant="soft" color="success" className="h-5 text-[10.5px]">
                      可用模型 {fetchedCount} 个
                    </Chip>
                  )}
                </div>

                {selectedProvider.isCustom && (
                  <Button
                    size="sm"
                    variant="danger-soft"
                    onPress={() => handleDeleteCustom(selectedProvider.id)}
                  >
                    <Trash2 size={13} />
                    <span>删除</span>
                  </Button>
                )}
              </div>

              {selectedProvider.isCustom && (
                <div className="grid grid-cols-2 gap-3">
                  <div className="flex flex-col gap-1.5">
                    <span className="text-xs text-muted">名称</span>
                    <Input
                      fullWidth
                      value={draftName}
                      onChange={(e) => setDraftName(e.target.value)}
                      placeholder="例如：OneAPI / OpenRouter"
                    />
                  </div>
                  <div className="flex flex-col gap-1.5">
                    <span className="text-xs text-muted">协议类型</span>
                    <Select
                      aria-label="协议类型"
                      value={draftProtocol}
                      onChange={(v) => {
                        if (v === 'openai' || v === 'anthropic') setDraftProtocol(v);
                      }}
                    >
                      <Select.Trigger>
                        <Select.Value />
                        <Select.Indicator />
                      </Select.Trigger>
                      <Select.Popover>
                        <ListBox>
                          <ListBox.Item id="openai" textValue="OpenAI 协议">
                            OpenAI 协议
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                          <ListBox.Item id="anthropic" textValue="Anthropic 协议">
                            Anthropic 协议
                            <ListBox.ItemIndicator />
                          </ListBox.Item>
                        </ListBox>
                      </Select.Popover>
                    </Select>
                  </div>
                </div>
              )}

              {/* Official DeepSeek Harness PKCE Browser Sign-In Row */}
              {selectedProvider.id === 'deepseek' && (
                <div className="flex flex-col gap-2 rounded-xl border border-border bg-surface-secondary px-4 py-3">
                  <div className="flex items-center justify-between gap-3">
                    <div className="flex items-center gap-2.5">
                      <ShieldCheck
                        size={16}
                        className={
                          selectedProvider.accountLoggedIn ? 'text-emerald-400' : 'text-accent'
                        }
                      />
                      <span className="text-sm font-medium text-foreground">
                        {selectedProvider.accountLoggedIn
                          ? selectedProvider.accountLabel || 'DeepSeek 账号'
                          : 'DeepSeek 账号登录'}
                      </span>
                      {selectedProvider.accountLoggedIn && (
                        <Chip size="sm" variant="soft" color="success" className="h-5 text-[10.5px]">
                          已登录
                        </Chip>
                      )}
                    </div>

                    <div className="flex items-center gap-2">
                      {selectedProvider.accountLoggedIn ? (
                        <Button
                          size="sm"
                          variant="danger-soft"
                          onPress={async () => {
                            await LogoutDeepSeek();
                          }}
                        >
                          <LogOut size={13} />
                          <span>退出登录</span>
                        </Button>
                      ) : dsLoginStatus === 'waiting' || dsLoginStatus === 'exchanging' ? (
                        <>
                          <Button size="sm" variant="secondary" isDisabled>
                            <Loader2 size={13} className="animate-spin" />
                            <span>
                              {dsLoginStatus === 'exchanging' ? '验证中...' : '等待授权...'}
                            </span>
                          </Button>
                          <Button
                            size="sm"
                            variant="ghost"
                            onPress={() => {
                              void CancelDeepSeekLogin();
                              setDsLoginStatus('idle');
                            }}
                          >
                            取消
                          </Button>
                        </>
                      ) : (
                        <Button
                          size="sm"
                          variant="primary"
                          onPress={async () => {
                            setDsLoginMsg('');
                            setDsLoginStatus('waiting');
                            try {
                              await StartDeepSeekLogin();
                            } catch (err) {
                              setDsLoginStatus('error');
                              setDsLoginMsg(String(err));
                            }
                          }}
                        >
                          <LogIn size={13} />
                          <span>登录 DeepSeek</span>
                        </Button>
                      )}
                    </div>
                  </div>
                  {dsLoginStatus === 'error' && dsLoginMsg && (
                    <div className="text-xs text-danger">{dsLoginMsg}</div>
                  )}
                </div>
              )}

              <div className="flex flex-col gap-1.5">
                <span className="text-xs text-muted">Base URL</span>
                <Input
                  fullWidth
                  value={draftBaseUrl}
                  onChange={(e) => setDraftBaseUrl(e.target.value)}
                  placeholder="https://api.openai.com/v1"
                  className="font-mono text-xs"
                />
              </div>

              <div className="flex flex-col gap-1.5">
                <span className="text-xs text-muted">
                  API Key {!selectedProvider.requiresKey || selectedProvider.isCustom ? '（可为空）' : ''}
                </span>
                <div className="flex items-center gap-2">
                  <Input
                    fullWidth
                    type={showKey ? 'text' : 'password'}
                    value={draftApiKey}
                    onChange={(e) => setDraftApiKey(e.target.value)}
                    placeholder={
                      selectedProvider.requiresKey && !selectedProvider.isCustom
                        ? 'sk-...'
                        : '可选'
                    }
                    className="font-mono text-xs"
                  />
                  <Button
                    isIconOnly
                    size="sm"
                    variant="secondary"
                    aria-label="显示或隐藏 API Key"
                    onPress={() => setShowKey((v) => !v)}
                  >
                    {showKey ? <EyeOff size={14} /> : <Eye size={14} />}
                  </Button>
                </div>
              </div>

              <Separator />

              <div className="flex items-center justify-end gap-2">
                {selectedProvider.id === 'deepseek' && (
                  <Button
                    size="sm"
                    variant="secondary"
                    onPress={() => BrowserOpenURL('https://platform.deepseek.com/api_keys')}
                  >
                    <ExternalLink size={13} />
                    <span>打开 DeepSeek 控制台</span>
                  </Button>
                )}
                <Button
                  size="sm"
                  variant="secondary"
                  isDisabled={testing}
                  onPress={handleTestFetch}
                >
                  <RefreshCw size={13} className={testing ? 'animate-spin' : ''} />
                  <span>获取模型</span>
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  isDisabled={saving}
                  onPress={handleSaveCurrent}
                >
                  <Check size={14} />
                  <span>保存</span>
                </Button>
              </div>
            </div>
          )}
        </Card.Content>
      </Card>

      {/* Add Custom AI Provider Modal */}
      <Modal isOpen={showAddModal} onOpenChange={setShowAddModal}>
        <Modal.Backdrop variant="blur" className="rounded-[24px] overflow-hidden">
          <Modal.Container placement="center" size="sm">
            <Modal.Dialog className="rounded-2xl border border-border bg-surface p-0">
              <Modal.Header className="px-6 pt-5 pb-2">
                <Modal.Heading className="text-base font-bold text-foreground">
                  新增自定义 AI 提供商
                </Modal.Heading>
              </Modal.Header>

              <Modal.Body className="flex flex-col gap-3.5 px-6 py-4">
                <div className="flex flex-col gap-1.5">
                  <span className="text-xs text-muted">提供商名称</span>
                  <Input
                    fullWidth
                    value={customName}
                    onChange={(e) => setCustomName(e.target.value)}
                    placeholder="例如：OpenRouter / 本地接口"
                  />
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-xs text-muted">兼容协议</span>
                  <Select
                    aria-label="兼容协议"
                    value={customProtocol}
                    onChange={(v) => {
                      if (v === 'openai' || v === 'anthropic') setCustomProtocol(v);
                    }}
                  >
                    <Select.Trigger>
                      <Select.Value />
                      <Select.Indicator />
                    </Select.Trigger>
                    <Select.Popover>
                      <ListBox>
                        <ListBox.Item id="openai" textValue="OpenAI 协议（默认）">
                          OpenAI 协议（默认）
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                        <ListBox.Item id="anthropic" textValue="Anthropic 协议">
                          Anthropic 协议
                          <ListBox.ItemIndicator />
                        </ListBox.Item>
                      </ListBox>
                    </Select.Popover>
                  </Select>
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-xs text-muted">Base URL</span>
                  <Input
                    fullWidth
                    value={customBaseUrl}
                    onChange={(e) => setCustomBaseUrl(e.target.value)}
                    placeholder="https://example.com/v1"
                    className="font-mono text-xs"
                  />
                </div>

                <div className="flex flex-col gap-1.5">
                  <span className="text-xs text-muted">API Key（可为空）</span>
                  <Input
                    fullWidth
                    type="password"
                    value={customApiKey}
                    onChange={(e) => setCustomApiKey(e.target.value)}
                    placeholder="可选"
                    className="font-mono text-xs"
                  />
                </div>
              </Modal.Body>

              <Modal.Footer className="grid w-full grid-cols-2 gap-2 border-t border-border bg-surface-secondary/60 px-6 py-3.5">
                <Button
                  size="sm"
                  variant="secondary"
                  fullWidth
                  className="w-full"
                  onPress={() => setShowAddModal(false)}
                >
                  取消
                </Button>
                <Button
                  size="sm"
                  variant="primary"
                  fullWidth
                  className="w-full"
                  isDisabled={!customName.trim() || !customBaseUrl.trim()}
                  onPress={handleCreateCustom}
                >
                  保存
                </Button>
              </Modal.Footer>
            </Modal.Dialog>
          </Modal.Container>
        </Modal.Backdrop>
      </Modal>
    </>
  );
};
