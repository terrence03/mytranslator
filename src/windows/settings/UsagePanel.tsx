import { useState, type ReactNode } from "react";
import { Browser } from "@wailsio/runtime";
import { Button, LinkButton, Note, inputClass } from "../../components/ui";
import { GEMINI } from "../../lib/engines";
import { formatNumber, formatTime, nextPacificMidnight } from "../../lib/format";
import { viewUsage, type UsageStore, type UsageView } from "./usage";

/** 引擎設定中的用量區塊：數字、來源與同步狀態、自訂上限 */
export function UsagePanel({
  engineId,
  model,
  limit,
  onLimitChange,
  store,
  linked,
  onSetup,
}: {
  engineId: string;
  model: string;
  limit: number;
  onLimitChange: (v: number) => void;
  store: UsageStore;
  /** 已設定向 Google 查詢這個引擎的實際用量 */
  linked: boolean;
  onSetup: () => void;
}) {
  const usage = store.usage[engineId];
  if (!usage) return null;

  const isGemini = engineId === GEMINI;
  const unit = isGemini ? "次" : "字元";
  const v = viewUsage(engineId, usage, model, limit);
  const synced = v.syncedAt > 0;
  const ratio = v.max > 0 ? Math.min(v.used / v.max, 1) : 0;
  const barColor = ratio >= 1 ? "bg-err" : ratio >= 0.8 ? "bg-warn" : "bg-accent";

  return (
    <div className="space-y-2.5 px-5 pt-4 pb-5">
      <div className="flex flex-wrap items-baseline justify-between gap-x-3">
        <h3 className="font-medium">{isGemini ? "今日請求，目前模型" : "本月用量"}</h3>
        <span className="text-[13px] text-muted">
          {synced && v.googleLess === null ? "Google 實際用量" : "本機估算"}
        </span>
      </div>
      <div className="flex flex-wrap items-baseline gap-x-2 tabular-nums">
        <span className="text-[28px] leading-9 font-bold">{formatNumber(v.used)}</span>
        <span className="text-muted">
          {v.max > 0 && `/ ${formatNumber(v.max)} `}
          {unit}
        </span>
        {v.max > 0 && (
          <span className="ml-auto font-medium">
            剩 {formatNumber(Math.max(v.max - v.used, 0))}
          </span>
        )}
      </div>
      {v.max > 0 && (
        <div className="h-2 overflow-hidden rounded bg-sunk">
          <div
            className={`h-full rounded transition-all ${barColor}`}
            style={{ width: `${ratio * 100}%` }}
          />
        </div>
      )}

      <SyncStatus
        view={v}
        unit={unit}
        error={store.errors[engineId]}
        linked={linked}
        syncing={store.syncing === engineId}
        disabled={store.syncing !== null}
        onSync={() => void store.resync(engineId)}
        onSetup={onSetup}
      />

      {isGemini && (v.otherModels.length > 0 || synced || usage.monthTokens > 0) && (
        <dl className="space-y-1 pt-1 text-[13px] leading-5 tabular-nums">
          {v.otherModels.map(([m, n]) => (
            <Detail key={m} term={`今日其他模型，${m}`}>
              {formatNumber(n)} 次
            </Detail>
          ))}
          {synced ? (
            <Detail term="本月 token，整個專案">
              {formatNumber(usage.googleMonthTokens)}
            </Detail>
          ) : (
            <Detail term="本月 token，這台電腦">{formatNumber(usage.monthTokens)}</Detail>
          )}
        </dl>
      )}

      <Explanation
        view={v}
        isGemini={isGemini}
        limit={limit}
        // 有實際用量可同步時不需要歸零
        onReset={linked ? undefined : () => void store.reset(engineId)}
      />

      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 pt-1">
        <label htmlFor="usage-limit">
          <span className="font-medium">{isGemini ? "自訂每日上限" : "每月上限"}</span>
          <Note>達到後停止翻譯，留空表示不限制</Note>
        </label>
        <LimitInput id="usage-limit" value={limit} onChange={onLimitChange} />
      </div>
    </div>
  );
}

function SyncStatus({
  view,
  unit,
  error,
  linked,
  syncing,
  disabled,
  onSync,
  onSetup,
}: {
  view: UsageView;
  unit: string;
  error?: string;
  linked: boolean;
  syncing: boolean;
  disabled: boolean;
  onSync: () => void;
  onSetup: () => void;
}) {
  const synced = view.syncedAt > 0;
  if (error) {
    return (
      <div className="flex items-start justify-between gap-4" role="status">
        <div className="min-w-0">
          <Note className="font-medium text-err">
            {synced
              ? `同步失敗，目前是 ${formatTime(view.syncedAt)} 的數字。`
              : "同步失敗，目前是本機估算。"}
          </Note>
          <Note className="selectable break-words text-muted">{error}</Note>
        </div>
        <Button onClick={linked ? onSync : onSetup} disabled={disabled}>
          {!linked ? "檢查設定" : syncing ? "同步中…" : "重試"}
        </Button>
      </div>
    );
  }
  if (view.googleLess !== null) {
    return (
      <div className="space-y-2.5 rounded-lg bg-warn-bg px-3.5 py-3">
        <div>
          <Note className="font-medium text-warn">
            Google 只查到 {formatNumber(view.googleLess)} {unit}，先以本機計數為準。
          </Note>
          <Note className="text-ink">
            若服務帳號和 API key 屬於同一個專案，可以改用 Google 的數字。
          </Note>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button variant="primary" onClick={onSync} disabled={disabled}>
            {syncing ? "同步中…" : "同步為實際用量"}
          </Button>
          <Button onClick={onSetup}>檢查專案</Button>
        </div>
      </div>
    );
  }
  return (
    <div className="flex flex-wrap items-center gap-x-2.5 text-[13px] leading-5 text-muted">
      {linked ? (
        <>
          <span aria-live="polite">
            {syncing
              ? "同步中…"
              : synced
                ? `整個專案的用量，${formatTime(view.syncedAt)} 同步。`
                : "尚未與 Google 同步，先以這台電腦估算。"}
          </span>
          <LinkButton onClick={onSync} disabled={disabled}>
            立即同步
          </LinkButton>
        </>
      ) : (
        <>
          <span>只計算這台電腦送出的請求。</span>
          <LinkButton onClick={onSetup}>改看 Google 實際用量</LinkButton>
        </>
      )}
    </div>
  );
}

