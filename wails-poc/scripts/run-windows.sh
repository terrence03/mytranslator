#!/usr/bin/env bash
# 在 WSL 交叉編譯 Windows 版並直接在 Windows 桌面啟動。
#   scripts/run-windows.sh        正式模式（前端內嵌進 exe）
#   scripts/run-windows.sh --dev  開發模式：exe 載入 WSL 裡的 Vite 開發伺服器（前端熱更新）
set -euo pipefail
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd "$(dirname "$0")/.."

DEV=false
[[ "${1:-}" == "--dev" ]] && DEV=true
APP=MyTranslatorPOC
WIN_HOME=$(wslpath "$(cmd.exe /c 'echo %USERPROFILE%' 2>/dev/null | tr -d '\r')")
DEST="$WIN_HOME/$APP"

echo "==> 產生前端綁定"
GOOS=windows wails3 generate bindings -clean=true -ts -i -d frontend/bindings >/dev/null

if $DEV; then
  TAGS=(); LDFLAGS=""
else
  echo "==> 建置前端"
  pnpm --dir frontend build >/dev/null
  TAGS=(-tags production); LDFLAGS="-w -s -H windowsgui"
fi

echo "==> 產生 Windows 資源（圖示、manifest）"
(cd build && wails3 generate syso -arch amd64 -icon windows/icon.ico \
  -manifest windows/wails.exe.manifest -info windows/info.json \
  -out ../wails_windows_amd64.syso >/dev/null)
trap 'rm -f wails_windows_amd64.syso' EXIT

echo "==> 交叉編譯 $APP.exe"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build "${TAGS[@]}" -trimpath -buildvcs=false \
  -ldflags "$LDFLAGS" -o "bin/$APP.exe" .

echo "==> 複製到 $DEST 並重新啟動"
(cd /mnt/c && taskkill.exe /IM "$APP.exe" /F >/dev/null 2>&1) || true
sleep 0.5
mkdir -p "$DEST"
cp "bin/$APP.exe" "$DEST/"
WIN_EXE=$(wslpath -w "$DEST/$APP.exe")

if $DEV; then
  # Vite 開發伺服器跑在 WSL，Windows 透過 localhost 轉送連得到
  if ! curl -fs -o /dev/null http://127.0.0.1:9245/; then
    echo "請先在另一個終端機執行：pnpm --dir wails-poc/frontend dev" >&2
    exit 1
  fi
  export FRONTEND_DEVSERVER_URL=http://localhost:9245
  export WSLENV="${WSLENV:+$WSLENV:}FRONTEND_DEVSERVER_URL"
fi
# 用 Start-Process 啟動：cmd.exe start 會讓新程式繼承管線，呼叫端會一直等不到結束
WIN_DIR=$(wslpath -w "$DEST")
(cd /mnt/c && powershell.exe -NoProfile -Command \
  "Start-Process -FilePath '$WIN_EXE' -WorkingDirectory '$WIN_DIR'" </dev/null)
ls -lh "bin/$APP.exe" | awk '{print "    exe 大小：" $5}'
echo "完成。系統匣會出現 MyTranslator POC 圖示。"
