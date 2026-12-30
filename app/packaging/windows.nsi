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
; La prima è quella usata quando il sistema ha un'altra lingua.
!insertmacro MUI_LANGUAGE "English"
!insertmacro MUI_LANGUAGE "Italian"
!define CHIAVE "Software\Microsoft\Windows\CurrentVersion\Uninstall\AccountFence"

Section
  SetOutPath "$INSTDIR"
  File "${SRC}\AccountFenceApp.exe"
  File "${SRC}\accountfence.exe"
  File "${SRC}\accountfence-vscode.exe"
  File "${SRC}\OFL.txt"
  File "${SRC}\LICENSE.txt"
  WriteUninstaller "$INSTDIR\uninstall.exe"
  CreateShortcut "$SMPROGRAMS\AccountFence.lnk" "$INSTDIR\AccountFenceApp.exe"
  WriteRegStr HKCU "${CHIAVE}" "DisplayName" "AccountFence"
  WriteRegStr HKCU "${CHIAVE}" "DisplayVersion" "${VERSIONE}"
  WriteRegStr HKCU "${CHIAVE}" "UninstallString" '"$INSTDIR\uninstall.exe"'
SectionEnd

; Profili, login e cronologia stanno in %LOCALAPPDATA%\AccountFence e non vengono toccati.
Section Uninstall
  Delete "$INSTDIR\AccountFenceApp.exe"
  ; VS Code non deve restare agganciato a un programma che non c'è più.
  ExecWait '"$INSTDIR\accountfence.exe" vscode scollega'
  Delete "$INSTDIR\accountfence.exe"
  Delete "$INSTDIR\accountfence-vscode.exe"
  Delete "$INSTDIR\OFL.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\AccountFence.lnk"
  DeleteRegKey HKCU "${CHIAVE}"
SectionEnd
