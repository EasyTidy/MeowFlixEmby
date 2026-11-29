; MeowFlixEmby Windows installer (NSIS 3, Unicode). Per-user, no admin.
;
; Build (from the staged release layout, i.e. the extracted release .zip):
;   makensis -DVERSION=v1.2.3 -DNUMVERSION=1.2.3.0 -DARCH=amd64 \
;            -DSRCDIR=/path/to/stage -DOUTFILE=/path/to/meowflix_v1.2.3_windows_amd64_setup.exe \
;            packaging/windows/meowflix.nsi
;
; SRCDIR must contain: meowflix.exe, meowflix.example.yaml, meowflix.ico,
; README.md, CHANGELOG.md, 新手入门指南.md, Getting-Started-Windows.md,
; the *.bat shims and deploy/windows/ (the same
; layout as the release .zip, so the double-click .bat flow keeps working).
;
; Installs to %LOCALAPPDATA%\Programs\MeowFlixEmby: the config lives next to
; the exe and the settings page writes it, which Program Files would forbid.

Unicode true
ManifestDPIAware true
RequestExecutionLevel user
SetCompressor /SOLID lzma

!ifndef VERSION
  !define VERSION "v0.0.0"
!endif
!ifndef NUMVERSION
  !define NUMVERSION "0.0.0.0"
!endif
!ifndef ARCH
  !define ARCH "amd64"
!endif
!ifndef SRCDIR
  !error "pass -DSRCDIR=<staged release dir>"
!endif
!ifndef OUTFILE
  !define OUTFILE "meowflix_${VERSION}_windows_${ARCH}_setup.exe"
!endif

!define APPNAME     "MeowFlixEmby"
!define PUBLISHER   "EasyTidy"
!define UNINST_KEY  "Software\Microsoft\Windows\CurrentVersion\Uninstall\${APPNAME}"
!define RUN_KEY     "Software\Microsoft\Windows\CurrentVersion\Run"
!define SERVICE_KEY "SYSTEM\CurrentControlSet\Services\${APPNAME}"

Name "${APPNAME} ${VERSION}"
OutFile "${OUTFILE}"
InstallDir "$LOCALAPPDATA\Programs\${APPNAME}"
InstallDirRegKey HKCU "Software\${APPNAME}" "InstallDir"
BrandingText "${APPNAME} ${VERSION} (${ARCH})"

VIProductVersion "${NUMVERSION}"
VIAddVersionKey /LANG=2052 "ProductName" "${APPNAME}"
VIAddVersionKey /LANG=2052 "CompanyName" "${PUBLISHER}"
VIAddVersionKey /LANG=2052 "FileDescription" "${APPNAME} 安装程序"
VIAddVersionKey /LANG=2052 "FileVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "ProductVersion" "${VERSION}"
VIAddVersionKey /LANG=2052 "LegalCopyright" "MIT License"

!include "MUI2.nsh"
!include "LogicLib.nsh"

!define MUI_ICON   "${SRCDIR}/meowflix.ico"
!define MUI_UNICON "${SRCDIR}/meowflix.ico"
!define MUI_ABORTWARNING
!define MUI_COMPONENTSPAGE_NODESC

!define MUI_FINISHPAGE_RUN "$INSTDIR\meowflix.exe"
!define MUI_FINISHPAGE_RUN_TEXT "启动 MeowFlixEmby 并打开设置"
!define MUI_FINISHPAGE_SHOWREADME ""
!define MUI_FINISHPAGE_SHOWREADME_NOTCHECKED
!define MUI_FINISHPAGE_SHOWREADME_TEXT "打开安装目录"
!define MUI_FINISHPAGE_SHOWREADME_FUNCTION OpenInstallDir

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "SimpChinese"

