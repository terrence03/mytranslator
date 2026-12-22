import { useEffect, useState, type ReactNode } from "react";
import { Browser, Events } from "@wailsio/runtime";
import {
  api,
  type AppSettings,
  type EngineInfo,
  type HotkeyStatus,
} from "../../lib/api";
import { Logo } from "../../components/Logo";
import { Button, LinkButton, Note, StatusNote, inputClass } from "../../components/ui";
import { GEMINI } from "../../lib/engines";
import { accentOf, toneOf } from "../../lib/theme";
import { ENGINE_DETAILS } from "./engineDetails";
import { useApiKey } from "./useApiKey";

const STEPS = ["選擇引擎", "貼上 API key", "試一次"];
const SAMPLE =
  "Good tools disappear. The moment you stop noticing the interface, your attention goes back to the work itself.";

/** 首次啟動引導 */
export function Onboarding({
  settings,
  update,
  onHotkeyChange,
  engines,
  onFinish,
  onSkip,
}: {
  settings: AppSettings;
  update: (patch: Partial<AppSettings>) => void;
  onHotkeyChange: (enabled: boolean) => void;
  engines: EngineInfo[];
  onFinish: () => void;
  onSkip: () => void;
}) {
  const [step, setStep] = useState(0);
  // Gemini 不需綁定帳單，最容易開始
  const [picked, setPicked] = useState(GEMINI);
  const engine = engines.find((e) => e.id === picked) ?? engines[0];
  if (!engine) return null;

  return (
    <div className="flex h-full bg-surface font-ui text-sm leading-[22px] text-ink [color-scheme:light] dark:[color-scheme:dark] [&_:focus-visible]:outline-2 [&_:focus-visible]:outline-offset-1 [&_:focus-visible]:outline-accent">
      <aside
        className="hidden w-[250px] shrink-0 flex-col justify-between gap-10 overflow-hidden px-8 py-10 text-white sm:flex"
        // 深色主題也用淺色主題的深主色，白字才清楚
        style={{ background: accentOf(toneOf(settings.themeColor), false).accent }}
      >
        <div>
          <Logo className="-ml-1.5 size-[104px]" strokeWidth={8} />
          <p className="mt-5 text-[22px] leading-[34px] font-bold">
            連按兩次 C，
            <br />
            譯文就在游標旁。
          </p>
        </div>
        <ol className="space-y-3.5 text-[15px]">
          {STEPS.map((name, i) => (
            <li
              key={name}
              aria-current={i === step ? "step" : undefined}
              className={`flex gap-3 ${i === step ? "font-bold" : "text-white/80"}`}
            >
              <span className="w-3.5 tabular-nums">{i < step ? "✓" : i + 1}</span>
              {name}
            </li>
          ))}
        </ol>
      </aside>
      {step === 0 && (
        <EngineStep
          engines={engines}
          picked={engine.id}
          onPick={setPicked}
          onSkip={onSkip}
          onNext={() => {
            if (!engine.requiresKey) update({ defaultEngine: engine.id });
            setStep(engine.requiresKey ? 1 : 2);
          }}
        />
      )}
      {step === 1 && (
        <KeyStep
          engine={engine}
          onBack={() => setStep(0)}
          onNext={() => {
            update({ defaultEngine: engine.id });
            setStep(2);
          }}
        />
      )}
      {step === 2 && (
        <TryStep
          hotkeyEnabled={settings.hotkeyEnabled}
          onEnableHotkey={() => onHotkeyChange(true)}
          onBack={() => setStep(engine.requiresKey ? 1 : 0)}
          onFinish={onFinish}
        />
      )}
    </div>
  );
}

