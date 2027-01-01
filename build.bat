@echo off
:: 强制让当前命令行窗口使用 UTF-8 编码，防止中文提示乱码
chcp 65001 >nul
cls

echo ==========================================
echo    Z-Trader 自动编译脚本
echo ==========================================

set "GOOS=windows"
set "GOARCH=amd64"

:: 1. 
echo [1/2] 正在执行 go vet ...
go vet ./...
if %errorlevel% neq 0 (
    echo.
    echo [失败] go vet 检查未通过，已停止编译。
    pause
    exit /b 1
)

:: 2. 
echo [2/2] 正在生成 exe 程序...
:: -s -w 压缩体积
go clean -cache
go build -trimpath -buildvcs=false -ldflags="-s -w" -o z-trader.exe .

if %errorlevel% equ 0 (
    echo.
    echo ==========================================
    echo 编译成功！生成文件: z-trader.exe
    echo ==========================================
) else (
    echo.
    echo [失败] 编译过程中出现错误，请检查代码或环境。
)

pause