; ---------------------------------------------------------------------------
; A running meowflix.exe (console, autostart or service) locks the file.
; Offer to stop only the process started from this install directory; never
; kill other meowflix.exe copies.
; ---------------------------------------------------------------------------
!macro WaitUntilNotRunning UN
Function ${UN}WaitUntilNotRunning
  IfFileExists "$INSTDIR\meowflix.exe" 0 done
  retry:
    ClearErrors
    FileOpen $0 "$INSTDIR\meowflix.exe" a
    IfErrors locked
    FileClose $0
    Goto done
  locked:
    MessageBox MB_YESNO|MB_ICONQUESTION "MeowFlixEmby 正在运行（$INSTDIR\meowflix.exe）。$\r$\n$\r$\n是否结束它并继续？$\r$\n（选「否」可以先自己从托盘菜单退出，然后重试）" IDYES kill
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "请先退出 MeowFlixEmby，然后点「重试」。" IDRETRY retry
    Abort
  kill:
    ; Match on the full image path so other installations are left alone.
    nsExec::Exec `powershell.exe -NoProfile -NonInteractive -Command "Get-Process -Name meowflix -ErrorAction SilentlyContinue | Where-Object { $$_.Path -eq $$env:MF_EXE } | Stop-Process -Force"`
    Pop $0
    Sleep 1000
    ClearErrors
    FileOpen $0 "$INSTDIR\meowflix.exe" a
    IfErrors 0 +3
      MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "无法结束 MeowFlixEmby。如果它以 Windows 服务运行，请先停止服务（需要管理员），然后点「重试」。" IDRETRY retry
      Abort
    FileClose $0
  done:
FunctionEnd
!macroend
!insertmacro WaitUntilNotRunning ""
!insertmacro WaitUntilNotRunning "un."

Function .onInit
  ; nsExec children inherit the environment: pass the path without quoting it
  ; into the PowerShell command line.
  System::Call 'kernel32::SetEnvironmentVariable(t "MF_EXE", t "$INSTDIR\meowflix.exe")'
FunctionEnd

Function .onVerifyInstDir
  System::Call 'kernel32::SetEnvironmentVariable(t "MF_EXE", t "$INSTDIR\meowflix.exe")'
FunctionEnd

Function un.onInit
  System::Call 'kernel32::SetEnvironmentVariable(t "MF_EXE", t "$INSTDIR\meowflix.exe")'
FunctionEnd

Function OpenInstallDir
  ExecShell "open" "$INSTDIR"
FunctionEnd

