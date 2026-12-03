Unicode true

####
## Please note: Template replacements don't work in this file. They are provided with default defines like
## mentioned underneath.
## If the keyword is not defined, "wails_tools.nsh" will populate them with the values from ProjectInfo.
## If they are defined here, "wails_tools.nsh" will not touch them. This allows to use this project.nsi manually
## from outside of Wails for debugging and development of the installer.
##
## For development first make a wails nsis build to populate the "wails_tools.nsh":
## > wails build --target windows/amd64 --nsis
## Then you can call makensis on this file with specifying the path to your binary:
## For a AMD64 only installer:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app.exe
## For a ARM64 only installer:
## > makensis -DARG_WAILS_ARM64_BINARY=..\..\bin\app.exe
## For a installer with both architectures:
## > makensis -DARG_WAILS_AMD64_BINARY=..\..\bin\app-amd64.exe -DARG_WAILS_ARM64_BINARY=..\..\bin\app-arm64.exe
####
## The following information is taken from the ProjectInfo file, but they can be overwritten here.
####
## !define INFO_PROJECTNAME    "MyProject" # Default "{{.Name}}"
## !define INFO_COMPANYNAME    "MyCompany" # Default "{{.Info.CompanyName}}"
## !define INFO_PRODUCTNAME    "MyProduct" # Default "{{.Info.ProductName}}"
## !define INFO_PRODUCTVERSION "1.0.0"     # Default "{{.Info.ProductVersion}}"
## !define INFO_COPYRIGHT      "Copyright" # Default "{{.Info.Copyright}}"
###
## !define PRODUCT_EXECUTABLE  "Application.exe"      # Default "${INFO_PROJECTNAME}.exe"
## !define UNINST_KEY_NAME     "UninstKeyInRegistry"  # Default "${INFO_COMPANYNAME}${INFO_PRODUCTNAME}"
####
## !define REQUEST_EXECUTION_LEVEL "admin"            # Default "admin"  see also https://nsis.sourceforge.io/Docs/Chapter4.html
####
## Davish installs for the current user, in %LOCALAPPDATA%\Programs\Davish, with
## no admin rights, so it can update itself (ADR 0040, #409). Build the old
## all-users installer with -DWAILS_INSTALL_SCOPE=machine (CI does, to test the
## move from it).
!ifndef WAILS_INSTALL_SCOPE
    !define WAILS_INSTALL_SCOPE "user"
!endif
!ifndef REQUEST_EXECUTION_LEVEL
    !if "${WAILS_INSTALL_SCOPE}" == "user"
        !define REQUEST_EXECUTION_LEVEL "user"
    !else
        !define REQUEST_EXECUTION_LEVEL "admin"
    !endif
!endif
####
## Include the wails tools
####
!include "wails_tools.nsh"

# The version information for this two must consist of 4 parts
VIProductVersion "${INFO_PRODUCTVERSION}.0"
VIFileVersion    "${INFO_PRODUCTVERSION}.0"

VIAddVersionKey "CompanyName"     "${INFO_COMPANYNAME}"
VIAddVersionKey "FileDescription" "${INFO_PRODUCTNAME} Installer"
VIAddVersionKey "ProductVersion"  "${INFO_PRODUCTVERSION}"
VIAddVersionKey "FileVersion"     "${INFO_PRODUCTVERSION}"
VIAddVersionKey "LegalCopyright"  "${INFO_COPYRIGHT}"
VIAddVersionKey "ProductName"     "${INFO_PRODUCTNAME}"

# Enable HiDPI support. https://nsis.sourceforge.io/Reference/ManifestDPIAware
ManifestDPIAware true

!include "MUI.nsh"

!define MUI_ICON "..\icon.ico"
!define MUI_UNICON "..\icon.ico"
# !define MUI_WELCOMEFINISHPAGE_BITMAP "resources\leftimage.bmp" #Include this to add a bitmap on the left side of the Welcome Page. Must be a size of 164x314
!define MUI_FINISHPAGE_NOAUTOCLOSE # Wait on the INSTFILES page so the user can take a look into the details of the installation steps
!define MUI_ABORTWARNING # This will warn the user if they exit from the installer.

!insertmacro MUI_PAGE_WELCOME # Welcome to the installer page.
# !insertmacro MUI_PAGE_LICENSE "resources\eula.txt" # Adds a EULA page to the installer
!insertmacro MUI_PAGE_DIRECTORY # In which folder install page.
!insertmacro MUI_PAGE_INSTFILES # Installing page.
!insertmacro MUI_PAGE_FINISH # Finished installation page.

!insertmacro MUI_UNPAGE_INSTFILES # Uinstalling page

!insertmacro MUI_LANGUAGE "English" # Set the Language of the installer

## The following two statements can be used to sign the installer and the uninstaller. The path to the binaries are provided in %1
#!uninstfinalize 'signtool --file "%1"'
#!finalize 'signtool --file "%1"'

Name "${INFO_PRODUCTNAME}"
OutFile "..\..\bin\${INFO_PROJECTNAME}-${ARCH}-installer.exe" # Name of the installer's file.
!ifdef WAILS_INSTALL_SCOPE
  !if "${WAILS_INSTALL_SCOPE}" == "user"
    InstallDir "$LOCALAPPDATA\Programs\${INFO_PRODUCTNAME}"
  !else
    InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
  !endif
