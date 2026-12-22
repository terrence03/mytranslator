import { useRef, useState, type ReactNode } from "react";
import { Browser } from "@wailsio/runtime";
import { api, errorMessage, type UsageAccount } from "../../lib/api";
import {
  Button,
  Card,
  ConfirmButton,
  IDLE,
  Note,
  PageTitle,
  StatusNote,
  inputClass,
  type Status,
} from "../../components/ui";
import { GEMINI, GOOGLE_CLOUD } from "../../lib/engines";
import { formatTime } from "../../lib/format";
import type { UsageStore } from "./usage";

const MONITORING_URL =
  "https://console.cloud.google.com/apis/library/monitoring.googleapis.com";
const SERVICE_ACCOUNTS_URL =
  "https://console.cloud.google.com/iam-admin/serviceaccounts";

/** 選用設定：以服務帳號查詢 Google 端整個專案的實際用量 */
export function ActualUsagePage({
  account,
  onAccountChange,
  geminiProjectId,
  onGeminiProjectSaved,
  store,
  engineName,
}: {
  account: UsageAccount;
  onAccountChange: () => Promise<void>;
  geminiProjectId: string;
  /** 後端已寫入設定，這裡只通知更新畫面狀態 */
  onGeminiProjectSaved: (id: string) => void;
  store: UsageStore;
  engineName: (id: string) => string;
}) {
  const [draft, setDraft] = useState(geminiProjectId);
  const [accountStatus, setAccountStatus] = useState<Status>(IDLE);
  const [geminiStatus, setGeminiStatus] = useState<Status>(IDLE);
  const fileInput = useRef<HTMLInputElement>(null);

  const connected = !!account.projectId;
  const busy = accountStatus.kind === "busy" || geminiStatus.kind === "busy";
  const project = draft.trim();

  const run = async (
    setStatus: (s: Status) => void,
    action: () => Promise<string>,
  ) => {
    setStatus({ kind: "busy", msg: "查詢中…" });
    try {
      setStatus({ kind: "ok", msg: await action() });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
    await onAccountChange();
    await store.refresh();
  };

  const importFile = (file: File) =>
    run(setAccountStatus, async () => {
      await api.setUsageAccount(await file.text());
      return "匯入並查詢成功，可以刪除下載的 JSON 檔。";
    });

  const remove = () =>
    run(setAccountStatus, async () => {
      await api.removeUsageAccount();
      setGeminiStatus(IDLE);
      return "已移除，改回本機估算。";
    });

  const saveGemini = () =>
    run(setGeminiStatus, async () => {
      await api.setGeminiProject(project);
      onGeminiProjectSaved(project);
      setDraft(project);
      return project ? "查詢成功，已儲存。" : "已停止查詢 Gemini，改回本機估算。";
    });

  const pickFile = () => fileInput.current?.click();

  return (
    <div className="space-y-5">
      <PageTitle note="選用。不設定也能翻譯，用量會由這台電腦估算。">
        Google 實際用量
      </PageTitle>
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

      {!connected ? (
        <>
          <Card>
            <Step
              n={1}
              title="啟用 Cloud Monitoring API"
              note="在翻譯 API key 所屬的 Google Cloud 專案啟用。"
            >
              <Button onClick={() => void Browser.OpenURL(MONITORING_URL)}>前往啟用</Button>
            </Step>
            <Step
              n={2}
              title="建立服務帳號"
              note="只授予「Monitoring Viewer」角色，再下載 JSON 金鑰。"
            >
              <Button onClick={() => void Browser.OpenURL(SERVICE_ACCOUNTS_URL)}>
                前往建立
              </Button>
            </Step>
            <Step
              n={3}
              title="匯入 JSON 金鑰"
              note="存進 Windows 憑證管理員，匯入後可刪除檔案。"
            >
              <Button variant="primary" onClick={pickFile} disabled={busy}>
                選擇檔案
              </Button>
            </Step>
          </Card>
          <StatusNote status={accountStatus} idle={store.errors[GOOGLE_CLOUD]} />
          <Note>
            服務帳號只用來查用量，不能取代翻譯用的 API key。匯入後可以再加入 Gemini
            專案。
          </Note>
        </>
      ) : (
        <>
          <section className="space-y-2 rounded-xl bg-tint px-5 py-4">
            <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3">
              <div className="min-w-0">
                <h2 className="text-base font-bold">服務帳號已連結</h2>
                <Note className="selectable break-all text-ink">{account.clientEmail}</Note>
              </div>
              <div className="flex gap-2">
                <Button onClick={pickFile} disabled={busy}>
                  更換
                </Button>
                <ConfirmButton
                  label="移除"
                  confirmLabel="確定移除"
                  disabled={busy}
                  onConfirm={() => void remove()}
                />
              </div>
            </div>
            <StatusNote status={accountStatus} />
          </section>

          <Card>
            <div className="space-y-1 px-5 py-4">
              <EngineSync
                name={engineName(GOOGLE_CLOUD)}
                syncedAt={store.usage[GOOGLE_CLOUD]?.syncedAt ?? 0}
                error={store.errors[GOOGLE_CLOUD]}
              />
              <Note className="selectable break-all text-muted">專案 {account.projectId}</Note>
            </div>
            <form
              className="space-y-2.5 px-5 pt-4 pb-5"
              onSubmit={(e) => {
                e.preventDefault();
                void saveGemini();
              }}
            >
              <EngineSync
                name={engineName(GEMINI)}
                off={!geminiProjectId}
                syncedAt={store.usage[GEMINI]?.daySyncedAt ?? 0}
                error={store.errors[GEMINI]}
              />
              <label
                htmlFor="gemini-project"
                className="block text-[13px] leading-5 text-muted"
              >
                Gemini 專案 ID，可在 AI Studio 的 API key 頁面查到
              </label>
              <div className="flex gap-2">
                <input
                  id="gemini-project"
                  autoComplete="off"
                  value={draft}
                  onChange={(e) => {
                    setDraft(e.target.value);
                    setGeminiStatus(IDLE);
                  }}
                  disabled={busy}
                  placeholder="有用 Gemini 才需要填"
                  className={`${inputClass} flex-1`}
                />
                <Button
                  type="submit"
                  variant="primary"
                  disabled={busy || project === geminiProjectId}
                >
                  {geminiProjectId && !project ? "停止查詢" : "查詢並儲存"}
                </Button>
              </div>
              <StatusNote status={geminiStatus} />
              <Note>
                這個專案也要啟用 Cloud Monitoring API，並把「Monitoring
                Viewer」角色授予上面的服務帳號。
              </Note>
            </form>
          </Card>
          <Note>
            每 15 分鐘和開啟設定時同步。Google 的數字約晚 5
            分鐘，這段期間以本機計數補上。
          </Note>
        </>
      )}
    </div>
  );
}

function Step({
  n,
  title,
  note,
  children,
}: {
  n: number;
  title: string;
  note: string;
  children: ReactNode;
}) {
  return (
    <div className="flex items-center gap-4 px-5 py-4">
      <span className="w-3.5 text-lg font-bold text-accent">{n}</span>
      <div className="min-w-0 flex-1">
        <h2 className="font-medium">{title}</h2>
        <Note>{note}</Note>
      </div>
      {children}
    </div>
  );
}

function EngineSync({
  name,
  syncedAt,
  error,
  off,
}: {
  name: string;
  syncedAt: number;
  error?: string;
  off?: boolean;
}) {
  const ok = !off && !error && syncedAt > 0;
  return (
    <>
      <div className="flex flex-wrap items-baseline justify-between gap-x-6">
        <h2 className="font-medium">{name}</h2>
        <span
          className={`text-[13px] font-medium ${error ? "text-err" : ok ? "text-accent" : "text-muted"}`}
        >
          {off
            ? "未設定，使用本機估算"
            : error
              ? "同步失敗"
              : ok
                ? `${formatTime(syncedAt)} 同步`
                : "尚未同步"}
        </span>
      </div>
      {!off && error && <Note className="selectable break-words text-err">{error}</Note>}
    </>
  );
}
