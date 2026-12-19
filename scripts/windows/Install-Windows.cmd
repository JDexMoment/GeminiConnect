@echo off
setlocal EnableExtensions
rem AgyConnect quick installer: copies the portable binary to %LOCALAPPDATA%
rem and creates Desktop + Start Menu shortcuts. Works without admin rights.

set "DEST=%LOCALAPPDATA%\AgyConnect"
set "ARCH=%PROCESSOR_ARCHITECTURE%"
set "SRC=%~dp0AgyConnect-Windows-PC.exe"

if /I "%ARCH%"=="ARM64" if exist "%~dp0AgyConnect-Windows-Snapdragon.exe" set "SRC=%~dp0AgyConnect-Windows-Snapdragon.exe"
if not exist "%SRC%" if exist "%~dp0agyconnect-windows-amd64.exe" set "SRC=%~dp0agyconnect-windows-amd64.exe"
if not exist "%SRC%" if exist "%~dp0agyconnect-windows-arm64.exe" set "SRC=%~dp0agyconnect-windows-arm64.exe"
if not exist "%SRC%" (
  echo [ERROR] AgyConnect binary not found next to this script.
  echo Keep Install-Windows.cmd in the same folder as the downloaded .exe.
  pause
  exit /b 1
)

if not exist "%DEST%" mkdir "%DEST%"
copy /Y "%SRC%" "%DEST%\agyconnect.exe" >nul
if errorlevel 1 (
  echo [ERROR] Could not copy to %DEST%\agyconnect.exe
  echo If AgyConnect is running, close it and try again.
  pause
  exit /b 1
)

powershell -NoProfile -ExecutionPolicy Bypass -Command ^
  "$w=New-Object -ComObject WScript.Shell;" ^
  "$d=$w.CreateShortcut([Environment]::GetFolderPath('Desktop')+'\AgyConnect.lnk');" ^
  "$d.TargetPath='%DEST%\agyconnect.exe';$d.WorkingDirectory='%DEST%';$d.Save();" ^
  "$s=$w.CreateShortcut($env:APPDATA+'\Microsoft\Windows\Start Menu\Programs\AgyConnect.lnk');" ^
  "$s.TargetPath='%DEST%\agyconnect.exe';$s.WorkingDirectory='%DEST%';$s.Save();"
if errorlevel 1 (
  echo [WARN] Binary installed, but shortcut creation failed.
) else (
  echo Installed: %DEST%\agyconnect.exe
  echo Shortcuts: Desktop and Start Menu.
)

echo.
echo Starting AgyConnect... the Web UI will open in your browser.
start "" "%DEST%\agyconnect.exe"
exit /b 0
