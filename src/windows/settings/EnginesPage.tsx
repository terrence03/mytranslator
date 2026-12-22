import { useEffect, useState } from "react";
import { Browser } from "@wailsio/runtime";
import {
  api,
  errorMessage,
  type AppSettings,
  type EngineInfo,
  type UsageAccount,
} from "../../lib/api";
import {
  Button,
  Card,
  ConfirmButton,
  IDLE,
  LinkButton,
  Note,
  PageTitle,
  Row,
  StatusNote,
  inputClass,
  type Status,
} from "../../components/ui";
import { UsagePanel } from "./UsagePanel";
import { GEMINI, GOOGLE_CLOUD } from "../../lib/engines";
import type { UsageStore } from "./usage";

const GEMINI_MODEL_SUGGESTIONS = [
  "gemini-3.1-flash-lite",
  "gemini-flash-lite-latest",
  "gemini-3.5-flash",
];

/** 各引擎的說明；新引擎沒有列在這裡也能設定 API key */
const DETAILS: Record<
  string,
  { desc: string; keyHelp: string; keyLink: string; keyUrl: string; tip: string }
> = {
  [GOOGLE_CLOUD]: {
    desc: "每月前 50 萬字元免費，專案需綁定帳單",
    keyHelp: "先在專案啟用 Cloud Translation API，再到「API 和服務 → 憑證」建立 API key。",
    keyLink: "開啟 Google Cloud",
    keyUrl: "https://console.cloud.google.com/apis/library/translate.googleapis.com",
    tip: "要確保不超額，請同時在 Google Cloud 的「配額」頁調低每日字元配額。",
  },
  [GEMINI]: {
    desc: "可在 Google AI Studio 免費取得 API key",
    keyHelp: "登入 Google 帳號，在 AI Studio 建立 API key。",
    keyLink: "開啟 AI Studio",
    keyUrl: "https://aistudio.google.com/apikey",
    tip: "專案若已綁定帳單，會屬於付費層並依 token 計費。",
  },
};

export function EnginesPage({
  settings,
  update,
  engines,
  account,
  store,
  onSetupUsage,
  initialEngine,
}: {
  settings: AppSettings;
  update: (patch: Partial<AppSettings>) => void;
  engines: EngineInfo[];
  account: UsageAccount;
  store: UsageStore;
  onSetupUsage: () => void;
  /** 一開始顯示的引擎；未指定時為預設引擎 */
  initialEngine?: string;
}) {
  const [selected, setSelected] = useState(initialEngine ?? settings.defaultEngine);
  const [hasKey, setHasKey] = useState<Record<string, boolean>>({});

  useEffect(() => {
    for (const { id } of engines) {
      api
        .hasApiKey(id)
        .then((has) => setHasKey((all) => ({ ...all, [id]: has })))
        .catch(console.error);
    }
  }, [engines]);

  const cur = engines.find((e) => e.id === selected) ?? engines[0];
  if (!cur) return null;
  const details = DETAILS[cur.id];

  const statusOf = (e: EngineInfo) => {
    if (e.requiresKey && hasKey[e.id] === undefined) return "…";
    const ready = !e.requiresKey || hasKey[e.id];
    return (
      (ready ? "可使用" : "需要 API key") +
      (e.id === settings.defaultEngine ? "，目前預設" : "")
    );
  };

  return (
    <div className="space-y-5">
      <PageTitle>翻譯引擎</PageTitle>
      <div
        role="group"
        aria-label="選擇引擎"
        className="grid grid-cols-[repeat(auto-fit,minmax(200px,1fr))] gap-3"
      >
        {engines.map((e) => (
          <button
            key={e.id}
            type="button"
            aria-pressed={e.id === cur.id}
            onClick={() => setSelected(e.id)}
            className={`flex flex-col gap-0.5 rounded-xl border-2 bg-surface px-4 py-3.5 text-left ${
              e.id === cur.id ? "border-accent" : "border-line hover:border-ctl"
            }`}
          >
            <span className="text-[15px] font-bold">{e.name}</span>
            <span className="text-[13px] leading-5 text-muted">{statusOf(e)}</span>
          </button>
        ))}
      </div>

      <Card>
        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 px-5 py-4">
          <div>
            <h2 className="text-base font-bold">{cur.name}</h2>
            {details && <Note>{details.desc}</Note>}
          </div>
          {cur.id === settings.defaultEngine ? (
            <span className="rounded-md bg-tint px-2.5 py-1 text-[13px] leading-5 font-medium text-accent">
              預設引擎
            </span>
          ) : (
            <Button onClick={() => update({ defaultEngine: cur.id })}>設為預設</Button>
          )}
        </div>
        {cur.requiresKey && (
          <ApiKeyField
            key={cur.id}
            engineId={cur.id}
            hasKey={!!hasKey[cur.id]}
            onChange={(has) => setHasKey((all) => ({ ...all, [cur.id]: has }))}
            // 驗證也會消耗額度
            onValidated={() => void store.refresh()}
            help={details}
          />
        )}
        {cur.id === GEMINI && (
          <Row
            label="模型"
            htmlFor="gemini-model"
            note="建議用 gemini-3.1-flash-lite，約 1 秒內回應。會先思考的模型慢數倍。"
          >
            <input
              id="gemini-model"
              list="gemini-models"
              value={settings.geminiModel}
              onChange={(e) => update({ geminiModel: e.target.value })}
              className={`${inputClass} w-56`}
            />
            <datalist id="gemini-models">
              {GEMINI_MODEL_SUGGESTIONS.map((m) => (
                <option key={m} value={m} />
              ))}
            </datalist>
          </Row>
        )}
        {cur.id === GOOGLE_CLOUD && (
          <UsagePanel
            key={`usage-${cur.id}`}
            engineId={cur.id}
            model=""
            limit={settings.googleCloudMonthlyCharLimit}
            onLimitChange={(v) => update({ googleCloudMonthlyCharLimit: v })}
            store={store}
            linked={!!account.projectId}
            onSetup={onSetupUsage}
          />
        )}
        {cur.id === GEMINI && (
          <UsagePanel
            key={`usage-${cur.id}`}
            engineId={cur.id}
            model={settings.geminiModel}
            limit={settings.geminiDailyRequestLimit}
            onLimitChange={(v) => update({ geminiDailyRequestLimit: v })}
            store={store}
            linked={!!account.projectId && !!settings.geminiProjectId}
            onSetup={onSetupUsage}
          />
        )}
      </Card>
      {details && <Note>{details.tip}</Note>}
    </div>
  );
}

