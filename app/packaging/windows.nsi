Unicode true
Name "AccountFence"
OutFile "${OUT}"
RequestExecutionLevel user
InstallDir "$LOCALAPPDATA\Programs\AccountFence"
!include MUI2.nsh
!insertmacro MUI_PAGE_INSTFILES
!define MUI_FINISHPAGE_RUN "$INSTDIR\AccountFenceApp.exe"
!insertmacro MUI_PAGE_FINISH
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
; The first one is used when the system has another language.
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
LangString InUse ${LANG_ENGLISH} "Close Claude, VS Code and the AccountFence window, then press Retry."
LangString InUse ${LANG_ITALIAN} "Chiudi Claude, VS Code e la finestra di AccountFence, poi premi Riprova."
LangString Connected ${LANG_ENGLISH} "VS Code could not be disconnected. Remove the line claudeCode.claudeProcessWrapper from its settings."
LangString Connected ${LANG_ITALIAN} "Non è stato possibile scollegare VS Code. Togli la riga claudeCode.claudeProcessWrapper dalle sue impostazioni."
; Without this, a file in use could be skipped: the setup would say it is done and the old guard stay.
AllowSkipFiles off
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\AccountFence"

; A running program cannot be overwritten, but it can be renamed: what is open goes on with the old one,
; which the next setup deletes.
!macro Program NAME
  GetTempFileName $0 "$INSTDIR"
  Delete $0
  Rename "$INSTDIR\${NAME}" $0
  File "${SRC}\${NAME}"
  Delete $0
!macroend

; Goes to busy if the program is running.
!macro Closed NAME
  ClearErrors
  FileOpen $0 "$INSTDIR\${NAME}" a
  IfErrors busy
  FileClose $0
!macroend

Section
  SetOutPath "$INSTDIR"
  Delete "$INSTDIR\ns*.tmp"
  !insertmacro Program AccountFenceApp.exe
  !insertmacro Program accountfence.exe
  !insertmacro Program accountfence-vscode.exe
  File "${SRC}\OFL.txt"
  File "${SRC}\LICENSE.txt"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\AccountFence.lnk" "$INSTDIR\AccountFenceApp.exe"
  WriteRegStr HKCU "${KEY}" "DisplayName" "AccountFence"
  WriteRegStr HKCU "${KEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKCU "${KEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
SectionEnd

; Profiles, logins and history live in %LOCALAPPDATA%\AccountFence and are left alone.
Section Uninstall
  ; With Claude open it would stop halfway: this is asked before anything is removed.
  check:
  !insertmacro Closed AccountFenceApp.exe
  !insertmacro Closed accountfence.exe
  !insertmacro Closed accountfence-vscode.exe
  Goto closed
  busy:
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(InUse)" /SD IDCANCEL IDRETRY check
    SetErrorLevel 2
    Quit
  closed:
  ; VS Code must not stay tied to a program that is gone.
  ExecWait '"$INSTDIR\accountfence.exe" vscode disconnect' $0
  StrCmp $0 0 +2
    MessageBox MB_OK|MB_ICONEXCLAMATION "$(Connected)" /SD IDOK
  ; A running program cannot be deleted: it would stay here without its uninstaller.
  again:
  ClearErrors
  Delete "$INSTDIR\AccountFenceApp.exe"
  Delete "$INSTDIR\accountfence.exe"
  Delete "$INSTDIR\accountfence-vscode.exe"
  IfErrors 0 gone
    MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "$(InUse)" /SD IDCANCEL IDRETRY again
    Abort
  gone:
  Delete "$INSTDIR\ns*.tmp"
  Delete "$INSTDIR\OFL.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\AccountFence.lnk"
  DeleteRegKey HKCU "${KEY}"
SectionEnd
