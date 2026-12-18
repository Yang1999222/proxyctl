[Setup]
AppId=proxyctl.desktop.windows.amd64
AppName=proxyctl
AppVersion={#ProductVersion}
DefaultDirName={localappdata}\Programs\proxyctl
DefaultGroupName=proxyctl
PrivilegesRequired=lowest
ArchitecturesAllowed=x64compatible
ArchitecturesInstallIn64BitMode=x64compatible
DisableDirPage=no
DisableProgramGroupPage=yes
WizardStyle=modern
UsePreviousTasks=no
CloseApplications=no
UninstallDisplayIcon={app}\proxyctl.exe
OutputDir=..\build\installer
OutputBaseFilename=proxyctl-Setup-x64
ArchiveExtraction=full
Compression=lzma2
SolidCompression=yes

[Tasks]
Name: "desktopicon"; Description: "创建桌面快捷方式"; GroupDescription: "快捷方式"
Name: "core"; Description: "从 GitHub 下载并校验 Mihomo {#CoreVersion}（约 22 MB，GPL-3.0）"; GroupDescription: "可选核心 · 首次安装建议勾选"; Flags: unchecked

[Files]
Source: "..\build\bin\proxyctl.exe"; DestDir: "{app}"; Flags: ignoreversion
Source: "core.lock"; DestDir: "{app}"; Flags: ignoreversion
Source: "..\..\LICENSE"; DestDir: "{app}"; DestName: "LICENSE.txt"; Flags: ignoreversion
Source: "..\..\third_party\NOTICE"; DestDir: "{app}"; DestName: "NOTICE.txt"; Flags: ignoreversion
Source: "{tmp}\verified-core.exe"; DestDir: "{app}\core"; DestName: "mihomo.exe"; Tasks: core; Flags: external ignoreversion; ExternalSize: 50000000

[Icons]
Name: "{group}\proxyctl"; Filename: "{app}\proxyctl.exe"; WorkingDir: "{app}"
Name: "{userdesktop}\proxyctl"; Filename: "{app}\proxyctl.exe"; WorkingDir: "{app}"; Tasks: desktopicon

[Run]
Filename: "{app}\proxyctl.exe"; WorkingDir: "{app}"; Description: "启动 proxyctl"; Flags: nowait postinstall skipifsilent

[Messages]
SetupWindowTitle=安装 %1
WizardSelectDir=选择安装位置
SelectDirLabel3=将 [name] 安装到以下文件夹。
SelectDirBrowseLabel=点击“浏览”更改路径，或点击“下一步”继续。
WizardSelectTasks=选择安装选项
WizardReady=准备安装
ReadyLabel2a=点击“安装”继续，或返回调整安装选项。
WizardInstalling=正在安装
FinishedLabel=[name] 已安装到你的电脑。
SelectDirDesc=将 [name] 安装到哪个文件夹？
SelectTasksLabel2=请选择需要的功能。可先离线安装桌面程序，之后重新运行安装向导添加核心。
SelectTasksDesc=选择安装选项
ButtonNext=下一步(&N) >
ButtonBack=< 上一步(&B)
ButtonCancel=取消
ButtonInstall=安装(&I)
ButtonFinish=完成(&F)
ButtonBrowse=浏览(&B)...
ReadyLabel1=可以开始安装 [name]。
FinishedHeadingLabel=[name] 安装完成

[Code]
function PrepareToInstall(var NeedsRestart: Boolean): String;
var
  Dir, Bin, Target: String;
begin
  Result := '';
  if not WizardIsTaskSelected('core') then Exit;
  try
    Dir := ExpandConstant('{tmp}\verified');
    Target := ExpandConstant('{tmp}\verified-core.exe');
    if FileExists(Target) and (CompareText(GetSHA256OfFile(Target), '{#CoreSHA}') = 0) then Exit;
    DownloadTemporaryFile('{#CoreURL}', 'mihomo.zip', '{#ArchiveSHA}', nil);
    ForceDirectories(Dir);
    ExtractArchive(ExpandConstant('{tmp}\mihomo.zip'), Dir, '', False, nil);
    Bin := Dir + '\{#CoreFile}';
    if CompareText(GetSHA256OfFile(Bin), '{#CoreSHA}') <> 0 then
      RaiseException('Mihomo 文件校验失败');
    if not RenameFile(Bin, Target) then RaiseException('无法准备核心文件');
  except
    Result := '核心下载或校验失败。请重试，或返回并取消勾选核心下载。' + #13#10 + GetExceptionMessage;
  end;
end;

function FileAttributes(Path: String): LongWord;
  external 'GetFileAttributesW@kernel32.dll stdcall uninstallonly';

procedure RemoveSetting(Base, Folder, Name: String);
var
  Root, Dir: String;
begin
  Root := ExpandConstant(Base) + '\proxyctl';
  Dir := Root + Folder;
  if ((FileAttributes(Root) and $400) <> 0) or
     ((FileAttributes(Dir) and $400) <> 0) then Exit;
  if FileExists(Dir + '\' + Name) and (not DeleteFile(Dir + '\' + Name)) then
    Log('Unable to remove ' + Name);
end;

procedure CurUninstallStepChanged(Step: TUninstallStep);
var
  Key, Value: String;
begin
  if Step <> usPostUninstall then Exit;
  Key := 'Software\Microsoft\Windows\CurrentVersion\Run';
  if RegQueryStringValue(HKCU, Key, 'ProxyctlDesktop', Value) and
     (CompareText(Value, '"' + ExpandConstant('{app}\proxyctl.exe') + '"') = 0) then
    RegDeleteValue(HKCU, Key, 'ProxyctlDesktop');
  if UninstallSilent then Exit;
  if MsgBox('同时删除当前用户默认目录中的订阅、凭据、运行配置、日志和桌面偏好吗？' + #13#10 +
    '选“否”保留上述数据。自定义目录和其他文件不会删除。',
    mbConfirmation, MB_YESNO or MB_DEFBUTTON2) <> IDYES then Exit;
  RemoveSetting('{userappdata}', '\proxy', 'sources.json');
  RemoveSetting('{localappdata}', '', 'desktop-session.json');
  RemoveSetting('{localappdata}', '\runtime', 'config.yaml');
  RemoveSetting('{localappdata}', '\runtime', 'config.yaml.bak');
  RemoveSetting('{localappdata}', '\runtime', 'config.yaml.check');
  RemoveSetting('{localappdata}', '\runtime', 'core.log');
end;
