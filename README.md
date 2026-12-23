# MyTranslator

Windows 桌面翻譯工具。在任何程式中選取文字，按住 `Ctrl` 連按兩次 `C`，譯文就會出現在游標旁。

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/popup-dark.png">
  <img src="docs/images/popup-light.png" alt="在文章中選取一句英文，繁體中文譯文顯示在游標旁的彈窗中" width="800">
</picture>

**[下載最新版](https://github.com/terrence03/mytranslator/releases/latest)**（Windows 10 / 11）

## 特色

- **不打斷工作**：譯文彈出後仍可繼續操作原本的程式，也不影響平常的複製
- **兩種翻譯引擎**：Google 的 Cloud Translation 與 Gemini，隨時切換
- **掌握用量**：顯示已用多少，也能設定上限，避免超出免費額度
- **自訂外觀**：淺色、深色主題，主題顏色與譯文字體大小都能調整
- **程式內更新**：不必重新下載安裝

支援翻譯成繁體中文、簡體中文、英文、日文、韓文、法文、德文與西班牙文，原文語言會自動偵測。

## 安裝

到[下載頁](https://github.com/terrence03/mytranslator/releases/latest)選擇一種：

| 檔案 | 適合 |
|---|---|
| `MyTranslator-…-setup.exe` | 一般使用。不需要系統管理員權限 |
| `MyTranslator-…-portable.exe` | 不想安裝，下載後直接執行 |

第一次執行時，Windows 可能顯示「Windows 已保護您的電腦」，這是因為程式沒有數位簽章。確認檔案是從上面的下載頁取得後，按「其他資訊」→「仍要執行」。

## 開始使用

第一次開啟時會引導你選擇引擎、填入 API key，並實際試用一次。

<img src="docs/images/onboarding.png" alt="首次啟動引導：選擇翻譯引擎" width="600">

翻譯需要你自己的 API key，兩種引擎擇一即可，也可以都設定：

| 引擎 | 費用 | 取得 API key |
|---|---|---|
| **Gemini API** | 有免費額度，不需綁定帳單 | [Google AI Studio](https://aistudio.google.com/apikey) |
| **Cloud Translation API** | 每月前 50 萬字元免費，需綁定帳單 | [Google Cloud](https://console.cloud.google.com/apis/library/translate.googleapis.com) |

不確定選哪個的話，從 Gemini 開始最簡單。

### 翻譯

1. 選取文字，按住 `Ctrl` 連按兩次 `C`。也可以複製後按 `Ctrl+Alt+T`
2. 譯文出現在游標旁，按「複製」即可取用
3. 按 `Esc`、點擊彈窗外或切換視窗，彈窗就會收起

在彈窗中還可以切換語言與引擎、調整字體大小、修改原文重新翻譯，或釘選彈窗讓它留在畫面上。

關閉設定視窗後，程式仍在系統匣執行。要暫停翻譯或結束程式，請點系統匣圖示。

### 設定

| 翻譯引擎與用量 | 主題顏色 |
|---|---|
| ![設定視窗的翻譯引擎頁：API key 與本月用量](docs/images/settings-engines.png) | ![設定視窗的一般頁：預設色與自訂主題顏色](docs/images/settings-theme.png) |

畫面中的用量為示範資料。

## 更新

在設定的「關於」頁按「檢查更新」，有新版時按「立即更新」，程式會自動下載並重新啟動，設定與 API key 都會保留。

0.4.0 以前的版本沒有這個功能，請先到下載頁手動更新一次。

## 隱私

- 只有在你觸發翻譯時，文字才會直接傳送給所選的 Google 服務，不經過其他伺服器
- API key 存放在 Windows 憑證管理員，不會以明文寫入磁碟
- 使用 Gemini 免費額度時，Google 可能會將內容用於改進產品，請避免翻譯機密資料。詳見 [Gemini API 條款](https://ai.google.dev/gemini-api/terms)

## 顯示 Google 端的實際用量（選用）

不做這段設定也能正常翻譯。預設的用量由這台電腦估算；如果你在多台電腦使用，或同一個專案還有其他用途，可以改為顯示 Google 記錄的實際用量：

1. 在翻譯 API key 所屬的 Google Cloud 專案啟用 [Cloud Monitoring API](https://console.cloud.google.com/apis/library/monitoring.googleapis.com)
2. [建立服務帳號](https://console.cloud.google.com/iam-admin/serviceaccounts)，只授予「Monitoring Viewer」角色，再下載 JSON 金鑰
3. 在設定的「實際用量」頁選擇該檔案。匯入成功後可刪除下載的檔案

要一併顯示 Gemini 的用量，請在 Gemini API key 所屬的專案（可在 [AI Studio](https://aistudio.google.com/apikey) 查到）同樣啟用 Cloud Monitoring API，並授予該服務帳號「Monitoring Viewer」角色，再到同一頁填入專案 ID。

Google 的數字約晚 5 分鐘，這段期間以本機計數補上。

## 常見問題

**連按兩次 `C` 沒有反應？**
確認系統匣選單中的「啟用複製兩次翻譯」已勾選，兩次按鍵間隔要短（0.4 秒內）。仍無反應時，可以複製後改按 `Ctrl+Alt+T`。

**一次能翻譯多長的文字？**
最多 5000 字元，超過時彈窗會提示，請分段翻譯。

**彈窗出現時，其他程式的 `Esc` 沒有作用？**
彈窗顯示期間會用 `Esc` 來關閉彈窗，收起後即恢復。釘選彈窗時不會佔用。

**顯示今日額度已用完？**
Gemini 的免費額度每天重新計算，彈窗會顯示恢復的時間。急用時可以改用其他模型或 Cloud Translation API。

**如何確保不會被收費？**
在「翻譯引擎」頁設定用量上限，達到後就不再送出翻譯。用量是估算值，要完全確保請同時在 Google Cloud 的「配額」頁調低配額。

**解除安裝後，設定和 API key 還在嗎？**
會保留，方便日後重新安裝。想清除 API key，請在解除安裝前到「翻譯引擎」頁按「移除」。

遇到其他問題，歡迎到 [Issues](https://github.com/terrence03/mytranslator/issues) 回報。
