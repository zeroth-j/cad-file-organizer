; CAD · CAM · CAE 파일 정리기 - Windows 11 Inno Setup 6 Script
#define MyAppName "CAD · CAM · CAE 파일 정리기"
#define MyAppVersion "1.4.1"
#define MyAppPublisher "Programmed by ㅈㅅㅇ"
#define MyAppURL "https://github.com/zeroth-j/cad-file-organizer"
#define MyAppExeName "CADFileOrganizer.exe"

[Setup]
AppId={{7E8B4F2C-9A1D-4E6B-B5C3-2D4A6F8E1B90}
AppName={#MyAppName}
AppVersion={#MyAppVersion}
AppVerName={#MyAppName} v{#MyAppVersion}
AppPublisher={#MyAppPublisher}
AppPublisherURL={#MyAppURL}
AppSupportURL={#MyAppURL}
AppUpdatesURL={#MyAppURL}
DefaultDirName={autopf}\CADFileOrganizer
DisableProgramGroupPage=yes
; Install to C:\Program Files\CADFileOrganizer by default. App data automatically falls back to %AppData%\CADFileOrganizer when non-writable.
PrivilegesRequired=admin
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
OutputDir=..\dist
OutputBaseFilename=CADFileOrganizer_v{#MyAppVersion}_Setup
SetupIconFile=..\app.ico
UninstallDisplayIcon={app}\{#MyAppExeName}
UninstallDisplayName={#MyAppName} v{#MyAppVersion}
Compression=lzma2/max
SolidCompression=yes
WizardStyle=modern
CloseApplications=yes
RestartApplications=no
VersionInfoVersion=1.4.1.0
VersionInfoProductName={#MyAppName}
VersionInfoProductVersion={#MyAppVersion}
VersionInfoDescription={#MyAppName} 설치 프로그램

[Languages]
Name: "korean"; MessagesFile: "compiler:Languages\Korean.isl"

[Tasks]
Name: "desktopicon"; Description: "{cm:CreateDesktopIcon}"; GroupDescription: "{cm:AdditionalIcons}"

[Files]
Source: "..\dist\{#MyAppExeName}"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\docs\CADFileOrganizer_v{#MyAppVersion}_Manual.pdf"; DestDir: "{app}"; DestName: "CADFileOrganizer_Manual.pdf"; Flags: ignoreversion

[Icons]
Name: "{autoprograms}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"
Name: "{autodesktop}\{#MyAppName}"; Filename: "{app}\{#MyAppExeName}"; Tasks: desktopicon

[Run]
Filename: "{app}\{#MyAppExeName}"; Description: "{cm:LaunchProgram,{#StringChange(MyAppName, '&', '&&')}}"; Flags: nowait postinstall skipifsilent
