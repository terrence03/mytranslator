package platform

// AutostartArg 附在開機啟動的命令列，讓程式只留在系統匣、不顯示設定視窗。
// 安裝程式（build/windows/installer.nsi）寫入的項目需與此一致。
const AutostartArg = "--autostart"

func autostartCommand(exe string) string { return `"` + exe + `" ` + AutostartArg }
