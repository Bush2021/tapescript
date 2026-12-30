; Steps of Tapescript's own in the Windows installer, which mygo build
; includes (windows.installerInclude in mygo.json).
!include "nsDialogs.nsh"

LangString TS_UN_TITLE ${LANG_ENGLISH} "Uninstall Tapescript"
LangString TS_UN_TITLE ${LANG_SIMPCHINESE} "卸载 Tapescript"
LangString TS_UN_SUBTITLE ${LANG_ENGLISH} "Choose what to remove."
LangString TS_UN_SUBTITLE ${LANG_SIMPCHINESE} "选择要删除的内容。"
LangString TS_UN_DATA ${LANG_ENGLISH} "Also remove the downloaded models, transcripts, settings, dictation history and recordings"
LangString TS_UN_DATA ${LANG_SIMPCHINESE} "同时删除下载的模型、文稿、设置、听写历史和录音"

LangString TS_CLOSING ${LANG_ENGLISH} "Closing Tapescript..."
LangString TS_CLOSING ${LANG_SIMPCHINESE} "正在关闭 Tapescript..."
LangString TS_ELEVATED ${LANG_ENGLISH} "Tapescript is running as administrator and can't be closed from here. Quit it from its tray icon, then choose Retry."
LangString TS_ELEVATED ${LANG_SIMPCHINESE} "Tapescript 正以管理员身份运行，无法在此关闭。请通过托盘图标退出，然后点“重试”。"

; NSIS's Chinese pages ask for SimSun, which Windows 11 doesn't always
; have, and then show boxes. Microsoft YaHei UI comes with Windows.
SetFont /LANG=${LANG_SIMPCHINESE} "Microsoft YaHei UI" 9

Var RemoveData
Var RemoveDataBox

; Has the Tapescript that runs from $INSTDIR quit as it does when Windows
; restarts: it saves its work and exits at once, also with no window open.
; One that hangs is ended after 15 s, longer than App.Close waits.
; TEMP(egoist/mygo): MyGo's own CloseApp only closes the window, which
; leaves Tapescript in the tray, then waits 10 s and ends it. It runs after
; this and finds nothing. Remove this, with its sections and strings, once
; CloseApp has a tray app quit.
!macro CloseTapescript un
Function ${un}CloseTapescript
  StrCpy $5 0 ; whether the user has agreed
  again:
  StrCpy $0 0
  next:
  ; Every MyGo app has a hidden window of this class.
  FindWindow $0 "MyGoApp" "" 0 $0
  StrCmp $0 0 done
  System::Call 'user32::GetWindowThreadProcessId(p r0, *i .r1)'
  ; SYNCHRONIZE | PROCESS_QUERY_LIMITED_INFORMATION
  System::Call 'kernel32::OpenProcess(i 0x101000, i 0, i r1) p .r2'
  StrCmp $2 0 next
  StrCpy $3 ""
  System::Call 'kernel32::QueryFullProcessImageNameW(p r2, i 0, w .r3, *i ${NSIS_MAX_STRLEN})'
  ${GetParent} $3 $3
  StrCmp $3 $INSTDIR found
  System::Call 'kernel32::CloseHandle(p r2)'
  Goto next

  found:
  StrCmp $5 1 close
  MessageBox MB_OKCANCEL|MB_ICONEXCLAMATION "$(MYGO_APP_RUNNING)" /SD IDOK IDOK close
  SetErrorLevel 1
  Quit
  close:
  StrCpy $5 1
  DetailPrint "$(TS_CLOSING)"
  ; WM_ENDSESSION with ENDSESSION_CLOSEAPP, as Restart Manager sends it.
  System::Call 'user32::SendNotifyMessageW(p r0, i 0x16, p 1, p 1) i .r3 ?e'
  Pop $4
  ${If} $3 == 0
  ${AndIf} $4 == 5 ; ERROR_ACCESS_DENIED
    System::Call 'kernel32::CloseHandle(p r2)'
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(TS_ELEVATED)" /SD IDCANCEL IDRETRY again
    SetErrorLevel 2
    Quit
  ${EndIf}
  System::Call 'kernel32::WaitForSingleObject(p r2, i 15000) i .r3'
  ${If} $3 <> 0
    System::Call 'kernel32::OpenProcess(i 1, i 0, i r1) p .r4' ; PROCESS_TERMINATE
    System::Call 'kernel32::TerminateProcess(p r4, i 1)'
    System::Call 'kernel32::CloseHandle(p r4)'
    System::Call 'kernel32::WaitForSingleObject(p r2, i 5000)'
  ${EndIf}
  System::Call 'kernel32::CloseHandle(p r2)'
  done:
FunctionEnd
!macroend
!insertmacro CloseTapescript ""
!insertmacro CloseTapescript "un."

; These come before MyGo's own sections, and so run first. OwnFolder
; settles $INSTDIR.
Section
  Call OwnFolder
  Call CloseTapescript
SectionEnd

Section "un.Close"
  Call un.CloseTapescript
SectionEnd

; The page that offers to remove what the app keeps outside its folder:
; the models it downloaded, which take gigabytes, its settings, logs,
; dictation history and recordings. Models in a folder the user chose
; stay, as other programs may use them.
!macro customUnPage
  !insertmacro MUI_HEADER_TEXT "$(TS_UN_TITLE)" "$(TS_UN_SUBTITLE)"
  nsDialogs::Create 1018
  Pop $0
  ${NSD_CreateCheckbox} 0 0 100% 12u "$(TS_UN_DATA)"
  Pop $RemoveDataBox
  nsDialogs::Show
!macroend

!macro customUnPageLeave
  ${NSD_GetState} $RemoveDataBox $RemoveData
!macroend

!macro customUnInstall
  ; The Send to menu's shortcut, unless it opens a copy elsewhere.
  System::Call 'kernel32::SetEnvironmentVariable(t "TS_DIR", t "$INSTDIR\")'
  nsExec::Exec `powershell -NoProfile -NonInteractive -Command "$$dir = [Environment]::GetFolderPath('SendTo'); $$item = (New-Object -ComObject Shell.Application).Namespace($$dir).ParseName('Tapescript.lnk'); if ($$item -and $$item.GetLink.Path.StartsWith($$env:TS_DIR, 'OrdinalIgnoreCase')) { Remove-Item -LiteralPath $$item.Path }"`
  Pop $0
  ${If} $RemoveData == ${BST_CHECKED}
    RMDir /r "$APPDATA\Tapescript"
  ${EndIf}
!macroend
