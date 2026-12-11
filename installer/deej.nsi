; deej installer - build with: makensis -DVERSION=x.y.z installer/deej.nsi
; expects build/deej.exe (see installer/build-installer.sh)

Unicode true
ManifestDPIAware true

!ifndef VERSION
  !define VERSION "0.0.0"
!endif

!define APPNAME "deej nuts"
!define UNINSTKEY "Software\Microsoft\Windows\CurrentVersion\Uninstall\deej"
!define RUNKEY "Software\Microsoft\Windows\CurrentVersion\Run"

!include "MUI2.nsh"
!include "x64.nsh"
!include "LogicLib.nsh"
!include "FileFunc.nsh"

Name "${APPNAME}"
OutFile "..\build\deej-setup-${VERSION}.exe"
InstallDir "$PROGRAMFILES64\deej"
InstallDirRegKey HKLM "${UNINSTKEY}" "InstallLocation"
RequestExecutionLevel admin
SetCompressor /SOLID lzma
BrandingText "deej nuts ${VERSION}"

VIProductVersion "${VERSION}.0"
VIAddVersionKey "ProductName" "deej nuts"
VIAddVersionKey "FileDescription" "deej installer"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "MIT License"

!define MUI_ICON "..\pkg\deej\assets\logo.ico"
!define MUI_UNICON "..\pkg\deej\assets\logo.ico"
!define MUI_ABORTWARNING

!define MUI_WELCOMEPAGE_TEXT "This will install deej on your computer.$\r$\n$\r$\ndeej turns your Arduino sliders into a volume mixer. After installing, right-click the deej icon in the system tray and open Settings to pick your COM port and the apps for each slider.$\r$\n$\r$\nYour settings are kept in your user folder (%APPDATA%\deej), so updating or reinstalling keeps them."
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Start deej now"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchDeej

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!define MUI_UNCOMPONENTSPAGE_TEXT_TOP "deej will be removed from this computer. Tick the box below for a completely clean uninstall."
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_COMPONENTS
!insertmacro MUI_UNPAGE_INSTFILES

!insertmacro MUI_LANGUAGE "English"

Function .onInit
  ${IfNot} ${RunningX64}
    MessageBox MB_ICONSTOP "deej needs 64-bit Windows."
    Abort
  ${EndIf}
  SetRegView 64
FunctionEnd

Function un.onInit
  SetRegView 64
FunctionEnd

; deej can't be replaced while it's running
!macro StopDeej
  nsExec::Exec 'taskkill /IM deej.exe /F'
  Pop $0
  Sleep 800
!macroend

Section "deej" SecMain
  SectionIn RO
  !insertmacro StopDeej

  SetOutPath "$INSTDIR"
  File "..\build\deej.exe"
  File "..\LICENSE"
  File /oname=README.md "..\README.md"
  ; standalone icons: full (16-256 px) and mini (16/32 px); shortcuts and Apps list use deej.ico
  File /oname=deej.ico "..\pkg\deej\assets\logo.ico"
  File /oname=deej-small.ico "..\pkg\deej\assets\logo-small.ico"

  ; tells deej to keep config.yaml and logs in %APPDATA%\deej instead of Program Files
  FileOpen $0 "$INSTDIR\deej-installed" w
  FileWrite $0 "installed by deej-setup ${VERSION}"
  FileClose $0

  ; start menu, for every user
  SetShellVarContext all
  CreateDirectory "$SMPROGRAMS\deej"
  CreateShortcut "$SMPROGRAMS\deej\deej.lnk" "$INSTDIR\deej.exe" "" "$INSTDIR\deej.ico" 0
  CreateShortcut "$SMPROGRAMS\deej\deej Settings.lnk" "$INSTDIR\deej.exe" "--settings" "$INSTDIR\deej.ico" 0
  CreateShortcut "$SMPROGRAMS\deej\Uninstall deej.lnk" "$INSTDIR\uninstall.exe"
  SetShellVarContext current

  WriteUninstaller "$INSTDIR\uninstall.exe"

  ; apps & features entry
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayName" "deej nuts"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayVersion" "${VERSION}"
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "deej (community build)"
  WriteRegStr HKLM "${UNINSTKEY}" "DisplayIcon" "$INSTDIR\deej.ico"
  WriteRegStr HKLM "${UNINSTKEY}" "InstallLocation" "$INSTDIR"
  WriteRegStr HKLM "${UNINSTKEY}" "UninstallString" '"$INSTDIR\uninstall.exe"'
  WriteRegStr HKLM "${UNINSTKEY}" "QuietUninstallString" '"$INSTDIR\uninstall.exe" /S'
  WriteRegStr HKLM "${UNINSTKEY}" "URLInfoAbout" "https://github.com/MaceUmbrella/deejnuts"
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoModify" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "NoRepair" 1
  WriteRegDWORD HKLM "${UNINSTKEY}" "EstimatedSize" 15000
