import { useEffect, useState } from "react";
import { api, type AppSettings, type HotkeyStatus } from "../../lib/api";
import { TARGET_LANGS } from "../../lib/languages";
import type { ThemeMode } from "../../lib/theme";
import { Card, Note, PageTitle, Row, Switch, inputClass } from "../../components/ui";
import { ThemeColorRow } from "./ThemeColorRow";

const THEME_OPTIONS: { value: ThemeMode; label: string }[] = [
  { value: "light", label: "淺色" },
  { value: "dark", label: "深色" },
  { value: "system", label: "跟隨系統" },
];

export function GeneralPage({
  settings,
  update,
  onHotkeyChange,
}: {
  settings: AppSettings;
  update: (patch: Partial<AppSettings>, settling?: boolean) => void;
  onHotkeyChange: (enabled: boolean) => void;
}) {
  const [autostart, setAutostart] = useState(false);
  const [hotkey, setHotkey] = useState<HotkeyStatus | null>(null);

  useEffect(() => {
    api.getAutostart().then(setAutostart).catch(console.error);
    api.hotkeyStatus().then(setHotkey).catch(console.error);
  }, []);

  const toggleAutostart = (enabled: boolean) => {
    setAutostart(enabled);
    api.setAutostart(enabled).catch((e) => {
      console.error(e);
      setAutostart(!enabled);
    });
  };

  return (
    <div className="space-y-6">
      <PageTitle>一般</PageTitle>
      <section className="flex flex-wrap items-center justify-between gap-x-6 gap-y-4 rounded-xl bg-tint p-5">
        <div className="min-w-0 flex-[1_1_260px]">
          <h2 className="text-base font-bold">選取文字，按住 Ctrl 連按兩次 C</h2>
          <Note className="mt-1 text-ink">
            也可以複製後按 {hotkey?.fallbackLabel ?? "Ctrl+Alt+T"}
            。譯文會出現在游標旁，按 Esc 或點擊別處即收起。
          </Note>
        </div>
        <div className="flex items-center gap-3">
          <span className="text-[13px]">
            {settings.hotkeyEnabled ? "已啟用" : "已停用"}
          </span>
          <Switch
            label="啟用連按兩次複製翻譯"
            checked={settings.hotkeyEnabled}
            onChange={onHotkeyChange}
          />
        </div>
      </section>
      {hotkey && (!hotkey.ok || !hotkey.fallbackOk) && (
        <p className="selectable rounded-xl bg-warn-bg px-5 py-3 text-[13px] leading-5 text-warn">
          {hotkey.message ?? "快捷鍵未能啟動。"}
        </p>
      )}
      <Card>
        <Row label="目標語言" htmlFor="target-lang">
          <select
            id="target-lang"
            value={settings.targetLang}
            onChange={(e) => update({ targetLang: e.target.value })}
            className={`${inputClass} w-52`}
          >
            {TARGET_LANGS.map((l) => (
              <option key={l.code} value={l.code}>
                {l.name}
              </option>
            ))}
          </select>
        </Row>
        <Row label="主題">
          <div role="group" aria-label="主題" className="flex gap-0.5 rounded-[9px] bg-sunk p-[3px]">
            {THEME_OPTIONS.map(({ value, label }) => (
              <button
                key={value}
                type="button"
                aria-pressed={settings.theme === value}
                onClick={() => update({ theme: value })}
                className={`h-[30px] rounded-[7px] px-3.5 text-[13px] ${
                  settings.theme === value
                    ? "bg-surface font-medium text-ink"
                    : "text-muted hover:text-ink"
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </Row>
        <ThemeColorRow
          value={settings.themeColor}
          onChange={(themeColor, settling) => update({ themeColor }, settling)}
        />
        <Row label="開機時自動啟動" note="關閉這個視窗後，程式仍在系統匣執行。">
          <Switch label="開機時自動啟動" checked={autostart} onChange={toggleAutostart} />
        </Row>
      </Card>
    </div>
  );
}
