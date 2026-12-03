@echo off
chcp 65001 >nul
setlocal
cd /d "%~dp0"

echo === [1/3] Build ban moi nhat ===
call build.bat
if errorlevel 1 exit /b 1

echo === [2/3] Dong goi ban sach 100%% (KHONG kem data/ va rms dang nhap) ===
set STAGE=release\ModX_HTeam_AutoKhongChe
set ZIP=release\ModX_HTeam_AutoKhongChe_Public.zip
if exist "%STAGE%" rmdir /s /q "%STAGE%"
if exist "%ZIP%" del /f /q "%ZIP%"
mkdir "%STAGE%"

copy /Y "ModX_HTeam_AutoKhongChe.exe" "%STAGE%\" >nul
copy /Y "README.md" "%STAGE%\" >nul
copy /Y "HDSD.md" "%STAGE%\" >nul
copy /Y "HDSD.txt" "%STAGE%\" >nul
robocopy "client" "%STAGE%\client" /E /NFL /NDL /NJH /NJS /NC /NS /NP >nul

REM Xoa sach moi file dang nhap / log tam truoc khi nen share
if exist "%STAGE%\data" rmdir /s /q "%STAGE%\data"
if exist "%STAGE%\client\Data\Rms" rmdir /s /q "%STAGE%\client\Data\Rms"
if exist "%STAGE%\client\Data\Login" rmdir /s /q "%STAGE%\client\Data\Login"
del /f /q "%STAGE%\client\*.log" 2>nul
del /f /q "%STAGE%\client\AutoPro250_Data\output_log.txt" 2>nul

echo === [3/3] Nen file ZIP phat hanh ===
powershell -NoProfile -Command "Compress-Archive -Path '%STAGE%\*' -DestinationPath '%ZIP%' -Force"
if errorlevel 1 exit /b 1

echo === XONG! File share sach 100%% tai: %ZIP% ===
