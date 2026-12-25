; Steps of Tapescript's own in the Windows installer, which mygo build
; includes (windows.installerInclude in mygo.json).
!include "nsDialogs.nsh"

LangString TS_UN_TITLE ${LANG_ENGLISH} "Uninstall Tapescript"
LangString TS_UN_TITLE ${LANG_SIMPCHINESE} "卸载 Tapescript"
LangString TS_UN_SUBTITLE ${LANG_ENGLISH} "Choose what to remove."
LangString TS_UN_SUBTITLE ${LANG_SIMPCHINESE} "选择要删除的内容。"
LangString TS_UN_DATA ${LANG_ENGLISH} "Also remove the downloaded models, transcripts, settings, dictation history and recordings"
LangString TS_UN_DATA ${LANG_SIMPCHINESE} "同时删除下载的模型、文稿、设置、听写历史和录音"

; NSIS's Chinese pages ask for SimSun, which Windows 11 doesn't always
; have, and then show boxes. Microsoft YaHei UI comes with Windows.
SetFont /LANG=${LANG_SIMPCHINESE} "Microsoft YaHei UI" 9

Var RemoveData
Var RemoveDataBox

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