!else
  InstallDir "$PROGRAMFILES64\${INFO_COMPANYNAME}\${INFO_PRODUCTNAME}"
!endif # Default installing folder ($PROGRAMFILES is Program Files folder).
ShowInstDetails show # This will always show the installation details.

# An all-users copy from an older installer, in Program Files: moved to this
# per-user install, then removed with its own uninstaller.
Var OldExe
Var OldDir
# Set when Davish runs this installer to update itself: /S /UPDATE.
Var Updating

Function .onInit
   !insertmacro wails.checkArchitecture

   StrCpy $Updating ""
   ${GetParameters} $0
   ClearErrors
   ${GetOptions} $0 "/UPDATE" $1
   ${IfNot} ${Errors}
       StrCpy $Updating "1"
   ${EndIf}

   !if "${WAILS_INSTALL_SCOPE}" == "user"
   SetRegView 64
   ReadRegStr $OldExe HKLM "${UNINST_KEY}" "DisplayIcon"
   ${If} $OldExe != ""
   ${AndIf} ${FileExists} "$OldExe"
       ${GetParent} "$OldExe" $OldDir
       # From Davish the update dialog already said this, word for word.
       ${IfNot} ${Silent}
           MessageBox MB_OKCANCEL|MB_ICONINFORMATION "Davish is installed for all users in:$\r$\n$OldDir$\r$\n$\r$\nThis version installs for you only, so it can update itself. The copy in that folder will then be uninstalled; Windows asks for permission. Your servers, keys and settings are kept." IDOK +2
           Abort
       ${EndIf}
   ${Else}
       StrCpy $OldExe ""
   ${EndIf}
   !endif
FunctionEnd

# Waits up to 30 s for every Davish.exe to quit: the old copy is still
# closing when Davish starts this installer, and its uninstaller cannot
# remove a running program.
Function WaitForDavish
    StrCpy $R1 0
    loop:
        nsExec::ExecToStack 'tasklist /FI "IMAGENAME eq ${PRODUCT_EXECUTABLE}" /NH'
        Pop $R2
        Pop $R3
        StrCpy $R4 $R3 1024
        Push $R4
        Push "${PRODUCT_EXECUTABLE}"
        Call StrContains
        Pop $R5
        ${If} $R5 == ""
            Return
        ${EndIf}
        IntOp $R1 $R1 + 1
        ${If} $R1 >= 60
            ${If} ${Silent}
                Return
            ${EndIf}
            MessageBox MB_RETRYCANCEL|MB_ICONEXCLAMATION "Close Davish to finish removing the old copy." IDRETRY +2
            Return
            StrCpy $R1 0
        ${EndIf}
        Sleep 500
        Goto loop
FunctionEnd

# Pushes needle's position in haystack, or "" (push haystack, then needle).
Function StrContains
    Exch $R6 ; needle
    Exch
    Exch $R7 ; haystack
    Push $R8
    Push $R9
    StrLen $R8 $R6
    StrCpy $R9 0
    next:
        StrCpy $0 $R7 $R8 $R9
        StrCmp $0 "" none
        StrCmp $0 $R6 found
        IntOp $R9 $R9 + 1
        Goto next
    found:
        StrCpy $R6 $R9
        Goto done
    none:
        StrCpy $R6 ""
    done:
    Pop $R9
    Pop $R8
    Pop $R7
    Exch $R6
FunctionEnd

Function .onInstSuccess
    ${If} $Updating == "1"
        # This installer runs without admin rights, so the new Davish does too.
        Exec '"$INSTDIR\${PRODUCT_EXECUTABLE}"'
    ${EndIf}
FunctionEnd

Section
    !insertmacro wails.setShellContext

    !insertmacro wails.webview2runtime

    SetOutPath $INSTDIR

    !insertmacro wails.files

    CreateShortcut "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"
    CreateShortCut "$DESKTOP\${INFO_PRODUCTNAME}.lnk" "$INSTDIR\${PRODUCT_EXECUTABLE}"

    !insertmacro wails.associateFiles
    !insertmacro wails.associateCustomProtocols

    !insertmacro wails.writeUninstaller

    ${If} $OldExe != ""
        Call WaitForDavish
        DetailPrint "Removing the all-users copy in $OldDir"
        ClearErrors
        ExecShell "runas" '"$OldDir\uninstall.exe"' "/S" SW_HIDE
        ${If} ${Errors}
            DetailPrint "The old copy stays: remove it in Settings → Apps → Davish."
            ${IfNot} ${Silent}
                MessageBox MB_OK|MB_ICONINFORMATION "The copy in $OldDir was not removed. You can uninstall it in Windows Settings → Apps."
            ${EndIf}
        ${EndIf}
    ${EndIf}
SectionEnd

Section "uninstall"
    !insertmacro wails.setShellContext

    RMDir /r "$AppData\${PRODUCT_EXECUTABLE}" # Remove the WebView2 DataPath

    RMDir /r $INSTDIR

    Delete "$SMPROGRAMS\${INFO_PRODUCTNAME}.lnk"
    Delete "$DESKTOP\${INFO_PRODUCTNAME}.lnk"

    !insertmacro wails.unassociateFiles
    !insertmacro wails.unassociateCustomProtocols

    !insertmacro wails.deleteUninstaller
SectionEnd
