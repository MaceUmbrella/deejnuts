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
VIAddVersionKey "FileDescription" "deej nuts installer"
VIAddVersionKey "CompanyName" "deej nuts (community build)"
VIAddVersionKey "FileVersion" "${VERSION}"
VIAddVersionKey "ProductVersion" "${VERSION}"
VIAddVersionKey "LegalCopyright" "MIT License"

!define MUI_ICON "..\pkg\deej\assets\logo.ico"
!define MUI_UNICON "..\pkg\deej\assets\logo.ico"
!define MUI_ABORTWARNING

!define MUI_WELCOMEPAGE_TEXT "This will install deej on your computer.$\r$\n$\r$\ndeej turns your Arduino sliders into a volume mixer. After installing, right-click the deej icon in the system tray and open Settings to pick your COM port and the apps for each slider.$\r$\n$\r$\nYour settings are kept in your user folder (%APPDATA%\deej), so updating or reinstalling keeps them. For a clean install, select the options under Clean install on the next pages."
!define MUI_FINISHPAGE_RUN
!define MUI_FINISHPAGE_RUN_TEXT "Start deej now"
!define MUI_FINISHPAGE_RUN_FUNCTION LaunchDeej

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_LICENSE "..\LICENSE"
!insertmacro MUI_PAGE_COMPONENTS
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!define MUI_UNCOMPONENTSPAGE_TEXT_TOP "deej will be removed from this computer. Your settings stay, so a new install starts with your setup. For a completely clean removal, select all the boxes."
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
  Call ApplyCleanFlags
FunctionEnd

Function un.onInit
  SetRegView 64
  Call un.ApplyRemoveFlags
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
  Call CleanBeforeInstall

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
  WriteRegStr HKLM "${UNINSTKEY}" "Publisher" "deej nuts (community build)"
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

; clean install: all off by default, so a normal install keeps everything. the work is done in
; CleanBeforeInstall (called first by the main section). silent installs (updates) never clean
SectionGroup "Clean install" SecClean
  Section /o "Remove old program files and caches" SecCleanFiles
  SectionEnd
  Section /o "Reset my settings (a copy is kept)" SecCleanSettings
  SectionEnd
  Section /o "Remove old logs" SecCleanLogs
  SectionEnd
SectionGroupEnd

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
  !insertmacro MUI_DESCRIPTION_TEXT ${SecClean} "Start fresh. Each option is off until you select it. Board program backups are always kept."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCleanFiles} "Removes the old deej program files, shortcuts, the settings window cache and saved app icons. Then the new files are installed."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCleanSettings} "Removes your slider setup, modes, look and remembered app choices. A copy of %APPDATA%\deej goes to %APPDATA%\deej-backup-(date) first."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecCleanLogs} "Removes the log files and crash logs of deej."
!insertmacro MUI_FUNCTION_DESCRIPTION_END

; the settings files (not the logs, not the board program backups)
!macro RemoveSettings
  Delete "$APPDATA\deej\config.yaml"
  Delete "$APPDATA\deej\config.yaml.*"
  Delete "$APPDATA\deej\legacy-config-migrated"
  Delete "$APPDATA\deej\logs\app_choices.json"
  Delete "$APPDATA\deej\logs\mode_state.json"
  Delete "$APPDATA\deej\logs\ui_state.json"
  Delete "$APPDATA\deej\logs\tray-hint-shown"
  Delete "$APPDATA\deej\logs\autostart-applied"
  RMDir /r "$APPDATA\deej\icons"
!macroend

!macro RemoveLogs
  Delete "$APPDATA\deej\logs\*.log"
  Delete "$APPDATA\deej\logs\*.log.*"
!macroend

!macro RemoveLegacyInstallFiles
  ; deej before 1.0 kept config.yaml and logs next to deej.exe. they were copied to %APPDATA%\deej
  Delete "$INSTDIR\logs\*.*"
  RMDir "$INSTDIR\logs"
  ${If} ${FileExists} "$APPDATA\deej\config.yaml"
    Delete "$INSTDIR\config.yaml"
  ${EndIf}
!macroend

