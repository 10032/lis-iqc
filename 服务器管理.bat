@echo off
chcp 65001 >nul
cd /d "%~dp0"

:: 自动请求管理员权限（UAC）
fltmc >nul 2>&1
if %errorlevel% neq 0 (
  if "%~1"=="--elevated" (
    echo [错误] 未能获取管理员权限，请右键以管理员身份运行本脚本。
    pause
    exit /b 1
  )
  set "SELF_BAT=%~f0"
  powershell -NoProfile -Command "Start-Process -FilePath $env:SELF_BAT -ArgumentList '--elevated' -Verb RunAs"
  exit /b
)

if not exist "lis-iqc.exe" (
  echo [错误] 当前目录未找到 lis-iqc.exe
  pause
  exit /b 1
)

:menu
cls
echo ====================================================
echo   检验科室内质控系统 (LIS-IQC) - 服务器管理
echo ====================================================
echo   1. 一键安装并启动服务（自动开机自启 + 防火墙放行）
echo   2. 停止并卸载服务
echo   3. 重启服务（替换新版本 exe 后使用）
echo   4. 查看当前服务状态与局域网访问地址
echo   0. 退出
echo ====================================================
set "choice="
set /p choice=请输入数字并回车 [1-4/0]: 

if "%choice%"=="1" goto install
if "%choice%"=="2" goto uninstall
if "%choice%"=="3" goto restart
if "%choice%"=="4" goto status
if "%choice%"=="0" exit /b 0
if "%choice%"=="" exit /b 0
goto menu

:install
echo.
lis-iqc.exe -service install
echo.
pause
goto menu

:uninstall
echo.
lis-iqc.exe -service uninstall
echo.
pause
goto menu

:restart
echo.
lis-iqc.exe -service stop
lis-iqc.exe -service start
echo.
pause
goto menu

:status
echo.
lis-iqc.exe -service status
echo.
pause
goto menu