/** 每一步的版面：標題、內容，底部是上一步與下一步 */
function StepLayout({
  step,
  title,
  desc,
  children,
  back,
  next,
}: {
  step: number;
  title: string;
  desc: string;
  children: ReactNode;
  back: ReactNode;
  next: ReactNode;
}) {
  return (
    <main className="flex min-w-0 flex-1 flex-col">
      <div className="min-h-0 flex-1 space-y-6 overflow-auto px-6 pt-8 pb-4 sm:px-12 sm:pt-12">
        <div>
          <p className="text-[13px] text-muted sm:hidden">
            步驟 {step + 1} / {STEPS.length}
          </p>
          <h1 className="text-[26px] leading-[38px] font-bold">{title}</h1>
          <p className="mt-1.5 text-[15px] leading-6 text-muted">{desc}</p>
        </div>
        {children}
      </div>
      <div className="flex shrink-0 items-center justify-between gap-3 px-6 pt-2 pb-6 sm:px-12 sm:pb-8">
        {back}
        {next}
      </div>
    </main>
  );
}

function BackButton({ children, onClick }: { children: ReactNode; onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      className="-ml-3 h-10 rounded-lg px-3 text-muted hover:bg-sunk/60 hover:text-ink"
    >
      {children}
    </button>
  );
}

function EngineStep({
  engines,
  picked,
  onPick,
  onSkip,
  onNext,
}: {
  engines: EngineInfo[];
  picked: string;
  onPick: (id: string) => void;
  onSkip: () => void;
  onNext: () => void;
}) {
  // 建議的引擎排在最前面，其餘維持後端順序
  const sorted = [...engines].sort(
    (a, b) => Number(b.id === GEMINI) - Number(a.id === GEMINI),
  );
  return (
    <StepLayout
      step={0}
      title="選擇翻譯引擎"
      desc="之後可以隨時切換，也能兩個都設定。"
      back={<BackButton onClick={onSkip}>稍後設定</BackButton>}
      next={
        <Button variant="primary" className="h-10! px-6! text-sm!" onClick={onNext}>
          下一步
        </Button>
      }
    >
      <div role="group" aria-label="翻譯引擎" className="space-y-3">
        {sorted.map((e) => {
          const on = e.id === picked;
          return (
            <button
              key={e.id}
              type="button"
              aria-pressed={on}
              onClick={() => onPick(e.id)}
              className={`flex w-full items-start gap-3.5 rounded-xl border-2 px-5 py-[18px] text-left ${
                on ? "border-accent bg-tint/40" : "border-line hover:border-ctl"
              }`}
            >
              <span
                aria-hidden
                className={`mt-[3px] size-5 shrink-0 rounded-full bg-surface ${on ? "border-[6px] border-accent" : "border-[1.5px] border-ctl"}`}
              />
              <span>
                <span className="block text-[17px] leading-[26px] font-bold">{e.name}</span>
                {ENGINE_DETAILS[e.id] && (
                  <span className="mt-1 block text-muted">{ENGINE_DETAILS[e.id].intro}</span>
                )}
              </span>
            </button>
          );
        })}
      </div>
    </StepLayout>
  );
}