function Detail({ term, children }: { term: string; children: ReactNode }) {
  return (
    <div className="flex justify-between gap-4">
      <dt className="min-w-0 break-words text-muted">{term}</dt>
      <dd className="shrink-0">{children}</dd>
    </div>
  );
}

/** 可展開的補充說明：已用、上限、剩餘各是怎麼來的 */
function Explanation({
  view,
  isGemini,
  limit,
  onReset,
}: {
  view: UsageView;
  isGemini: boolean;
  limit: number;
  onReset?: () => void;
}) {
  const source =
    view.googleLess !== null || view.syncedAt === 0
      ? "這台電腦的 MyTranslator 自行累計，不含其他電腦或程式。"
      : "整個專案的用量，由 Google 記錄；最近約 5 分鐘以這台電腦的計數補上。";
  const rows: [string, ReactNode][] = isGemini
    ? [
        [
          "已用",
          `${source}只算目前的模型，失敗後重試也各算一次，因過於頻繁被拒（429）的不算。`,
        ],
        ["上限", <DailyLimitSource view={view} custom={limit} />],
        ["剩餘", `每天太平洋時間零時重新計算，也就是你的 ${nextPacificMidnight()}。`],
      ]
    : [
        ["已用", `${source}空白與標點也算字元。`],
        ["上限", "你自訂的數字，預設為每月免費額度 50 萬字元。"],
        ["剩餘", "每月 1 日太平洋時間零時重新計算。"],
      ];
  return (
    <details className="group text-[13px] leading-5">
      <summary className="flex w-fit cursor-pointer list-none items-center gap-1.5 rounded py-1 text-muted hover:text-ink">
        怎麼計算的？
        <svg
          aria-hidden
          viewBox="0 0 16 16"
          className="size-3 transition-transform group-open:rotate-180"
          fill="none"
          stroke="currentColor"
          strokeWidth="1.6"
          strokeLinecap="round"
          strokeLinejoin="round"
        >
          <path d="M4 6l4 4 4-4" />
        </svg>
      </summary>
      <dl className="mt-1.5 space-y-2 rounded-lg bg-sunk/60 px-3.5 py-3">
        {rows.map(([term, text]) => (
          <div key={term} className="flex gap-3">
            <dt className="shrink-0 font-medium">{term}</dt>
            <dd className="min-w-0">{text}</dd>
          </div>
        ))}
      </dl>
      {onReset && (
        <LinkButton className="mt-1.5" onClick={onReset}>
          歸零本機計數
        </LinkButton>
      )}
    </details>
  );
}

function DailyLimitSource({ view, custom }: { view: UsageView; custom: number }) {
  const auto = view.autoLimit;
  return (
    <>
      {auto
        ? `Google 給這個模型每日 ${formatNumber(auto.max)} 次，` +
          (auto.source === "google"
            ? `由 App 向 Google 查到（${formatTime(auto.at)} 的紀錄）。`
            : `來自 ${formatTime(auto.at)} 額度用完時 Google 的回覆。`) +
          "只用來顯示與提醒，不會擋下翻譯。"
        : "Google 給的每日上限尚未取得。額度第一次用完時 Google 會回覆上限，App 會自動記住；付費層可能沒有每日上限。"}
      {custom > 0 && `另有你自訂的 ${formatNumber(custom)} 次，達到後停止翻譯。`}{" "}
      <LinkButton
        className="py-0"
        onClick={() => void Browser.OpenURL("https://aistudio.google.com/rate-limit")}
      >
        到 AI Studio 查看目前額度
      </LinkButton>
    </>
  );
}

/** 編輯時顯示純數字，離開後加上千分位；空白即 0（不限制） */
function LimitInput({
  id,
  value,
  onChange,
}: {
  id: string;
  value: number;
  onChange: (v: number) => void;
}) {
  const [editing, setEditing] = useState(false);
  const text = value === 0 ? "" : editing ? String(value) : formatNumber(value);
  return (
    <input
      id={id}
      inputMode="numeric"
      autoComplete="off"
      placeholder="不限制"
      value={text}
      onFocus={() => setEditing(true)}
      onBlur={() => setEditing(false)}
      onChange={(e) =>
        onChange(Number(e.target.value.replace(/\D/g, "").slice(0, 12)))
      }
      className={`${inputClass} w-32 text-right tabular-nums`}
    />
  );
}