function ApiKeyField({
  engineId,
  hasKey,
  onChange,
  onValidated,
  help,
}: {
  engineId: string;
  hasKey: boolean;
  onChange: (hasKey: boolean) => void;
  onValidated: () => void;
  help?: { keyHelp: string; keyLink: string; keyUrl: string };
}) {
  const [draft, setDraft] = useState("");
  const [status, setStatus] = useState<Status>(IDLE);
  // 驗證失敗可能只是斷線或額度用完，仍允許儲存
  const [canForce, setCanForce] = useState(false);
  const key = draft.trim();
  const busy = status.kind === "busy";

  const store = async (value: string, msg: string) => {
    try {
      await api.setApiKey(engineId, value);
      onChange(value !== "");
      setDraft("");
      setCanForce(false);
      setStatus({ kind: "ok", msg });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
  };

  const submit = async () => {
    setCanForce(false);
    setStatus({ kind: "busy", msg: "驗證中…" });
    try {
      await api.validateApiKey(engineId, key);
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
      setCanForce(key !== "");
      return;
    } finally {
      onValidated();
    }
    if (key) await store(key, "驗證成功，已儲存");
    else setStatus({ kind: "ok", msg: "驗證成功，目前的 key 可用" });
  };

  return (
    <form
      className="space-y-2 px-5 py-4"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <label htmlFor="api-key" className="block font-medium">
        API key
      </label>
      <div className="flex flex-wrap gap-2">
        <input
          id="api-key"
          type="password"
          autoComplete="off"
          value={draft}
          disabled={busy}
          onChange={(e) => {
            setDraft(e.target.value);
            setCanForce(false);
            setStatus(IDLE);
          }}
          placeholder={hasKey ? "已設定，輸入新的 key 以更換" : "貼上 API key"}
          className={`${inputClass} basis-60 grow`}
        />
        <Button type="submit" variant="primary" disabled={busy || (!key && !hasKey)}>
          {hasKey && !key ? "驗證" : "驗證並儲存"}
        </Button>
        {hasKey && !key && (
          <ConfirmButton
            label="移除"
            confirmLabel="確定移除"
            disabled={busy}
            onConfirm={() => void store("", "已移除 API key")}
          />
        )}
      </div>
      <StatusNote
        status={status}
        idle="存放在 Windows 憑證管理員，不會以明文寫入磁碟。"
      />
      {canForce && (
        <LinkButton
          className="text-[13px]"
          onClick={() => void store(key, "已儲存，但尚未驗證成功")}
        >
          不驗證，直接儲存
        </LinkButton>
      )}
      {!hasKey && help && (
        <div className="flex flex-wrap items-center gap-x-2.5 text-[13px] leading-5 text-muted">
          <span>{help.keyHelp}</span>
          <LinkButton onClick={() => void Browser.OpenURL(help.keyUrl)}>
            {help.keyLink}
          </LinkButton>
        </div>
      )}
    </form>
  );
}
