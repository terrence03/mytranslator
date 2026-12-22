import { useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { Events } from "@wailsio/runtime";
import {
  api,
  translateFailure,
  type EngineInfo,
  type TranslateFailure,
  type UsageAlert,
} from "../../lib/api";
import { formatNumber } from "../../lib/format";
import { TARGET_LANGS, langName } from "../../lib/languages";
import { applyTheme } from "../../lib/theme";
import { Failure } from "./Failure";

/** 譯文字體大小（px）；glyph 是按鈕上「字」的大小 */
const SIZES = [
  { px: 14, glyph: 13, name: "小" },
  { px: 16, glyph: 15, name: "較小" },
  { px: 18, glyph: 18, name: "標準" },
  { px: 22, glyph: 21, name: "較大" },
  { px: 26, glyph: 25, name: "大" },
];

/** 與後端的 maxTextLen 相同 */
const MAX_TEXT_LENGTH = 5000;

type Panel = "lang" | "size" | "engine";

export default function Popup() {
  const [engines, setEngines] = useState<EngineInfo[]>([]);
  const [hasKey, setHasKey] = useState<Record<string, boolean>>({});
  const [engineId, setEngineId] = useState("google-cloud");
  const [target, setTarget] = useState("zh-TW");
  const [fontSize, setFontSize] = useState(18);
  const [sourceText, setSourceText] = useState("");
  const [result, setResult] = useState("");
  const [detected, setDetected] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [failure, setFailure] = useState<TranslateFailure | null>(null);
  const [alert, setAlert] = useState<UsageAlert | null>(null);
  const [truncated, setTruncated] = useState(false);
  const [copied, setCopied] = useState(false);
  const [showSource, setShowSource] = useState(false);
  const [pinned, setPinned] = useState(false);
  const [panel, setPanel] = useState<Panel | null>(null);
  // 只顯示最後一次請求的結果，避免慢的舊請求蓋掉新結果
  const requestSeq = useRef(0);
  const editDebounce = useRef<number | undefined>(undefined);
  const copyTimer = useRef<number | undefined>(undefined);

  const runTranslate = useCallback(
    async (text: string, engine: string, targetLang: string) => {
      window.clearTimeout(editDebounce.current);
      const seq = ++requestSeq.current;
      setLoading(true);
      setFailure(null);
      setAlert(null);
      setTruncated(false);
      setCopied(false);
      try {
        const res = await api.translate(engine, text, targetLang);
        if (seq !== requestSeq.current) return;
        setResult(res.text);
        setDetected(res.detectedSource);
        setAlert(res.usageWarning);
        setTruncated(res.truncated);
      } catch (e) {
        if (seq !== requestSeq.current) return;
        setResult("");
        setFailure(translateFailure(e));
      } finally {
        if (seq === requestSeq.current) setLoading(false);
      }
    },
    [],
  );

  const loadEngines = useCallback(async () => {
    try {
      const list = await api.listEngines();
      const keys = await Promise.all(
        list.map(async (e) => [e.id, !e.requiresKey || (await api.hasApiKey(e.id))]),
      );
      setHasKey(Object.fromEntries(keys));
      setEngines(list);
    } catch (e) {
      console.error(e);
    }
  }, []);

  useEffect(() => {
    void loadEngines();
    api
      .getSettings()
      .then((s) => applyTheme(s.theme, s.themeColor))
      .catch(console.error);

    // 彈窗每次顯示時：換上新的原文，並更新設定頁可能改過的狀態
    const reset = (text: string) => {
      window.clearTimeout(editDebounce.current);
      setSourceText(text);
      setPanel(null);
      setDetected(null);
      void loadEngines();
      api.popupPinned().then(setPinned).catch(console.error);
    };

    const offTooLong = Events.On("text-too-long", (event) => {
      reset("");
      requestSeq.current++; // 忽略還在進行的翻譯
      setLoading(false);
      setResult("");
      setShowSource(false);
      setFailure({
        kind: "tooLong",
        used: event.data,
        max: MAX_TEXT_LENGTH,
        need: 0,
        model: "",
        message: "",
      });
      api
        .getSettings()
        .then((s) => applyTheme(s.theme, s.themeColor))
        .catch(console.error);
    });

    const offTranslate = Events.On("translate-request", async (event) => {
      const text = event.data;
      reset(text);
      // 每次觸發都重讀設定，讓設定頁的變更即時生效
      let engine = "google-cloud";
      let targetLang = "zh-TW";
      try {
        const s = await api.getSettings();
        engine = s.defaultEngine;
        targetLang = s.targetLang;
        setFontSize(s.popupFontSize);
        applyTheme(s.theme, s.themeColor);
      } catch (e) {
        console.error(e);
      }
      setEngineId(engine);
      setTarget(targetLang);
      void runTranslate(text, engine, targetLang);
    });
    return () => {
      offTooLong();
      offTranslate();
    };
  }, [loadEngines, runTranslate]);

  // popup 不搶焦點：Esc 由後端在 popup 顯示期間暫時註冊的熱鍵處理；
  // 使用者點進 popup（例如編輯原文）或釘選後焦點在這裡，這個監聽也能收起。
  // 點擊 popup 外或切換到其他視窗時由後端收起。
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") void api.hidePopup();
    };
    window.addEventListener("keydown", onKey);
    return () => {
      window.removeEventListener("keydown", onKey);
      window.clearTimeout(editDebounce.current);
      window.clearTimeout(copyTimer.current);
    };
  }, []);

  const translate = (patch: { engine?: string; target?: string }) => {
    setPanel(null);
    if (patch.engine) setEngineId(patch.engine);
    if (patch.target) setTarget(patch.target);
    if (!sourceText.trim()) return;
    void runTranslate(sourceText, patch.engine ?? engineId, patch.target ?? target);
  };

  // 編輯原文後稍等使用者停止輸入再重新翻譯
  const editSource = (text: string) => {
    setSourceText(text);
    window.clearTimeout(editDebounce.current);
    if (!text.trim()) return;
    editDebounce.current = window.setTimeout(() => {
      void runTranslate(text, engineId, target);
    }, 500);
  };

  const copyResult = async () => {
    try {
      await api.copyText(result);
    } catch (e) {
      console.error(e);
      return;
    }
    setCopied(true);
    window.clearTimeout(copyTimer.current);
    copyTimer.current = window.setTimeout(() => setCopied(false), 1500);
  };

  const togglePin = () => {
    setPinned(!pinned);
    api.setPopupPinned(!pinned).catch((e) => {
      console.error(e);
      setPinned(pinned);
    });
  };

  const pickSize = (px: number) => {
    setFontSize(px);
    api.setPopupFontSize(px).catch(console.error);
  };

  const toggle = (p: Panel) => setPanel(panel === p ? null : p);
  const engine = engines.find((e) => e.id === engineId);
  const engineName = engine?.name ?? engineId;
  const alternative = engines.find((e) => e.id !== engineId && hasKey[e.id]);
  const ready = !loading && !failure && !!result;

  return (
    <div className="relative flex h-full flex-col overflow-hidden rounded-xl border border-line bg-surface font-ui text-sm text-ink [color-scheme:light] dark:[color-scheme:dark] [&_:focus-visible]:outline-2 [&_:focus-visible]:-outline-offset-2 [&_:focus-visible]:outline-accent">
      <header className="drag-region flex shrink-0 items-center gap-1 px-2 pt-2">
        <button
          type="button"
          aria-expanded={panel === "lang"}
          title="切換目標語言"
          onClick={() => toggle("lang")}
          className={`flex h-8 min-w-0 items-center gap-2 rounded-lg px-2.5 text-[13px] hover:bg-sunk/60 ${panel === "lang" ? "bg-sunk" : ""}`}
        >
          <span className="truncate text-muted">{langName(detected)}</span>
          <Icon d="M2.5 8h11M9.5 4l4 4-4 4" />
          <span className="font-medium whitespace-nowrap">{langName(target)}</span>
          <Icon d="M4 6l4 4 4-4" className="size-3" />
        </button>
        <div className="flex-1 self-stretch" />
        <IconButton
          label="調整字體大小"
          title="字體大小"
          aria-expanded={panel === "size"}
          active={panel === "size"}
          onClick={() => toggle("size")}
        >
          <svg
            aria-hidden
            viewBox="0 0 18 16"
            className="h-4 w-[18px]"
            fill="none"
            stroke="currentColor"
            strokeWidth="1.5"
            strokeLinecap="round"
            strokeLinejoin="round"
          >
            <path d="M1.5 13.5L6 2.5l4.5 11M3.1 9.7h5.8M11.8 13.5l2.5-6 2.5 6M12.7 11.5h3.2" />
          </svg>
        </IconButton>
        <IconButton
          label="釘選視窗"
          title={pinned ? "取消釘選" : "釘選：點擊視窗外時不收起"}
          aria-pressed={pinned}
          pressed={pinned}
          onClick={togglePin}
        >
          <Icon d="M5.5 2h5M6.2 2v4.2L4 9h8L9.8 6.2V2M8 9v5" className="size-4" />
        </IconButton>
        <IconButton label="關閉" title="關閉（Esc）" onClick={() => void api.hidePopup()}>
          <Icon d="M4 4l8 8M12 4l-8 8" className="size-4" />
        </IconButton>
      </header>

      {panel === "lang" && (
        <Options label="目標語言" columns="grid-cols-[repeat(auto-fit,minmax(76px,1fr))]">
          {TARGET_LANGS.map((l) => (
            <Option
              key={l.code}
              on={l.code === target}
              className="h-8 text-[13px]"
              onClick={() => translate({ target: l.code })}
            >
              {l.name}
            </Option>
          ))}
        </Options>
      )}
      {panel === "size" && (
        <Options label="譯文字體大小" columns="grid-cols-5">
          {SIZES.map((s) => (
            <Option
              key={s.px}
              on={s.px === fontSize}
              label={`${s.name}，${s.px} px`}
              className="h-10"
              onClick={() => pickSize(s.px)}
            >
              <span style={{ fontSize: s.glyph, lineHeight: 1 }}>字</span>
            </Option>
          ))}
        </Options>
      )}

      <div className="min-h-0 flex-1 overflow-auto px-[18px] pt-1.5 pb-4 [scrollbar-width:thin]">
        {showSource ? (
          <div className="mt-1 rounded-[10px] bg-sunk/60 px-3 py-2.5">
            <textarea
              aria-label="原文"
              autoFocus
              rows={3}
              value={sourceText}
              onChange={(e) => editSource(e.target.value)}
              spellCheck={false}
              className="selectable block field-sizing-content max-h-40 min-h-[60px] w-full resize-none bg-transparent text-[13px] leading-5 outline-none!"
            />
            <div className="mt-1.5 flex items-center justify-between text-xs text-muted">
              <span>停止輸入後自動重譯</span>
              <button
                type="button"
                onClick={() => setShowSource(false)}
                className="rounded px-1.5 py-1 font-medium text-accent hover:underline"
              >
                收合
              </button>
            </div>
          </div>
        ) : (
          <button
            type="button"
            aria-label="展開並編輯原文"
            title="展開並編輯原文"
            onClick={() => setShowSource(true)}
            className="flex w-full items-center gap-2 rounded py-1 text-left text-[13px] leading-5 text-muted hover:text-ink"
          >
            <span className="min-w-0 flex-1 truncate">{sourceText}</span>
            <Icon d="M3 13l.7-3 6.8-6.8 2.3 2.3L6 12.3z" />
          </button>
        )}

        <div aria-live="polite" className="pt-2">
          {loading ? (
            <div role="status" aria-label="翻譯中" className="animate-pulse space-y-3.5 pt-2">
              <div className="h-3.5 w-[94%] rounded bg-sunk" />
              <div className="h-3.5 w-4/5 rounded bg-sunk" />
              <div className="h-3.5 w-2/5 rounded bg-sunk" />
            </div>
          ) : failure ? (
            <Failure
              failure={failure}
              engineName={engineName}
              alternative={alternative}
              onSwitch={(id) => translate({ engine: id })}
              onRetry={() => translate({})}
              onSettings={() => void api.openEngineSettings(engineId)}
            />
          ) : (
            <p
              className="selectable break-words whitespace-pre-wrap [text-wrap:pretty]"
              style={{ fontSize, lineHeight: 1.65 }}
            >
              {result}
            </p>
          )}
        </div>
      </div>

      {truncated && ready && (
        <div
          role="status"
          className="shrink-0 bg-warn-bg px-[18px] py-2 text-[13px] leading-5 text-warn"
        >
          譯文不完整：引擎提早結束。可縮短原文或改用其他引擎。
        </div>
      )}
      {alert && ready && <UsageStrip alert={alert} />}

      <footer className="flex shrink-0 items-center justify-between gap-3 border-t border-line px-2.5 py-2">
        <button
          type="button"
          aria-expanded={panel === "engine"}
          aria-label={`翻譯引擎：${engineName}`}
          title="切換翻譯引擎"
          onClick={() => {
            toggle("engine");
            void loadEngines();
          }}
          className={`flex h-8 min-w-0 items-center gap-1.5 rounded-lg px-2 text-[13px] text-muted hover:bg-sunk/60 ${panel === "engine" ? "bg-sunk" : ""}`}
        >
          <span className="truncate">{engineName}</span>
          <Icon d="M4 6l4 4 4-4" className="size-3" />
        </button>
        {ready && (
          <button
            type="button"
            onClick={() => void copyResult()}
            className="flex h-8 min-w-[88px] shrink-0 items-center justify-center gap-1.5 rounded-lg bg-accent px-3.5 text-[13px] font-medium text-on-accent hover:opacity-90"
          >
            <Icon
              d={copied ? "M3 8.5l3.2 3.2L13 5" : "M6 6h7v7.5H6zM10 6V2.5H3V10h3"}
            />
            <span aria-live="polite">{copied ? "已複製" : "複製"}</span>
          </button>
        )}
      </footer>

      {panel === "engine" && (
        <>
          {/* 點擊選單外即關閉 */}
          <div className="absolute inset-0" onClick={() => setPanel(null)} />
          <div
            role="group"
            aria-label="翻譯引擎"
            className="absolute bottom-[52px] left-2.5 max-h-[calc(100%-60px)] w-[248px] max-w-[calc(100%-20px)] overflow-y-auto rounded-[10px] border border-line bg-surface p-[5px] shadow-[0_8px_24px_rgba(0,0,0,.2)] [scrollbar-width:thin]"
          >
            {engines.map((e) => (
              <button
                key={e.id}
                type="button"
                aria-pressed={e.id === engineId}
                onClick={() =>
                  e.id === engineId ? setPanel(null) : translate({ engine: e.id })
                }
                className={`flex h-9 w-full items-center gap-2 rounded-md pr-2.5 pl-2 text-left text-[13px] ${
                  e.id === engineId ? "bg-sunk/60 font-medium" : "hover:bg-sunk/60"
                }`}
              >
                <Icon
                  d="M3 8.5l3.2 3.2L13 5"
                  className={`size-3.5 text-accent ${e.id === engineId ? "" : "invisible"}`}
                />
                <span className="min-w-0 flex-1 truncate">{e.name}</span>
                {!hasKey[e.id] && (
                  <span className="text-xs font-normal whitespace-nowrap text-muted">
                    需要 API key
                  </span>
                )}
              </button>
            ))}
          </div>
        </>
      )}
    </div>
  );
}

