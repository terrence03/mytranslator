# MyTranslator

Windows 桌面翻譯工具。在任何應用中選取文字後快速按兩次 `Ctrl+C`，翻譯結果即彈出在游標旁。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/popup-dark.png">
  <img src="docs/images/popup-light.png" alt="在文章中選取一句英文，繁體中文譯文顯示在游標旁的彈窗中" width="800">
</picture>

## 功能

- **雙擊複製觸發翻譯**：偵測 400ms 內兩次按著 Ctrl 的剪貼簿寫入（`GetClipboardSequenceNumber` + `GetAsyncKeyState`），不攔截、不使用鍵盤 hook，不影響正常複製
- **備用快捷鍵 `Ctrl+Alt+T`**：翻譯目前剪貼簿內容
- **不搶焦點的翻譯彈窗**：彈出後可繼續在原本的程式操作；Esc、點擊彈窗外或切換視窗即收起；可釘選、調整字體大小、臨時切換語言與引擎
- **可插拔翻譯引擎**：
  - Cloud Translation API（自備 API key；每月前 50 萬字元免費，需在綁定帳單的 GCP 專案啟用 Cloud Translation API）
  - Gemini API（自備 API key，可於 [Google AI Studio](https://aistudio.google.com/apikey) 免費取得）
- 用量顯示與上限（Google Cloud 每月字元、Gemini 每日請求）：預設為本機估算；匯入服務帳號後改為顯示 Google 端的實際用量
- API key 與服務帳號金鑰儲存於 Windows 憑證管理員
- 首次啟動時引導選擇引擎、填入 API key 並試用一次（可在設定的「關於」頁再看一次）
- 淺色、深色主題與可自訂的主題顏色
- 程式內更新：在「關於」頁檢查並安裝新版，不必重新下載安裝
- 常駐系統匣、單一實例、可設定開機自啟

## 畫面

| 翻譯引擎與用量 | 主題顏色 |
|---|---|
| ![設定視窗的翻譯引擎頁：API key 與本月用量](docs/images/settings-engines.png) | ![設定視窗的一般頁：預設色與自訂主題顏色](docs/images/settings-theme.png) |

首次啟動時會引導選擇引擎並填入 API key：

<img src="docs/images/onboarding.png" alt="首次啟動引導：選擇翻譯引擎" width="600">

畫面中的用量為示範資料。

## 顯示 Google 端的實際用量（選用）

翻譯只需要 API key，不做這段設定也能正常使用（用量由本機估算）。API key 無法查詢用量，要顯示實際值需另外提供服務帳號：

1. 在翻譯 API key 所屬的 Google Cloud 專案啟用 [Cloud Monitoring API](https://console.cloud.google.com/apis/library/monitoring.googleapis.com)
2. 建立服務帳號，只授予「Monitoring Viewer」（`roles/monitoring.viewer`）角色
3. 為它建立 JSON 金鑰，在設定的「實際用量」頁按「選擇檔案」選取該檔案；匯入成功後可刪除下載的檔案

Gemini 使用同一個服務帳號：在 Gemini API key 所屬的專案（可在 [AI Studio](https://aistudio.google.com/apikey) 查到）同樣啟用 Cloud Monitoring API，並在 IAM 授予該服務帳號「Monitoring Viewer」，再於同一頁填入 Gemini 專案 ID。

之後每 15 分鐘及開啟設定頁時同步，涵蓋整個專案（所有電腦與 API key）。Google 的指標約有 5 分鐘延遲，這段期間以本機計數補上；按「立即同步」可馬上重新查詢，本機計數高於 Google 時會改以查到的數字為準。上限也會依實際用量判斷；Gemini 的每日請求依模型分開計算。

### Gemini 每日上限的來源

Google 的額度會隨模型與帳號層級變動，因此 App 不內建數字，而是自動取得：

- 當日額度用完時，從 Gemini 的 429 回應讀出該模型的上限並記住（只需 API key）
- 已設定上述服務帳號時，同步用量時一併查詢（只有近 7 天用過的模型查得到）

自動取得的上限只用於顯示剩餘次數與 80% 提醒，不會擋下請求；用量超過該數字仍成功時視為過時並捨棄。要擋下請求請在「翻譯引擎」頁填「自訂每日上限」。同一頁的「怎麼計算的？」會說明目前數字的來源。

## 技術棧

Go + [Wails v3](https://v3.wails.io/)（系統 WebView2）+ React 19 + TypeScript + Tailwind CSS v4

```
main.go / app.go / popup.go   # 視窗、系統匣、給前端呼叫的服務、翻譯彈窗
internal/
  trigger/                    # 雙擊複製偵測（剪貼簿流水號 + Ctrl 狀態）
  platform/                   # Win32：備用快捷鍵、游標、不搶焦點的彈窗、開機自啟
  engine/                     # Engine 介面 + google_cloud / gemini 實作
  googleusage/                # 以服務帳號向 Cloud Monitoring 查詢實際用量
  settings/ usage/ store/     # 設定與用量（%APPDATA%\com.chienhua.mytranslator\*.json）
  secret/                     # API key 與服務帳號金鑰（Windows 憑證管理員）
  update/                     # 檢查 GitHub 新版、下載並換掉執行檔
src/                          # 前端（依 URL hash 路由：設定頁 / 翻譯彈窗）
bindings/                     # wails3 產生的前端綁定（勿手動修改）
build/windows/                # 圖示、manifest、NSIS 安裝程式腳本
build/icongen/                # 產生應用程式與系統匣圖示：go run ./build/icongen
```

## 開發

前置需求：Node.js 24+（見 `.nvmrc`）、pnpm、Go 1.26.12+、wails3 CLI。

```bash
go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0
# 在沒有 GTK 的環境（例如 WSL）安裝：CGO_ENABLED=0 go install ...
pnpm install
```

### 在 WSL 開發

Windows 版是純 Go（不需要 cgo），可在 WSL 交叉編譯並直接在 Windows 桌面執行：

```bash
scripts/run-windows.sh          # 建置並在 Windows 啟動（複製到 %USERPROFILE%\MyTranslatorDev）
pnpm dev                        # 另開終端機啟動 Vite，再執行：
scripts/run-windows.sh --dev    # app 載入 WSL 的開發伺服器，前端改動即時更新
scripts/run-windows.sh --build  # 只建置 bin/MyTranslator.exe
```

修改 Go 服務的方法簽章後，腳本會重新產生 `bindings/`，記得一併提交。

### 測試

```bash
CGO_ENABLED=0 go test -tags purego ./...   # 偵測狀態機、引擎解析、用量、設定相容性
pnpm build                                  # 前端型別檢查 + 建置
```

## 發佈（CI）

打 tag 時 GitHub Actions 在 Linux 交叉編譯並發佈 Release（tag 需與 `package.json` 版本相同）：

```bash
git tag v0.5.0 && git push origin v0.5.0
```

產物：安裝版（NSIS `*-setup.exe`，每位使用者安裝、免系統管理員權限）與免安裝版（`*-portable.exe`，僅依賴系統 WebView2）。安裝版可直接覆蓋 Tauri 版，設定、用量與 API key 都會沿用。另有 `ci.yml` 在每次 push/PR 跑前端建置、綁定一致性檢查、Go 測試與 Windows 目標的 vet/編譯。

程式內更新會下載 Release 中的 `MyTranslator-<版本>-portable.exe`，以 GitHub API 提供的 SHA-256 驗證後換掉執行檔（安裝版與免安裝版的執行檔相同），所以這個檔名不可更改。更新不會執行安裝程式：安裝步驟有變動時，需在程式啟動時自行處理。

## 已知限制

- 只支援 Windows 10/11
- 所有翻譯引擎都需自備 API key，首次啟動時會引導填入
- 一次最多翻譯 5000 字元，超過時彈窗會提示而不送出
- 翻譯彈窗顯示期間會暫時佔用 Esc 鍵（用來關閉彈窗；釘選時不佔用）
