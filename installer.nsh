; Steps of Tapescript's own in the Windows installer, which mygo build
; includes (windows.installerInclude in mygo.json).
!include "nsDialogs.nsh"

LangString TS_UN_TITLE ${LANG_ENGLISH} "Uninstall Tapescript"
LangString TS_UN_TITLE ${LANG_SIMPCHINESE} "卸载 Tapescript"
LangString TS_UN_SUBTITLE ${LANG_ENGLISH} "Choose what to remove."
LangString TS_UN_SUBTITLE ${LANG_SIMPCHINESE} "选择要删除的内容。"
LangString TS_UN_DATA ${LANG_ENGLISH} "Also remove the downloaded models, transcripts, settings, dictation history and recordings"
LangString TS_UN_DATA ${LANG_SIMPCHINESE} "同时删除下载的模型、文稿、设置、听写历史和录音"

LangString TS_ELEVATED ${LANG_ENGLISH} "Tapescript is running as administrator and can't be closed from here. Quit it from its tray icon, then choose Retry."
LangString TS_ELEVATED ${LANG_SIMPCHINESE} "Tapescript 正以管理员身份运行，无法在此关闭。请通过托盘图标退出，然后点“重试”。"

; NSIS's Chinese pages ask for SimSun, which Windows 11 doesn't always
; have, and then show boxes. Microsoft YaHei UI comes with Windows.
SetFont /LANG=${LANG_SIMPCHINESE} "Microsoft YaHei UI" 9

Var RemoveData
Var RemoveDataBox

; Asks the user to quit a Tapescript that runs as administrator from
; $INSTDIR, which an installer without those rights can't close.
; TEMP(egoist/mygo): MyGo's CloseApp quits any other, but takes this one
; for not running, and the install stops at files that can't be written.
; Remove this, with its sections and string, once CloseApp tells the user.
!macro CheckElevated un
Function ${un}CheckElevated
  again:
  StrCpy $0 0
  next:
  ; Every MyGo app has a hidden window of this class.
  FindWindow $0 "MyGoApp" "" 0 $0
  StrCmp $0 0 done
  System::Call 'user32::GetWindowThreadProcessId(p r0, *i .r1)'
  System::Call 'kernel32::OpenProcess(i 0x1000, i 0, i r1) p .r2' ; PROCESS_QUERY_LIMITED_INFORMATION
  StrCmp $2 0 next
  StrCpy $3 ""
  System::Call 'kernel32::QueryFullProcessImageNameW(p r2, i 0, w .r3, *i ${NSIS_MAX_STRLEN})'
  System::Call 'kernel32::CloseHandle(p r2)'
  ${GetParent} $3 $3
  StrCmp $3 $INSTDIR 0 next
  ; WM_ENDSESSION, which CloseApp sends too, here of a session that goes on:
  ; the app ignores it, but Windows refuses to send it to one with more
  ; rights.
  System::Call 'user32::SendNotifyMessageW(p r0, i 0x16, p 0, p 0) i .r3 ?e'
  Pop $4
  ${If} $3 == 0
  ${AndIf} $4 == 5 ; ERROR_ACCESS_DENIED
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(TS_ELEVATED)" /SD IDCANCEL IDRETRY again
    SetErrorLevel 2
    Quit
  ${EndIf}
  Goto next
  done:
FunctionEnd
!macroend
!insertmacro CheckElevated ""
!insertmacro CheckElevated "un."

; These come before MyGo's own sections, and so run first. OwnFolder
; settles $INSTDIR.
Section
  Call OwnFolder
  Call CheckElevated
SectionEnd

Section "un.CheckElevated"
  Call un.CheckElevated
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