; ---------------------------------------------------------------------------
; Sections
; ---------------------------------------------------------------------------
Section "MeowFlixEmby（必需）" SecMain
  SectionIn RO
  Call WaitUntilNotRunning

  SetOutPath "$INSTDIR"
  File "${SRCDIR}/meowflix.exe"
  File "${SRCDIR}/meowflix.example.yaml"
  File "${SRCDIR}/meowflix.ico"
  File "${SRCDIR}/README.md"
  File "${SRCDIR}/CHANGELOG.md"
  File "${SRCDIR}/新手入门指南.md"
  File "${SRCDIR}/Getting-Started-Windows.md"
  File "${SRCDIR}/*.bat"
  SetOutPath "$INSTDIR\deploy\windows"
  File "${SRCDIR}/deploy/windows/*.bat"
  File "${SRCDIR}/deploy/windows/*.ps1"
  SetOutPath "$INSTDIR"
  ; meowflix.yaml is never shipped, so an existing config is never touched.
  ; Remove the updater's leftover backup of a previous version, if any.
  Delete "$INSTDIR\meowflix.exe.old"

  WriteUninstaller "$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "Software\${APPNAME}" "InstallDir" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayName" "${APPNAME}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${UNINST_KEY}" "Publisher" "${PUBLISHER}"
  WriteRegStr HKCU "${UNINST_KEY}" "DisplayIcon" "$INSTDIR\meowflix.ico"
  WriteRegStr HKCU "${UNINST_KEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKCU "${UNINST_KEY}" "URLInfoAbout" "https://github.com/EasyTidy/MeowFlixEmby"
  WriteRegStr HKCU "${UNINST_KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKCU "${UNINST_KEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoModify" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "NoRepair" 1
  WriteRegDWORD HKCU "${UNINST_KEY}" "EstimatedSize" 20480

  ; Start menu: meowflix.exe with no arguments opens the settings page and
  ; starts MeowFlixEmby first if it is not running.
  CreateDirectory "$SMPROGRAMS\${APPNAME}"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk" "$INSTDIR\meowflix.exe" "" "$INSTDIR\meowflix.ico" 0
  CreateShortcut "$SMPROGRAMS\${APPNAME}\新手入门指南.lnk" "$INSTDIR\新手入门指南.md"
  CreateShortcut "$SMPROGRAMS\${APPNAME}\卸载 ${APPNAME}.lnk" "$INSTDIR\uninstall.exe"
SectionEnd

Section "桌面快捷方式" SecDesktop
  ; Same name as the shortcut the settings page creates, so they replace
  ; each other instead of piling up.
  CreateShortcut "$DESKTOP\${APPNAME}.lnk" "$INSTDIR\meowflix.exe" "" "$INSTDIR\meowflix.ico" 0
SectionEnd

; ---------------------------------------------------------------------------
; Uninstaller
; ---------------------------------------------------------------------------
Section "Uninstall"
  ReadRegStr $1 HKLM "${SERVICE_KEY}" "ImagePath"
  ${If} $1 != ""
    MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "检测到已安装 Windows 服务「${APPNAME}」，卸载程序无法移除它（需要管理员权限）。$\r$\n$\r$\n请先在设置页的「运行方式」中卸载服务，或以管理员身份运行：$\r$\n  meowflix.exe -service uninstall$\r$\n$\r$\n仍要继续卸载其余文件吗？" IDOK +2
    Abort
  ${EndIf}

  Call un.WaitUntilNotRunning

  ; Login autostart (setup-autostart.ps1 / settings page) and its launcher.
  DeleteRegValue HKCU "${RUN_KEY}" "${APPNAME}"
  Delete "$LOCALAPPDATA\${APPNAME}\meowflix-autostart.vbs"
  Delete "$LOCALAPPDATA\${APPNAME}\meowflix.ico"
  RMDir "$LOCALAPPDATA\${APPNAME}"

  Delete "$DESKTOP\${APPNAME}.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\${APPNAME}.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\新手入门指南.lnk"
  Delete "$SMPROGRAMS\${APPNAME}\卸载 ${APPNAME}.lnk"
  RMDir "$SMPROGRAMS\${APPNAME}"

  Delete "$INSTDIR\meowflix.exe"
  Delete "$INSTDIR\meowflix.exe.old"
  Delete "$INSTDIR\meowflix.exe.new"
  Delete "$INSTDIR\meowflix.example.yaml"
  Delete "$INSTDIR\meowflix.ico"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\CHANGELOG.md"
  Delete "$INSTDIR\新手入门指南.md"
  Delete "$INSTDIR\Getting-Started-Windows.md"
  Delete "$INSTDIR\*.bat"
  Delete "$INSTDIR\.meowflix-instance.json"
  RMDir /r "$INSTDIR\deploy"
  Delete "$INSTDIR\uninstall.exe"

  DeleteRegKey HKCU "${UNINST_KEY}"
  DeleteRegKey HKCU "Software\${APPNAME}"

  ; meowflix.yaml, logs and .meowflix-device-id are user data: keep them.
  RMDir "$INSTDIR"
  IfFileExists "$INSTDIR\*.*" 0 +2
    MessageBox MB_OK|MB_ICONINFORMATION "已保留你的配置文件、日志和设备 ID：$\r$\n$INSTDIR$\r$\n$\r$\n不再需要时可以手动删除这个文件夹。"
SectionEnd
