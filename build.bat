@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

set GO_BIN=%USERPROFILE%\sdk\go1.20.14\bin\go.exe
if not exist "%GO_BIN%" set GO_BIN=go

echo === [1/4] Chay Unit Test Golang (%GO_BIN%) ===
"%GO_BIN%" test -count=1 ./...
if errorlevel 1 exit /b 1

echo === [2/4] Nhung Icon MOD X - H TEAM va Manifest (go-winres) ===
set WINRES_BIN=%USERPROFILE%\go\bin\go-winres.exe
if not exist "%WINRES_BIN%" set WINRES_BIN=go-winres
"%WINRES_BIN%" make --in winres\winres.json --arch amd64
if errorlevel 1 exit /b 1

echo === [3/4] Build ModX_HTeam_AutoKhongChe.exe ===
del /f /q "*.exe~" 2>nul
"%GO_BIN%" build -trimpath -ldflags "-w -s -H windowsgui" -o ModX_HTeam_AutoKhongChe.exe .
if errorlevel 1 exit /b 1
del /f /q "*.exe~" 2>nul

echo === [4/4] Kiem tra kich thuoc file (checksize) ===
set CHECKSIZE_BIN=%USERPROFILE%\.gemini\tools\checksize\checksize.exe
if exist "%CHECKSIZE_BIN%" (
  "%CHECKSIZE_BIN%" -root .
  if errorlevel 1 exit /b 1
)

echo === HOAN TAT! Mo ModX_HTeam_AutoKhongChe.exe de su dung ===
