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
!define KEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\AccountFence"

Section
  SetOutPath "$INSTDIR"
  File "${SRC}\AccountFenceApp.exe"
  File "${SRC}\accountfence.exe"
  File "${SRC}\accountfence-vscode.exe"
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
  Delete "$INSTDIR\AccountFenceApp.exe"
  ; VS Code must not stay tied to a program that is gone.
  ExecWait '"$INSTDIR\accountfence.exe" vscode disconnect'
  Delete "$INSTDIR\accountfence.exe"
  Delete "$INSTDIR\accountfence-vscode.exe"
  Delete "$INSTDIR\OFL.txt"
  Delete "$INSTDIR\LICENSE.txt"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"
  Delete "$SMPROGRAMS\AccountFence.lnk"
  DeleteRegKey HKCU "${KEY}"
SectionEnd