function UsageStrip({ alert }: { alert: UsageAlert }) {
  const percent = Math.min(Math.floor((alert.used / alert.max) * 100), 100);
  return (
    <div className="flex shrink-0 flex-wrap justify-between gap-x-3 bg-warn-bg px-[18px] py-2 text-[13px] leading-5 text-warn">
      <span>
        {alert.daily ? "今日請求" : "本月用量"}已達 {percent}%
      </span>
      <span className="tabular-nums">
        剩 {formatNumber(Math.max(alert.max - alert.used, 0))} {alert.daily ? "次" : "字元"}
      </span>
    </div>
  );
}

function Icon({ d, className = "size-3.5" }: { d: string; className?: string }) {
  return (
    <svg
      aria-hidden
      viewBox="0 0 16 16"
      className={`shrink-0 ${className}`}
      fill="none"
      stroke="currentColor"
      strokeWidth="1.5"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={d} />
    </svg>
  );
}

function IconButton({
  label,
  active,
  pressed,
  children,
  ...props
}: {
  label: string;
  title: string;
  active?: boolean;
  pressed?: boolean;
  onClick: () => void;
  "aria-expanded"?: boolean;
  "aria-pressed"?: boolean;
  children: ReactNode;
}) {
  const color = pressed
    ? "bg-tint text-accent"
    : active
      ? "bg-sunk text-ink"
      : "text-muted hover:bg-sunk/60 hover:text-ink";
  return (
    <button
      type="button"
      aria-label={label}
      className={`grid size-8 shrink-0 place-items-center rounded-lg ${color}`}
      {...props}
    >
      {children}
    </button>
  );
}

function Options({
  label,
  columns,
  children,
}: {
  label: string;
  columns: string;
  children: ReactNode;
}) {
  return (
    <div
      role="group"
      aria-label={label}
      className={`mx-3 mt-2 grid shrink-0 gap-1 rounded-[10px] bg-sunk/60 p-1.5 ${columns}`}
    >
      {children}
    </div>
  );
}

function Option({
  on,
  label,
  className,
  onClick,
  children,
}: {
  on: boolean;
  label?: string;
  className: string;
  onClick: () => void;
  children: ReactNode;
}) {
  return (
    <button
      type="button"
      aria-pressed={on}
      aria-label={label}
      title={label}
      onClick={onClick}
      className={`grid place-items-center rounded-[7px] px-1 ${className} ${on ? "bg-accent text-on-accent" : "hover:bg-sunk"}`}
    >
      {children}
    </button>
  );
}