SectionEnd

Section "Start deej with Windows" SecAutostart
  ; silent installs are updates: keep whatever the user chose in deej's settings
  IfSilent autostart_done
  ; the Run entry has to be written by deej itself, as the signed-in user (this installer runs as
  ; admin, which can be a different account). this marker makes deej turn it on at its first start
  FileOpen $0 "$INSTDIR\enable-autostart" w
  FileWrite $0 "1"
  FileClose $0
  autostart_done:
SectionEnd

Section /o "Desktop shortcut" SecDesktop
  IfSilent desktop_done
  SetShellVarContext all
  CreateShortcut "$DESKTOP\deej Settings.lnk" "$INSTDIR\deej.exe" "--settings" "$INSTDIR\deej.ico" 0
  SetShellVarContext current
  desktop_done:
SectionEnd

; updates from deej's settings run "deej-setup.exe /S /RELAUNCH": start deej again once installed
Section "-Relaunch"
  IfSilent 0 relaunch_done
  ${GetParameters} $R0
  ClearErrors
  ${GetOptions} $R0 "/RELAUNCH" $R1
  IfErrors relaunch_done
  Call LaunchDeej
  relaunch_done:
SectionEnd

!insertmacro MUI_FUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecMain} "deej itself, Start Menu shortcuts and an uninstaller."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecAutostart} "Run deej in the tray when you sign in. You can change this later in deej's settings."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecDesktop} "A desktop shortcut that opens deej's settings."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; start deej as the signed-in user, not as admin. explorer.exe hands it to the user's shell
Function LaunchDeej
  Exec '"$WINDIR\explorer.exe" "$INSTDIR\deej.exe"'
FunctionEnd

Section "-un.deej" SecUnMain
  !insertmacro StopDeej

  Delete "$INSTDIR\deej.exe"
  Delete "$INSTDIR\LICENSE"
  Delete "$INSTDIR\README.md"
  Delete "$INSTDIR\deej.ico"
  Delete "$INSTDIR\deej-small.ico"
  Delete "$INSTDIR\deej-installed"
  Delete "$INSTDIR\enable-autostart"
  Delete "$INSTDIR\uninstall.exe"
  RMDir "$INSTDIR"

  SetShellVarContext all
  Delete "$SMPROGRAMS\deej\deej.lnk"
  Delete "$SMPROGRAMS\deej\deej Settings.lnk"
  Delete "$SMPROGRAMS\deej\Uninstall deej.lnk"
  RMDir "$SMPROGRAMS\deej"
  Delete "$DESKTOP\deej Settings.lnk"
  SetShellVarContext current
  Delete "$DESKTOP\deej Settings.lnk"

  ; start with Windows entry, and the settings window's browser cache
  DeleteRegValue HKCU "${RUNKEY}" "deej"
  DeleteRegValue HKCU "Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run" "deej"
  Delete "$APPDATA\deej\logs\autostart-applied"
  RMDir /r "$LOCALAPPDATA\deej"
  DeleteRegKey HKLM "${UNINSTKEY}"
SectionEnd

; off by default, so reinstalling later brings your sliders back
Section /o "un.Also remove my settings and logs" SecUnData
  RMDir /r "$APPDATA\deej"
SectionEnd

!insertmacro MUI_UNFUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecUnData} "Deletes %APPDATA%\deej: your slider setup, COM port, look and remembered app choices. Backups you saved to Downloads are kept."
!insertmacro MUI_UNFUNCTION_DESCRIPTION_END
