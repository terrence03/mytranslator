import { useCallback, useEffect, useRef, useState } from "react";
import { Events } from "@wailsio/runtime";
import {
  api,
  type AppSettings,
  type EngineInfo,
  type UsageAccount,
} from "../../lib/api";
import { Logo } from "../../components/Logo";
import { applyTheme } from "../../lib/theme";
import { AboutPage } from "./AboutPage";
import { ActualUsagePage } from "./ActualUsagePage";
import { EnginesPage } from "./EnginesPage";
import { GeneralPage } from "./GeneralPage";
import { Onboarding } from "./Onboarding";
import { useUsage } from "./usage";

type Tab = "general" | "engines" | "usage" | "about";

const TABS: { id: Tab; name: string; icon: string }[] = [
  {
    id: "general",
    name: "一般",
    icon: "M2.5 5.5h7M13.5 5.5h2M2.5 12.5h2M8.5 12.5h7M11.5 3.5v4M6.5 10.5v4",
  },
  {
    id: "engines",
    name: "翻譯引擎",
    icon: "M2.5 4.5h7M6 2.5v2M8 4.5c-.8 3.5-3 5.5-5.5 6.5M4 7c1 2 2.5 3.3 4.5 4M8.5 15.5l3.5-8 3.5 8M9.8 12.7h4.4",
  },
  {
    id: "usage",
    name: "實際用量",
    icon: "M2.5 15.5h13M4.5 12.5v-4M9 12.5v-9M13.5 12.5v-6",
  },
  {
    id: "about",
    name: "關於",
    icon: "M9 2a7 7 0 1 0 0 14 7 7 0 0 0 0-14M9 8.2v4M9 5.6v.1",
  },
];

export default function Settings() {
  const [tab, setTab] = useState<Tab>("general");
  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [engines, setEngines] = useState<EngineInfo[]>([]);
  const [account, setAccount] = useState<UsageAccount>({
    projectId: "",
    clientEmail: "",
  });
  // 彈窗要求開啟的引擎；seq 讓重複要求同一個引擎時也會切換
  const [requested, setRequested] = useState<{ engine?: string; seq: number }>({
    seq: 0,
  });
  const [onboarding, setOnboarding] = useState(false);
  const saveTimer = useRef<number | undefined>(undefined);
  const store = useUsage();

  const loadAccount = useCallback(
    () => api.getUsageAccount().then(setAccount).catch(console.error),
    [],
  );

  useEffect(() => {
    // 先取得服務帳號與引導狀態再顯示，避免閃過錯誤的畫面
    void Promise.all([
      loadAccount(),
      api.needsOnboarding().then(setOnboarding).catch(console.error),
    ]).then(() => api.getSettings().then(setSettings).catch(console.error));
    api.listEngines().then(setEngines).catch(console.error);
  }, [loadAccount]);

  const closeOnboarding = () => {
    setOnboarding(false);
    api.finishOnboarding().catch(console.error);
  };

  useEffect(
    () =>
      Events.On("open-engine-settings", (event) => {
        setRequested((r) => ({ engine: event.data, seq: r.seq + 1 }));
        setTab("engines");
        closeOnboarding();
      }),
    [],
  );

  useEffect(() => {
    if (settings) applyTheme(settings.theme, settings.themeColor);
  }, [settings?.theme, settings?.themeColor]);

  // 系統匣也能切換，設定視窗要跟著更新
  useEffect(
    () =>
      Events.On("hotkey-enabled", (event) => {
        setSettings((s) => s && { ...s, hotkeyEnabled: event.data });
      }),
    [],
  );

  if (!settings) return null;

  // 不經過 update：後端儲存其他設定時會忽略這個欄位
  const setHotkeyEnabled = (enabled: boolean) => {
    setSettings((s) => s && { ...s, hotkeyEnabled: enabled });
    api.setHotkeyEnabled(enabled).catch(console.error);
  };

  // settling：仍在拖曳滑桿等連續變動，畫面立即更新，停下來才儲存
  const update = (patch: Partial<AppSettings>, settling = false) => {
    const next = { ...settings, ...patch };
    setSettings(next);
    window.clearTimeout(saveTimer.current);
    const save = () => void api.updateSettings(next).catch(console.error);
    if (settling) saveTimer.current = window.setTimeout(save, 250);
    else save();
  };

  if (onboarding) {
    return (
      <Onboarding
        settings={settings}
        update={update}
        onHotkeyChange={setHotkeyEnabled}
        engines={engines}
        onFinish={() => {
          setTab("general");
          closeOnboarding();
        }}
        onSkip={() => {
          setTab("engines");
          closeOnboarding();
        }}
      />
    );
  }

  return (
    <div className="flex h-full flex-col bg-bg font-ui text-sm leading-[22px] text-ink [color-scheme:light] sm:flex-row dark:[color-scheme:dark] [&_:focus-visible]:outline-2 [&_:focus-visible]:outline-offset-1 [&_:focus-visible]:outline-accent">
      <nav
        aria-label="設定分類"
        className="flex shrink-0 gap-1 px-3 pt-3 sm:w-[184px] sm:flex-col sm:py-6"
      >
        <div className="hidden items-center gap-2.5 px-3 pb-5 sm:flex">
          <Logo className="size-[26px] text-accent" />
          <span className="text-[15px] font-bold">MyTranslator</span>
        </div>
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            aria-current={t.id === tab ? "page" : undefined}
            onClick={() => {
              setRequested((r) => ({ seq: r.seq }));
              setTab(t.id);
            }}
            className={`flex h-10 items-center gap-2.5 rounded-lg px-3 text-left whitespace-nowrap ${
              t.id === tab
                ? "bg-sunk font-medium text-ink"
                : "text-muted hover:bg-sunk/60 hover:text-ink"
            }`}
          >
            <svg
              aria-hidden
              viewBox="0 0 18 18"
              className="size-[18px] shrink-0"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d={t.icon} />
            </svg>
            {t.name}
          </button>
        ))}
      </nav>
      {/* key：切換分頁時捲回頂端 */}
      <main key={tab} className="min-h-0 min-w-0 flex-1 overflow-auto px-5 pt-6 pb-9 sm:pr-8">
        <div className="mx-auto max-w-3xl">
          {tab === "general" && (
            <GeneralPage
              settings={settings}
              update={update}
              onHotkeyChange={setHotkeyEnabled}
            />
          )}
          {tab === "engines" && (
            <EnginesPage
              key={requested.seq}
              initialEngine={requested.engine}
              settings={settings}
              update={update}
              engines={engines}
              account={account}
              store={store}
              onSetupUsage={() => setTab("usage")}
            />
          )}
          {tab === "usage" && (
            <ActualUsagePage
              account={account}
              onAccountChange={loadAccount}
              geminiProjectId={settings.geminiProjectId}
              onGeminiProjectSaved={(id) =>
                setSettings((s) => s && { ...s, geminiProjectId: id })
              }
              store={store}
              engineName={(id) => engines.find((e) => e.id === id)?.name ?? id}
            />
          )}
          {tab === "about" && <AboutPage onShowOnboarding={() => setOnboarding(true)} />}
        </div>
      </main>
    </div>
  );
}