Function CleanBeforeInstall
  ; the copy comes first, before any other option removes something
  ${If} ${SectionIsSelected} ${SecCleanSettings}
  ${AndIf} ${FileExists} "$APPDATA\deej\*.*"
    ${GetTime} "" "L" $0 $1 $2 $3 $4 $5 $6
    StrCpy $7 "$APPDATA\deej-backup-$2-$1-$0_$4$5$6"
    DetailPrint "Copying your settings to $7"
    CreateDirectory "$7"
    CopyFiles /SILENT "$APPDATA\deej\*.*" "$7"
  ${EndIf}
  ${If} ${SectionIsSelected} ${SecCleanFiles}
    DetailPrint "Removing the old program files and caches"
    Delete "$INSTDIR\deej.exe"
    Delete "$INSTDIR\LICENSE"
    Delete "$INSTDIR\README.md"
    Delete "$INSTDIR\deej.ico"
    Delete "$INSTDIR\deej-small.ico"
    Delete "$INSTDIR\deej-installed"
    Delete "$INSTDIR\enable-autostart"
    Delete "$INSTDIR\uninstall.exe"
    !insertmacro RemoveLegacyInstallFiles
    SetShellVarContext all
    RMDir /r "$SMPROGRAMS\deej"
    Delete "$DESKTOP\deej Settings.lnk"
    SetShellVarContext current
    Delete "$DESKTOP\deej Settings.lnk"
    RMDir /r "$LOCALAPPDATA\deej"
    RMDir /r "$APPDATA\deej\icons"
  ${EndIf}
  ${If} ${SectionIsSelected} ${SecCleanSettings}
    !insertmacro RemoveSettings
  ${EndIf}
  ${If} ${SectionIsSelected} ${SecCleanLogs}
    DetailPrint "Removing the old logs"
    !insertmacro RemoveLogs
  ${EndIf}
FunctionEnd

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

; all off by default, so reinstalling later brings your sliders back
Section /o "un.Remove my settings" SecUnSettings
  !insertmacro RemoveSettings
SectionEnd

Section /o "un.Remove logs and crash logs" SecUnLogs
  !insertmacro RemoveLogs
SectionEnd

Section /o "un.Remove board program backups" SecUnFirmware
  RMDir /r "$APPDATA\deej\firmware-backups"
SectionEnd

; with every box selected, nothing of deej stays. else only empty folders go
Section "-un.Tidy"
  !insertmacro RemoveLegacyInstallFiles
  ${If} ${SectionIsSelected} ${SecUnSettings}
    Delete "$INSTDIR\config.yaml"
  ${EndIf}
  RMDir "$INSTDIR"
  ${If} ${SectionIsSelected} ${SecUnSettings}
  ${AndIf} ${SectionIsSelected} ${SecUnLogs}
  ${AndIf} ${SectionIsSelected} ${SecUnFirmware}
    RMDir /r "$APPDATA\deej"
  ${Else}
    RMDir "$APPDATA\deej\logs"
    RMDir "$APPDATA\deej"
  ${EndIf}
SectionEnd

!insertmacro MUI_UNFUNCTION_DESCRIPTION_BEGIN
  !insertmacro MUI_DESCRIPTION_TEXT ${SecUnSettings} "Removes your slider setup, modes, COM port, look and remembered app choices. Backups that you saved to Downloads stay."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecUnLogs} "Removes the log files and crash logs of deej."
  !insertmacro MUI_DESCRIPTION_TEXT ${SecUnFirmware} "Removes the copies of your board program that deej made before it programmed your board. Keep them if you want to restore the old program later."
!insertmacro MUI_UNFUNCTION_DESCRIPTION_END

; the same choices from the command line (also for silent runs), e.g. deej-setup.exe /S /CLEANFILES.
; updates from deej's settings pass none of them, so they never clean
!macro SelectIfFlag FLAG SEC
  ClearErrors
  ${GetOptions} $R0 "${FLAG}" $R1
  ${IfNot} ${Errors}
    SectionSetFlags ${SEC} ${SF_SELECTED}
  ${EndIf}
!macroend

Function ApplyCleanFlags
  ${GetParameters} $R0
  !insertmacro SelectIfFlag "/CLEANFILES" ${SecCleanFiles}
  !insertmacro SelectIfFlag "/RESETSETTINGS" ${SecCleanSettings}
  !insertmacro SelectIfFlag "/CLEANLOGS" ${SecCleanLogs}
FunctionEnd

Function un.ApplyRemoveFlags
  ${GetParameters} $R0
  !insertmacro SelectIfFlag "/REMOVESETTINGS" ${SecUnSettings}
  !insertmacro SelectIfFlag "/REMOVELOGS" ${SecUnLogs}
  !insertmacro SelectIfFlag "/REMOVEBACKUPS" ${SecUnFirmware}
FunctionEnd
