import { useEffect, useRef, useState } from "react";
import { Browser } from "@wailsio/runtime";
import {
  api,
  errorMessage,
  type AppSettings,
  type EngineInfo,
  type EngineUsage,
  type HotkeyStatus,
  type UsageAccount,
} from "../../lib/api";
import { applyTheme, type ThemeMode } from "../../lib/theme";
import { TARGET_LANGS } from "../../lib/languages";

const GEMINI_MODEL_SUGGESTIONS = [
  "gemini-3.1-flash-lite",
  "gemini-flash-lite-latest",
  "gemini-3.5-flash",
];

const THEME_OPTIONS: { value: ThemeMode; label: string }[] = [
  { value: "light", label: "淺色" },
  { value: "dark", label: "深色" },
  { value: "system", label: "系統" },
];

const HOTKEY_LABEL = "Ctrl+C+C";

type KeyStatus =
  | { kind: "idle" }
  | { kind: "busy"; msg: string }
  | { kind: "ok"; msg: string }
  | { kind: "err"; msg: string };

type UpdateCheckState =
  | { kind: "idle" }
  | { kind: "checking" }
  | { kind: "up-to-date" }
  | { kind: "available"; latest: string; url: string }
  | { kind: "err"; msg: string };

export default function Settings() {
  const [settings, setSettings] = useState<AppSettings | null>(null);
  const [engines, setEngines] = useState<EngineInfo[]>([]);
  const [autostart, setAutostartState] = useState(false);
  const [hotkeyStatus, setHotkeyStatus] = useState<HotkeyStatus | null>(null);
  const [appVersion, setAppVersion] = useState("");
  const [account, setAccount] = useState<UsageAccount | null>(null);
  const [updateCheck, setUpdateCheck] = useState<UpdateCheckState>({
    kind: "idle",
  });

  const loadAccount = () =>
    api.getUsageAccount().then(setAccount).catch(console.error);

  useEffect(() => {
    void loadAccount();
    api.getSettings().then(setSettings).catch(console.error);
    api.listEngines().then(setEngines).catch(console.error);
    api.getAutostart().then(setAutostartState).catch(console.error);
    api.hotkeyStatus().then(setHotkeyStatus).catch(console.error);
    api.appVersion().then(setAppVersion).catch(console.error);
  }, []);

  useEffect(() => {
    if (settings) applyTheme(settings.theme);
  }, [settings?.theme]);

  const checkForUpdate = async () => {
    setUpdateCheck({ kind: "checking" });
    try {
      const info = await api.checkForUpdate();
      setUpdateCheck(
        info.hasUpdate
          ? { kind: "available", latest: info.latest, url: info.url }
          : { kind: "up-to-date" },
      );
    } catch (e) {
      setUpdateCheck({ kind: "err", msg: errorMessage(e) });
    }
  };

  const update = (patch: Partial<AppSettings>) => {
    if (!settings) return;
    const next = { ...settings, ...patch };
    setSettings(next);
    api.updateSettings(next).catch(console.error);
  };

  const toggleAutostart = (enabled: boolean) => {
    setAutostartState(enabled);
    api.setAutostart(enabled).catch(console.error);
  };

  if (!settings) return null;

  return (
    <div className="h-full overflow-auto bg-zinc-50 text-zinc-900 dark:bg-zinc-950 dark:text-zinc-100">
      <div className="mx-auto max-w-xl space-y-6 px-6 py-6">
        <header>
          <h1 className="text-lg font-semibold">MyTranslator 設定</h1>
          <p className="mt-1 text-sm text-zinc-500 dark:text-zinc-400">
            在任何應用中選取文字後快速按兩次 {HOTKEY_LABEL}
            ，翻譯結果會出現在游標旁。
          </p>
        </header>

        <Section title="引擎與語言">
          <Field label="預設翻譯引擎">
            <select
              value={settings.defaultEngine}
              onChange={(e) => update({ defaultEngine: e.target.value })}
              className="w-52 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-sm outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
            >
              {engines.map((e) => (
                <option key={e.id} value={e.id}>
                  {e.name}
                  {e.requiresKey ? "（需 API key）" : ""}
                </option>
              ))}
            </select>
          </Field>
          <Field label="目標語言">
            <select
              value={settings.targetLang}
              onChange={(e) => update({ targetLang: e.target.value })}
              className="w-52 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-sm outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
            >
              {TARGET_LANGS.map((l) => (
                <option key={l.code} value={l.code}>
                  {l.name}
                </option>
              ))}
            </select>
          </Field>
        </Section>

        <Section title="快捷鍵">
          <Toggle
            label={`啟用 ${HOTKEY_LABEL} 翻譯`}
            checked={settings.hotkeyEnabled}
            onChange={(v) => update({ hotkeyEnabled: v })}
          />
          {hotkeyStatus && (!hotkeyStatus.ok || !hotkeyStatus.fallbackOk) && (
            <div className="rounded-md border border-amber-300 bg-amber-50 px-3 py-2 text-xs leading-relaxed text-amber-800 dark:border-amber-600/50 dark:bg-amber-950/40 dark:text-amber-300">
              {hotkeyStatus.message ?? "快捷鍵未能啟動。"}
            </div>
          )}
          <p className="text-xs text-zinc-500">
            也可以先複製文字，再按 {hotkeyStatus?.fallbackLabel ?? "Ctrl+Alt+T"}{" "}
            翻譯剪貼簿內容。翻譯視窗不會搶走焦點，可繼續在原本的程式操作；按
            Esc、點擊視窗外或切換到其他視窗即收起。
          </p>
        </Section>

        <Section title="Gemini AI">
          <ApiKeyField engineId="gemini" placeholder="AIza…" />
          <Field label="模型">
            <input
              list="gemini-models"
              value={settings.geminiModel}
              onChange={(e) => update({ geminiModel: e.target.value })}
              className="selectable w-52 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-sm outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
            />
            <datalist id="gemini-models">
              {GEMINI_MODEL_SUGGESTIONS.map((m) => (
                <option key={m} value={m} />
              ))}
            </datalist>
          </Field>
          <p className="text-xs text-zinc-500">
            建議使用 gemini-3.1-flash-lite：回應最快（約 1
            秒內）、免費層可用；推理模型（gemma-4、gemini-3.5-flash）翻譯前會先思考，速度慢數倍。
          </p>
          <GeminiUsage
            model={settings.geminiModel}
            projectId={settings.geminiProjectId}
            // 後端已寫入設定，這裡只同步畫面狀態
            onProjectSaved={(id) =>
              setSettings((s) => s && { ...s, geminiProjectId: id })
            }
            connected={!!account?.projectId}
            limit={settings.geminiDailyRequestLimit}
            onLimitChange={(v) => update({ geminiDailyRequestLimit: v })}
          />
          <p className="text-xs text-zinc-500">
            可到 Google AI Studio 免費取得 API key。免費層每個模型的每日請求上限約
            500 次（以 AI Studio 的 Rate Limit 頁面為準）；專案若已綁定帳單則屬付費層，會依
            token 計費。
          </p>
        </Section>

        <Section title="Google Cloud 翻譯">
          <ApiKeyField engineId="google-cloud" placeholder="AIza…" />
          <GoogleCloudUsage
            account={account}
            reloadAccount={loadAccount}
            limit={settings.googleCloudMonthlyCharLimit}
            onLimitChange={(v) => update({ googleCloudMonthlyCharLimit: v })}
          />
          <p className="text-xs text-zinc-500">
            官方 Cloud Translation API，每月前 50 萬字元免費。需在已綁定帳單的 Google Cloud 專案啟用 Cloud
            Translation API，再到「API 和服務 → 憑證」建立 API key。
          </p>
          <p className="text-xs text-zinc-500">
            建議同時在 Google Cloud
            的「配額」頁調低每日字元配額，作為不會超額的硬上限。
          </p>
          <p className="text-xs text-zinc-500">
            所有 API key 與服務帳號金鑰都儲存在 Windows 憑證管理員，不會以明文寫入磁碟。
          </p>
        </Section>

        <Section title="外觀">
          <Field label="主題">
            <div className="flex overflow-hidden rounded-md border border-zinc-300 dark:border-zinc-700">
              {THEME_OPTIONS.map(({ value, label }) => (
                <button
                  key={value}
                  onClick={() => update({ theme: value })}
                  className={`px-3 py-1.5 text-sm ${
                    settings.theme === value
                      ? "bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900"
                      : "bg-white text-zinc-600 hover:bg-zinc-100 dark:bg-zinc-800 dark:text-zinc-300 dark:hover:bg-zinc-700"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>
          </Field>
        </Section>

        <Section title="系統">
          <Toggle label="開機時自動啟動" checked={autostart} onChange={toggleAutostart} />
          <p className="text-xs text-zinc-500">
            關閉此視窗不會結束程式，可從系統匣圖示重新開啟設定或結束。
          </p>
        </Section>

        <Section title="關於">
          <Field label="目前版本">
            <span className="text-sm text-zinc-700 dark:text-zinc-300">
              {appVersion ? `v${appVersion}` : "…"}
            </span>
          </Field>
          <div className="flex items-center justify-between gap-4">
            <button
              onClick={checkForUpdate}
              disabled={updateCheck.kind === "checking"}
              className="rounded-md border border-zinc-300 bg-zinc-100 px-3 py-1.5 text-sm hover:bg-zinc-200 disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700"
            >
              {updateCheck.kind === "checking" ? "檢查中…" : "檢查更新"}
            </button>
            {updateCheck.kind === "up-to-date" && (
              <span className="text-xs text-emerald-600 dark:text-emerald-400">
                已是最新版本 ✓
              </span>
            )}
            {updateCheck.kind === "err" && (
              <span className="text-xs text-red-600 dark:text-red-400">
                {updateCheck.msg}
              </span>
            )}
          </div>
          {updateCheck.kind === "available" && (
            <div className="flex items-center justify-between gap-4 rounded-md border border-emerald-300 bg-emerald-50 px-3 py-2 text-xs text-emerald-800 dark:border-emerald-600/50 dark:bg-emerald-950/40 dark:text-emerald-300">
              <span>發現新版本 v{updateCheck.latest}</span>
              <button
                onClick={() => void Browser.OpenURL(updateCheck.url)}
                className="shrink-0 rounded-md border border-emerald-300 px-2 py-1 hover:bg-emerald-100 dark:border-emerald-600/60 dark:hover:bg-emerald-900/40"
              >
                前往下載
              </button>
            </div>
          )}
        </Section>
      </div>
    </div>
  );
}

function ApiKeyField({
  engineId,
  placeholder,
}: {
  engineId: string;
  placeholder: string;
}) {
  const [key, setKey] = useState("");
  const [hasKey, setHasKey] = useState(false);
  const [status, setStatus] = useState<KeyStatus>({ kind: "idle" });

  useEffect(() => {
    api.hasApiKey(engineId).then(setHasKey).catch(console.error);
  }, [engineId]);

  const save = async () => {
    setStatus({ kind: "busy", msg: "儲存中…" });
    try {
      await api.setApiKey(engineId, key);
      const saved = key.length > 0;
      setHasKey(saved);
      setKey("");
      setStatus({
        kind: "ok",
        msg: saved ? "已儲存到系統憑證庫" : "已清除 API key",
      });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
  };

  const validate = async () => {
    setStatus({ kind: "busy", msg: "驗證中…" });
    try {
      await api.validateApiKey(engineId, key);
      setStatus({ kind: "ok", msg: "驗證成功，key 可用 ✓" });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
  };

  const disabled = status.kind === "busy" || (!key && !hasKey);

  return (
    <>
      <Field label="API key">
        <div className="flex w-full gap-2">
          <input
            type="password"
            value={key}
            onChange={(e) => setKey(e.target.value)}
            placeholder={hasKey ? "已設定（輸入以更換）" : placeholder}
            className="selectable min-w-0 flex-1 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-sm outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
          />
          <button
            onClick={save}
            disabled={disabled}
            className="rounded-md border border-zinc-300 bg-zinc-100 px-3 py-1.5 text-sm hover:bg-zinc-200 disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700"
          >
            儲存
          </button>
          <button
            onClick={validate}
            disabled={disabled}
            className="rounded-md border border-zinc-300 bg-zinc-100 px-3 py-1.5 text-sm hover:bg-zinc-200 disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700"
          >
            驗證
          </button>
        </div>
      </Field>
      <StatusText status={status} />
    </>
  );
}

function StatusText({ status }: { status: KeyStatus }) {
  if (status.kind === "idle") return null;
  return (
    <p
      className={`text-xs ${
        status.kind === "err"
          ? "text-red-600 dark:text-red-400"
          : status.kind === "ok"
            ? "text-emerald-600 dark:text-emerald-400"
            : "text-zinc-500 dark:text-zinc-400"
      }`}
    >
      {status.msg}
    </p>
  );
}

const nf = new Intl.NumberFormat("en-US");

/** 載入時與視窗取得焦點時同步實際用量；version 變動代表用量需重新讀取 */
function useUsageSync(engineId: string) {
  const [version, setVersion] = useState(0);
  const [syncError, setSyncError] = useState<string | null>(null);

  const refresh = async () => {
    try {
      await api.syncUsage(engineId);
      setSyncError(null);
    } catch (e) {
      setSyncError(errorMessage(e));
    }
    setVersion((v) => v + 1);
  };

  useEffect(() => {
    void refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [engineId]);

  return { version, syncError, refresh };
}

/** Gemini 用量：填入專案 ID 後以同一個服務帳號查詢 Google 端實際值 */
function GeminiUsage({
  model,
  projectId,
  onProjectSaved,
  connected,
  limit,
  onLimitChange,
}: {
  model: string;
  projectId: string;
  onProjectSaved: (id: string) => void;
  connected: boolean;
  limit: number;
  onLimitChange: (v: number) => void;
}) {
  const [draft, setDraft] = useState(projectId);
  const [status, setStatus] = useState<KeyStatus>({ kind: "idle" });
  const { version, syncError, refresh } = useUsageSync("gemini");

  // 移除或更換服務帳號後立即反映
  useEffect(() => {
    void refresh();
  }, [connected]);

  const save = async () => {
    const id = draft.trim();
    setStatus({ kind: "busy", msg: "查詢中…" });
    try {
      await api.setGeminiProject(id);
      onProjectSaved(id);
      setDraft(id);
      setStatus({
        kind: "ok",
        msg: id ? "查詢成功，已開始同步 ✓" : "已停止同步，改回本機估算",
      });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
    await refresh();
  };

  return (
    <>
      <UsageField
        engineId="gemini"
        kind="requests-day"
        model={model}
        limit={limit}
        onLimitChange={onLimitChange}
        version={version}
      />
      <Field label="實際用量同步">
        <div className="flex min-w-0 gap-2">
          <input
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            placeholder="Gemini 專案 ID"
            className="selectable w-52 min-w-0 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-sm outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
          />
          <button
            onClick={save}
            disabled={status.kind === "busy" || draft.trim() === projectId}
            className="shrink-0 rounded-md border border-zinc-300 bg-zinc-100 px-3 py-1.5 text-sm hover:bg-zinc-200 disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700"
          >
            儲存
          </button>
        </div>
      </Field>
      <StatusText status={status} />
      {syncError && status.kind !== "err" && (
        <p className="text-xs text-red-600 dark:text-red-400">
          同步失敗：{syncError}
        </p>
      )}
      {(!projectId || !connected) && (
        <p className="text-xs text-zinc-500">
          目前為本機估算。要顯示 Google
          端的實際用量，請先在下方「Google Cloud
          翻譯」匯入服務帳號，並在 Gemini API key 所屬的專案啟用 Cloud Monitoring
          API、授予該服務帳號「Monitoring Viewer」角色，再填入專案 ID（可在 AI
          Studio 的 API key 頁面查到）。
        </p>
      )}
    </>
  );
}

/** Google Cloud 用量：匯入服務帳號後顯示 Google 端實際值，否則為本機估算 */
function GoogleCloudUsage({
  account,
  reloadAccount,
  limit,
  onLimitChange,
}: {
  account: UsageAccount | null;
  reloadAccount: () => Promise<void>;
  limit: number;
  onLimitChange: (v: number) => void;
}) {
  const [status, setStatus] = useState<KeyStatus>({ kind: "idle" });
  const { version, syncError, refresh } = useUsageSync("google-cloud");
  const fileInput = useRef<HTMLInputElement>(null);

  const importFile = async (file: File) => {
    setStatus({ kind: "busy", msg: "驗證中…" });
    try {
      await api.setUsageAccount(await file.text());
      setStatus({ kind: "ok", msg: "已匯入並完成同步，可以刪除下載的 JSON 檔 ✓" });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
    await reloadAccount();
    await refresh();
  };

  const remove = async () => {
    try {
      await api.removeUsageAccount();
      setStatus({ kind: "ok", msg: "已移除，改回本機估算" });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
    await reloadAccount();
    await refresh();
  };

  const connected = !!account?.projectId;
  const buttonClass =
    "rounded-md border border-zinc-300 bg-zinc-100 px-3 py-1.5 text-sm hover:bg-zinc-200 disabled:opacity-40 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700";

  return (
    <>
      <UsageField
        engineId="google-cloud"
        kind="chars-month"
        limit={limit}
        onLimitChange={onLimitChange}
        version={version}
      />
      <Field label="實際用量同步">
        <div className="flex min-w-0 items-center gap-2">
          {connected && (
            <span
              title={account.clientEmail}
              className="truncate text-sm text-zinc-700 dark:text-zinc-300"
            >
              {account.projectId}
            </span>
          )}
          <input
            ref={fileInput}
            type="file"
            accept=".json,application/json"
            className="hidden"
            onChange={(e) => {
              const file = e.target.files?.[0];
              e.target.value = ""; // 允許再次選同一個檔案
              if (file) void importFile(file);
            }}
          />
          <button
            onClick={() => fileInput.current?.click()}
            disabled={status.kind === "busy"}
            className={`shrink-0 ${buttonClass}`}
          >
            {connected ? "更換" : "匯入服務帳號 JSON"}
          </button>
          {connected && (
            <button
              onClick={remove}
              disabled={status.kind === "busy"}
              className={`shrink-0 ${buttonClass}`}
            >
              移除
            </button>
          )}
        </div>
      </Field>
      <StatusText status={status} />
      {syncError && status.kind !== "err" && (
        <p className="text-xs text-red-600 dark:text-red-400">
          同步失敗：{syncError}
        </p>
      )}
      {!connected && (
        <p className="text-xs text-zinc-500">
          目前為本機估算，只計算這台電腦送出的請求。要顯示 Google
          端的實際用量，請在 API key 所屬的專案啟用 Cloud Monitoring
          API，建立只有「Monitoring Viewer」角色的服務帳號，再匯入它的 JSON
          金鑰。
        </p>
      )}
    </>
  );
}

const syncTime = (ms: number) =>
  new Date(ms).toLocaleString("zh-TW", {
    month: "numeric",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  });

/** 與後端 EngineUsage.requests 相同：Google 端與本機計數取較大者 */
function modelRequests(usage: EngineUsage, model: string): number {
  const m = usage.modelAliases?.[model] ?? model;
  return Math.max(usage.dayModels?.[m] ?? 0, usage.googleDayModels?.[m] ?? 0);
}

function UsageField({
  engineId,
  kind,
  limit,
  onLimitChange,
  version = 0,
  model = "",
}: {
  engineId: string;
  kind: "chars-month" | "requests-day";
  limit: number;
  onLimitChange: (v: number) => void;
  /** 改變時重新讀取用量 */
  version?: number;
  /** requests-day：只計算這個模型的請求數 */
  model?: string;
}) {
  const [usage, setUsage] = useState<EngineUsage | null>(null);

  const refresh = () => {
    api.getUsage(engineId).then(setUsage).catch(console.error);
  };

  // 設定視窗關閉只是隱藏，重新聚焦時刷新，才看得到期間翻譯累積的用量
  useEffect(() => {
    refresh();
    window.addEventListener("focus", refresh);
    return () => window.removeEventListener("focus", refresh);
  }, [engineId, version]);

  const reset = async () => {
    await api.resetUsage(engineId).catch(console.error);
    refresh();
  };

  const isChars = kind === "chars-month";
  const synced = isChars && !!usage && usage.syncedAt > 0;
  // 與後端判斷上限的方式一致：取 Google 端與本機計數的較大者
  const used = !usage
    ? 0
    : isChars
      ? Math.max(usage.monthChars, usage.googleMonthChars)
      : modelRequests(usage, model);
  const otherModels =
    !isChars && usage && usage.daySyncedAt > 0
      ? Object.entries(usage.googleDayModels ?? {}).filter(
          ([m, n]) => n > 0 && m !== (usage.modelAliases?.[model] ?? model),
        )
      : [];
  const unit = isChars ? "字元" : "次";
  const ratio = limit > 0 ? Math.min(used / limit, 1) : 0;
  const barColor =
    ratio >= 1 ? "bg-red-500" : ratio >= 0.8 ? "bg-amber-500" : "bg-emerald-500";

  return (
    <div className="space-y-2">
      <Field label={isChars ? "本月用量" : "今日請求（目前模型）"}>
        <div className="flex items-center gap-3">
          <span className="text-sm text-zinc-700 tabular-nums dark:text-zinc-300">
            {nf.format(used)}
            {limit > 0 ? ` / ${nf.format(limit)}` : ""} {unit}
            {limit > 0 && (
              <span className="text-zinc-500">
                （剩 {nf.format(Math.max(limit - used, 0))}）
              </span>
            )}
          </span>
          <button
            onClick={reset}
            title="把本機計數歸零（不影響 Google 端的實際用量）"
            className="rounded-md border border-zinc-300 bg-zinc-100 px-2 py-1 text-xs hover:bg-zinc-200 dark:border-zinc-700 dark:bg-zinc-800 dark:hover:bg-zinc-700"
          >
            歸零
          </button>
        </div>
      </Field>
      {limit > 0 && (
        <div className="h-1.5 overflow-hidden rounded-full bg-zinc-200 dark:bg-zinc-800">
          <div
            className={`h-full ${barColor} transition-all`}
            style={{ width: `${ratio * 100}%` }}
          />
        </div>
      )}
      {synced && usage.googleMonthChars >= usage.monthChars && (
        <p className="text-xs text-zinc-500">
          Google 端實際用量（含專案內其他來源），
          {syncTime(usage.syncedAt)}{" "}
          同步。最近幾分鐘以本機計數補上。
        </p>
      )}
      {synced && usage.googleMonthChars < usage.monthChars && (
        <p className="text-xs text-amber-700 dark:text-amber-400">
          Google 端只查到 {nf.format(usage.googleMonthChars)}{" "}
          字元，少於本機計數，因此仍以本機計數為準。請確認服務帳號與 API key
          屬於同一個專案；若本月換過 API key，可按「歸零」清除舊計數。
        </p>
      )}
      {!isChars && usage && usage.daySyncedAt > 0 && (
        <p className="text-xs text-zinc-500">
          Google 端實際用量（含專案內其他來源），{syncTime(usage.daySyncedAt)}{" "}
          同步；每日於太平洋時間零時重新計算。整個專案本月共{" "}
          {nf.format(usage.googleMonthTokens)} tokens。
          {otherModels.length > 0 &&
            `今日其他模型：${otherModels
              .map(([m, n]) => `${m} ${nf.format(n)} 次`)
              .join("、")}。`}
        </p>
      )}
      {!isChars && usage && usage.monthTokens > 0 && (
        <p className="text-xs text-zinc-500">
          本機本月累計 {nf.format(usage.monthTokens)} tokens
        </p>
      )}
      <Field label={isChars ? "每月上限（字元）" : "每日請求上限"}>
        <div className="flex items-center gap-2">
          <input
            type="number"
            min={0}
            step={isChars ? 10000 : 10}
            value={limit}
            onChange={(e) => {
              const v = Math.floor(Number(e.target.value));
              onLimitChange(Number.isFinite(v) && v > 0 ? v : 0);
            }}
            className="selectable w-32 rounded-md border border-zinc-300 bg-white px-2 py-1.5 text-right text-sm tabular-nums outline-none focus:border-zinc-500 dark:border-zinc-700 dark:bg-zinc-800"
          />
          <span className="w-16 text-xs text-zinc-500">
            {limit > 0 ? "達到即擋下" : "不限制"}
          </span>
        </div>
      </Field>
    </div>
  );
}

function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) {
  return (
    <section className="space-y-3 rounded-xl border border-zinc-200 bg-white p-4 dark:border-zinc-800 dark:bg-zinc-900">
      <h2 className="text-sm font-medium text-zinc-600 dark:text-zinc-300">
        {title}
      </h2>
      {children}
    </section>
  );
}

function Field({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="flex items-center justify-between gap-4">
      <span className="shrink-0 text-sm text-zinc-500 dark:text-zinc-400">
        {label}
      </span>
      {children}
    </div>
  );
}

function Toggle({
  label,
  checked,
  onChange,
}: {
  label: string;
  checked: boolean;
  onChange: (v: boolean) => void;
}) {
  return (
    <label className="flex cursor-pointer items-center justify-between gap-4">
      <span className="text-sm text-zinc-500 dark:text-zinc-400">{label}</span>
      <button
        role="switch"
        aria-checked={checked}
        onClick={() => onChange(!checked)}
        className={`relative h-5 w-9 shrink-0 rounded-full transition-colors ${
          checked ? "bg-emerald-500" : "bg-zinc-300 dark:bg-zinc-700"
        }`}
      >
        <span
          className={`absolute top-0.5 h-4 w-4 rounded-full bg-white transition-all ${
            checked ? "left-4.5" : "left-0.5"
          }`}
        />
      </button>
    </label>
  );
}
