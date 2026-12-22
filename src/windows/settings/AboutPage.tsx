import { useEffect, useState } from "react";
import { Browser, Events } from "@wailsio/runtime";
import { api, errorMessage, type UpdateInfo } from "../../lib/api";
import { Button, Card, IDLE, LinkButton, PageTitle, Row, StatusNote, type Status } from "../../components/ui";

export function AboutPage({ onShowOnboarding }: { onShowOnboarding: () => void }) {
  const [version, setVersion] = useState("");
  const [status, setStatus] = useState<Status>(IDLE);
  const [found, setFound] = useState<UpdateInfo | null>(null);

  useEffect(() => {
    api.appVersion().then(setVersion).catch(console.error);
  }, []);

  const check = async () => {
    setFound(null);
    setStatus({ kind: "busy", msg: "檢查中…" });
    try {
      const info = await api.checkForUpdate();
      setFound(info.hasUpdate ? info : null);
      setStatus({
        kind: "ok",
        msg: info.hasUpdate ? `發現新版本 ${info.latest}` : "已是最新版本",
      });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
  };

  useEffect(
    () =>
      Events.On("update-progress", (event) =>
        setStatus({
          kind: "busy",
          msg: event.data < 100 ? `下載中 ${event.data}%` : "安裝中，即將重新啟動…",
        }),
      ),
    [],
  );

  const install = async () => {
    setStatus({ kind: "busy", msg: "準備下載…" });
    try {
      await api.installUpdate();
      setStatus({ kind: "busy", msg: "正在重新啟動…" });
    } catch (e) {
      setStatus({ kind: "err", msg: errorMessage(e) });
    }
  };

  const busy = status.kind === "busy";

  return (
    <div className="space-y-6">
      <PageTitle>關於</PageTitle>
      <section className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 rounded-xl border border-line bg-surface p-5">
        <div className="min-w-0">
          <h2 className="text-base font-bold">MyTranslator {version}</h2>
          <StatusNote status={status} idle="尚未檢查更新" />
          {found && (
            <LinkButton
              className="text-[13px]"
              onClick={() => void Browser.OpenURL(found.url)}
            >
              查看更新內容或手動下載
            </LinkButton>
          )}
        </div>
        <div className="flex gap-2">
          {found && (
            <Button variant="primary" disabled={busy} onClick={() => void install()}>
              立即更新
            </Button>
          )}
          <Button onClick={check} disabled={busy}>
            檢查更新
          </Button>
        </div>
      </section>
      <Card>
        <Row label="使用引導" note="重新設定引擎，並練習一次連按兩次 C。">
          <Button onClick={onShowOnboarding}>再看一次</Button>
        </Row>
      </Card>
    </div>
  );
}