function KeyStep({
  engine,
  onBack,
  onNext,
}: {
  engine: EngineInfo;
  onBack: () => void;
  onNext: () => void;
}) {
  const [hasKey, setHasKey] = useState(false);
  const field = useApiKey(engine.id, setHasKey);
  const details = ENGINE_DETAILS[engine.id];

  useEffect(() => {
    api.hasApiKey(engine.id).then(setHasKey).catch(console.error);
  }, [engine.id]);

  const submit = async () => {
    if (await field.submit()) onNext();
  };

  return (
    <form
      className="flex min-w-0 flex-1"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <StepLayout
        step={1}
        title={`貼上 ${engine.name.replace(/ API$/, "")} API key`}
        desc={details?.keyHelp ?? "到該服務的網站建立 API key，再貼到下面。"}
        back={<BackButton onClick={onBack}>上一步</BackButton>}
        next={
          <Button
            type="submit"
            variant="primary"
            className="h-10! px-6! text-sm!"
            disabled={field.busy || (!field.key && !hasKey)}
          >
            {field.busy ? "驗證中…" : "驗證並繼續"}
          </Button>
        }
      >
        {details && (
          <Button
            className="flex h-10! items-center gap-2 px-4! text-sm!"
            onClick={() => void Browser.OpenURL(details.keyUrl)}
          >
            {details.keyLink}
            <svg
              aria-hidden
              viewBox="0 0 16 16"
              className="size-3.5"
              fill="none"
              stroke="currentColor"
              strokeWidth="1.5"
              strokeLinecap="round"
              strokeLinejoin="round"
            >
              <path d="M6 3H3v10h10v-3M9 3h4v4M13 3L7.5 8.5" />
            </svg>
          </Button>
        )}
        <div className="space-y-2">
          <label htmlFor="onboarding-key" className="block font-medium">
            API key
          </label>
          <input
            id="onboarding-key"
            type="password"
            autoComplete="off"
            autoFocus
            value={field.draft}
            disabled={field.busy}
            onChange={(e) => field.edit(e.target.value)}
            placeholder={hasKey ? "已設定，可直接繼續" : "AIza…"}
            className={`${inputClass} h-11! w-full text-[15px]`}
          />
          <StatusNote
            status={field.status}
            idle="存放在 Windows 憑證管理員，不會以明文寫入磁碟。"
          />
          {field.canForce && (
            <LinkButton
              className="text-[13px]"
              onClick={async () => {
                if (await field.force()) onNext();
              }}
            >
              不驗證，直接儲存並繼續
            </LinkButton>
          )}
        </div>
      </StepLayout>
    </form>
  );
}

function TryStep({
  hotkeyEnabled,
  onEnableHotkey,
  onBack,
  onFinish,
}: {
  hotkeyEnabled: boolean;
  onEnableHotkey: () => void;
  onBack: () => void;
  onFinish: () => void;
}) {
  const [done, setDone] = useState(false);
  const [hotkey, setHotkey] = useState<HotkeyStatus | null>(null);

  useEffect(() => {
    api.hotkeyStatus().then(setHotkey).catch(console.error);
    // 事件會送到所有視窗：彈窗開始翻譯就代表成功了
    return Events.On("translate-request", () => setDone(true));
  }, []);

  return (
    <StepLayout
      step={2}
      title="試一次"
      desc="點一下選取這句話，按住 Ctrl 快速按兩次 C。"
      back={<BackButton onClick={onBack}>上一步</BackButton>}
      next={
        <Button variant="primary" className="h-10! px-6! text-sm!" onClick={onFinish}>
          開始使用
        </Button>
      }
    >
      <p
        lang="en"
        // 全域樣式關閉了選取，這裡點一下就選取整句
        style={{ userSelect: "all" }}
        className="cursor-text rounded-xl bg-sunk/60 p-5 text-lg leading-[30px]"
      >
        {SAMPLE}
      </p>
      {hotkey && !hotkey.ok && (
        <Note className="rounded-lg bg-warn-bg px-3.5 py-3 text-warn">
          {hotkey.message ?? "快捷鍵未能啟動。"}
        </Note>
      )}
      {!hotkeyEnabled ? (
        <div className="flex flex-wrap items-center gap-3">
          <Note>連按兩次複製翻譯目前已停用。</Note>
          <Button onClick={onEnableHotkey}>啟用</Button>
        </div>
      ) : (
        <div aria-live="polite">
          {done ? (
            <div className="rounded-xl bg-tint px-5 py-4">
              <p className="font-bold">完成，譯文就在游標旁</p>
              <Note className="mt-0.5 text-ink">
                在其他程式也是一樣的操作。關閉這個視窗後，MyTranslator
                會留在系統匣。
              </Note>
            </div>
          ) : (
            <LinkButton onClick={() => void api.previewPopup(SAMPLE)}>直接看效果</LinkButton>
          )}
        </div>
      )}
    </StepLayout>
  );
}
