#!/usr/bin/env bash
# 在 WSL 交叉編譯 Windows 版並直接在 Windows 桌面啟動。
#   scripts/run-windows.sh          正式模式（前端內嵌進 exe）
#   scripts/run-windows.sh --dev    開發模式：exe 載入 WSL 裡的 Vite 開發伺服器（前端熱更新）
#   scripts/run-windows.sh --build  只建置 bin/MyTranslator.exe，不複製也不啟動
set -euo pipefail
export PATH="$HOME/.local/go/bin:$HOME/go/bin:$PATH"
cd "$(dirname "$0")/.."

MODE=${1:-}
APP=MyTranslator
VERSION=$(node -p 'require("./package.json").version')

echo "==> 產生前端綁定"
GOOS=windows wails3 generate bindings -clean=true -ts -i -d bindings . >/dev/null

if [[ "$MODE" == "--dev" ]]; then
  TAGS=(); LDFLAGS="-X main.version=$VERSION"
  mkdir -p dist && [[ -e dist/index.html ]] || echo '<!doctype html>' > dist/index.html
else
  echo "==> 建置前端"
  pnpm build >/dev/null
  TAGS=(-tags production); LDFLAGS="-w -s -H windowsgui -X main.version=$VERSION"
fi

echo "==> 產生 Windows 資源（圖示、manifest、版本資訊）"
sed "s/\"0\.0\.0\"/\"$VERSION\"/g" build/windows/info.json > build/windows/info.gen.json
(cd build && wails3 generate syso -arch amd64 -icon windows/icon.ico \
  -manifest windows/wails.exe.manifest -info windows/info.gen.json \
  -out ../wails_windows_amd64.syso >/dev/null)
trap 'rm -f wails_windows_amd64.syso build/windows/info.gen.json' EXIT

echo "==> 交叉編譯 $APP.exe v$VERSION"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build "${TAGS[@]}" -trimpath -buildvcs=false \
  -ldflags "$LDFLAGS" -o "bin/$APP.exe" .
ls -lh "bin/$APP.exe" | awk '{print "    exe 大小：" $5}'
[[ "$MODE" == "--build" ]] && exit 0

WIN_HOME=$(wslpath "$(cd /mnt/c && cmd.exe /c 'echo %USERPROFILE%' 2>/dev/null | tr -d '\r')")
DEST="$WIN_HOME/${APP}Dev"
echo "==> 複製到 $DEST 並重新啟動"
(cd /mnt/c && taskkill.exe /IM "$APP.exe" /F >/dev/null 2>&1) || true
sleep 0.5
mkdir -p "$DEST"
cp "bin/$APP.exe" "$DEST/"
WIN_EXE=$(wslpath -w "$DEST/$APP.exe")
WIN_DIR=$(wslpath -w "$DEST")

if [[ "$MODE" == "--dev" ]]; then
  # Vite 開發伺服器跑在 WSL，Windows 透過 localhost 轉送連得到
  if ! curl -fs -o /dev/null http://127.0.0.1:9245/; then
    echo "請先在另一個終端機執行：pnpm dev" >&2
    exit 1
  fi
  export FRONTEND_DEVSERVER_URL=http://localhost:9245
  export WSLENV="${WSLENV:+$WSLENV:}FRONTEND_DEVSERVER_URL"
fi
# 用 Start-Process 啟動：cmd.exe start 會讓新程式繼承管線，呼叫端會一直等不到結束
(cd /mnt/c && powershell.exe -NoProfile -Command \
  "Start-Process -FilePath '$WIN_EXE' -WorkingDirectory '$WIN_DIR'" </dev/null)
echo "完成。系統匣會出現 MyTranslator 圖示。"
