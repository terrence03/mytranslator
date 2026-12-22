; MyTranslator 安裝程式（每位使用者安裝，不需系統管理員權限）
;
;   makensis -DVERSION=0.2.0 -DEXE=../../bin/MyTranslator.exe \
;            -DOUTFILE=../../bin/MyTranslator-0.2.0-setup.exe build/windows/installer.nsi
;
; 安裝位置、解除安裝登錄機碼、捷徑名稱都與 Tauri 版的 NSIS 安裝程式相同，
; 從 Tauri 版升級時會原地覆蓋。設定與 API key 存在別處（%APPDATA% 與
; 憑證管理員），升級與解除安裝都不會動到。

Unicode true
SetCompressor /SOLID lzma
ManifestDPIAware true
RequestExecutionLevel user

!ifndef VERSION
  !error "請以 -DVERSION=x.y.z 指定版本"
!endif
!ifndef EXE
  !error "請以 -DEXE=<path> 指定 MyTranslator.exe"
!endif
!ifndef OUTFILE
  !define OUTFILE "MyTranslator-${VERSION}-setup.exe"
!endif

!define PRODUCT "MyTranslator"
!define PUBLISHER "chienhua"
!define UNINST_KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\${PRODUCT}"
!define RUN_KEY "Software\Microsoft\Windows\CurrentVersion\Run"

Name "${PRODUCT}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\${PRODUCT}"

VIProductVersion "${VERSION}.0"
VIFileVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "${PRODUCT}"
VIAddVersionKey "CompanyName" "${PUBLISHER}"
VIAddVersionKey "FileDescription" "${PRODUCT} Installer"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "© ${PUBLISHER}"

!include "MUI2.nsh"
!define MUI_ICON "icon.ico"
!define MUI_UNICON "icon.ico"
!define MUI_ABORTWARNING
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT}.exe"
!define MUI_FINISHPAGE_RUN_TEXT "啟動 ${PRODUCT}"

!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_LANGUAGE "TradChinese"

Section "Install"
  ; 結束執行中的舊版（含 Tauri 版），才能覆寫 exe
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM ${PRODUCT}.exe /F'
  Sleep 800

  SetOutPath "$INSTDIR"
  File "/oname=${PRODUCT}.exe" "${EXE}"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\${PRODUCT}.lnk" "$INSTDIR\${PRODUCT}.exe"

  ; 已開啟開機自動啟動時，把路徑更新為這次安裝的位置
  ; （--autostart 與 internal/platform/autostart.go 一致）
  ReadRegStr $0 HKCU "${RUN_KEY}" "${PRODUCT}"
  StrCmp $0 "" +2
    WriteRegStr HKCU "${RUN_KEY}" "${PRODUCT}" '"$INSTDIR\${PRODUCT}.exe" --autostart'

  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${PRODUCT}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\${PRODUCT}.exe"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
SectionEnd

Section "Uninstall"
  nsExec::Exec '"$SYSDIR\taskkill.exe" /IM ${PRODUCT}.exe /F'
  Sleep 800

  Delete "$INSTDIR\${PRODUCT}.exe"
  Delete "$INSTDIR\${PRODUCT}.exe.old" ; 程式內更新留下的檔案
  Delete "$INSTDIR\${PRODUCT}.exe.new"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\${PRODUCT}.lnk"
  Delete "$DESKTOP\${PRODUCT}.lnk"

  DeleteRegValue HKCU "${RUN_KEY}" "${PRODUCT}"
  DeleteRegKey HKCU "${UNINST_KEY}"
SectionEnd
