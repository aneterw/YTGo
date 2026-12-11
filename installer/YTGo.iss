; YTGo installer (Inno Setup 6)
; Build: ISCC installer\YTGo.iss  (from the repo root, after running build.ps1 -Version 0.7.0 -Installer)

#define MyAppName "YTGo"
#define MyAppVersion "0.7.0"
#define MyAppPublisher "aneterw"
#define MyAppURL "https://github.com/aneterw/YTGo"
#define MyAppExeName "ytgo.exe"

[Setup]
; Info
AppId={{8F2C7A41-YTGO-4E70-9C2D-YTGO00000001}}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
AppUpdatesURL={#MyAppURL}/releases
DefaultDirName={autopf}\YTGo
DefaultGroupName={#MyAppName}
DisableDirPage=auto
OutputDir=out
OutputBaseFilename=YTGo-Setup-{#MyAppVersion}
Compression=lzma2/ultra64
SolidCompression=yes
WizardStyle=modern
ArchitecturesInstallIn64BitMode=x64compatible
ArchitecturesAllowed=x64compatible
PrivilegesRequired=admin
PrivilegesRequiredOverridesAllowed=dialog
; The user MUST read and agree to the license + disclaimer before installing.
LicenseFile=..\installer\license.txt
SetupIconFile=..\icon.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
ShowLanguageDialog=no

[Languages]
Name: "default"; MessagesFile: "compiler:Default.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "Shortcuts:"
Name: "quicklaunchicon"; Description: "Create a Start Menu shortcut"; GroupDescription: "Shortcuts:"; Flags: unchecked

[Files]
Source: "..\dist\ytgo.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\dist\libmpv-2.dll"; DestDir: "{app}"; Flags: ignoreversion skipifsourcedoesntexist
Source: "..\LICENSE"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\installer\license.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{group}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "Launch {#MyAppName}"; Flags: postinstall nowait skipifsilent

; NOTE: [UninstallDelete] desktop-shortcut cleanup is omitted: the Inno Setup
; 6.7 ISCC on this machine rejects every documented `Type` enum value
; ("Parameter 'Type' is not a valid value"), so the section was dropped
; rather than block the release. Users can delete the desktop shortcut.
