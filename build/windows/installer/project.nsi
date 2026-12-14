Unicode true

!include "wails_tools.nsh"
!include "MUI2.nsh"
!include "LogicLib.nsh"

# Version metadata (must have 4 parts)
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} 安装程序"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

ManifestDPIAware true

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
!define MUI_ABORTWARNING

# Welcome Page
!define MUI_WELCOMEPAGE_TITLE "欢迎安装 ${INFO_PRODUCTNAME}"
!define MUI_WELCOMEPAGE_TEXT "一个软件搞定大部分快捷工具的 Windows 桌面效率软件。$\r$\n$\r$\n支持快速启动、颜色吸管、颜色预览、定时任务与全局提醒。$\r$\n$\r$\n点击「下一步」选择自定义安装位置。"
!insertmacro MUI_PAGE_WELCOME

# Directory Page (supports custom install directory and auto-appends \Areo DeskTop)
!define MUI_DIRECTORYPAGE_TEXT_TOP "请选择 ${INFO_PRODUCTNAME} 的安装位置。$\r$\n若选择根目录或任意父文件夹（如 C:\），将自动创建并解压安装到其下的「Areo DeskTop」子文件夹中。"
!define MUI_PAGE_CUSTOMFUNCTION_LEAVE EnsureAreoSubfolder
!insertmacro MUI_PAGE_DIRECTORY

# Install Files Page
!insertmacro MUI_PAGE_INSTFILES

# Finish Page (auto-launches Areo DeskTop directly into Settings panel)
!define MUI_FINISHPAGE_TITLE "${INFO_PRODUCTNAME} 安装完成"
!define MUI_FINISHPAGE_TEXT "${INFO_PRODUCTNAME} 已成功安装到你的电脑。$\r$\n$\r$\n点击「完成」后将自动打开软件设置界面，你可以配置快捷键、外观与开机自启。"
!define MUI_FINISHPAGE_RUN "$INSTDIR\${PRODUCT_EXECUTABLE}"
!define MUI_FINISHPAGE_RUN_PARAMETERS "--open-settings"
!define MUI_FINISHPAGE_RUN_TEXT "立即启动 ${INFO_PRODUCTNAME} 并打开设置"
!define MUI_FINISHPAGE_RUN_CHECKED
!insertmacro MUI_PAGE_FINISH

# Uninstaller Pages
!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES

# Languages (Simplified Chinese primary + English fallback)
!insertmacro MUI_LANGUAGE "SimpChinese"
!insertmacro MUI_LANGUAGE "English"

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe"

!ifdef WAILS_INSTALL_SCOPE
  !if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
  !else
    InstallDir "$PROGRAMFILES64\${INFO_PRODUCTNAME}"
  !endif
!else
  InstallDir "$PROGRAMFILES64\${INFO_PRODUCTNAME}"
!endif

ShowInstDetails show

Function .onInit
    !insertmacro wails.checkArchitecture
FunctionEnd

# EnsureAreoSubfolder guarantees that if the user manually enters a root or parent folder
# (e.g. "C:\", "C:/", "D:\Apps"), the installer automatically installs into "<dir>\Areo DeskTop".
Function EnsureAreoSubfolder
    Push $0
    Push $1
    Push $2

    StrCpy $0 $INSTDIR

    # Normalize trailing slashes / backslashes
    loop_strip:
        StrCpy $1 $0 1 -1
        ${If} $1 == "\"
        ${OrIf} $1 == "/"
            StrCpy $0 $0 -1
            Goto loop_strip
        ${EndIf}

    # Extract trailing segment to check if it already ends with "\Areo DeskTop" (case-insensitive)
    StrLen $2 "\${INFO_PRODUCTNAME}"
    IntOp $2 0 - $2
    StrCpy $1 $0 "" $2
    ${If} $1 != "\${INFO_PRODUCTNAME}"
        StrCpy $INSTDIR "$0\${INFO_PRODUCTNAME}"
    ${Else}
        StrCpy $INSTDIR "$0"
    ${EndIf}

    Pop $2
    Pop $1
    Pop $0
FunctionEnd

Section "MainSection" SEC01
    !insertmacro wails.setShellContext

    # Stop any running instance cleanly before upgrading/overwriting files
    nsExec::ExecToStack 'taskkill /F /IM "${PRODUCT_EXECUTABLE}"'
    Pop $0
    Pop $1

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    !insertmacro wails.files

    CreateDirectory "$SMPROGRAMS\${INFO_PRODUCTNAME}"
    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}\卸载 ${INFO_PRODUCTNAME}.lnk" "$INSTDIR\uninstall.exe"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols

    !insertmacro wails.writeUninstaller
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext

    nsExec::ExecToStack 'taskkill /F /IM "${PRODUCT_EXECUTABLE}"'
    Pop $0
    Pop $1

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}"
    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}\${INFO_PRODUCTNAME}.lnk"
    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}\卸载 ${INFO_PRODUCTNAME}.lnk"
    RMDir "$SMPROGRAMS\${INFO_PRODUCTNAME}"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller
SectionEnd
