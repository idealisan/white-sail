@echo off
REM 构建媒体引擎自包含动态库（Windows），产物 libmediakit-windows-<arch>.dll。
REM FFMPEG 必须静态链接进去（单一 DLL），推荐用 vcpkg 的静态 triplet。
REM
REM 用法：
REM   set FFMPEG_DIR=C:\vcpkg\installed\x64-windows-static
REM   set TARGET_ARCH=amd64
REM   build.bat
REM
REM FFMPEG_DIR 目录结构要求：
REM   %FFMPEG_DIR%\include\libavcodec\avcodec.h 等头文件
REM   %FFMPEG_DIR%\lib\libavcodec.a libavformat.a libavutil.a libswscale.a libswresample.a
REM   （vcpkg 静态 triplet 下 .a 实际叫 avcodec.lib 等，脚本会两种都找）
REM
REM 静态库获取方式（详见 README.md）：
REM   vcpkg install ffmpeg[x64-windows-static]  （32 位是 x86-windows-static，
REM   ARM64 是 arm64-windows-static；vcpkg 新版本三元组名可能不同，按 vcpkg 提示调整）
setlocal EnableDelayedExpansion

cd /d "%~dp0"

set "TARGET_OS=windows"
set "TARGET_ARCH=%TARGET_ARCH%"
if "%TARGET_ARCH%"=="" set "TARGET_ARCH=amd64"
set "VERSION=%MEDIAKIT_VERSION%"
if "%VERSION%"=="" set "VERSION=0.1.0"
set "OUT_DIR=%OUT_DIR%"
if "%OUT_DIR%"=="" set "OUT_DIR=%CD%\out"

if "%FFMPEG_DIR%"=="" (
  echo 错误：未设置 FFMPEG_DIR。
  echo 请把 FFMPEG_DIR 指向包含 include\ 与 lib\ 静态库的 FFMPEG 开发库目录。
  echo 获取方式见 README.md（推荐 vcpkg install ffmpeg[x64-windows-static]）。
  exit /b 1
)

if not exist "%FFMPEG_DIR%\include\libavcodec\avcodec.h" (
  echo 错误：在 %FFMPEG_DIR%\include 下找不到 libavcodec\avcodec.h。
  echo 请确认 FFMPEG_DIR 指向的是开发库，而不是只有 ffmpeg.exe。
  exit /b 1
)

set "INC_DIR=%FFMPEG_DIR%\include"
set "LIB_DIR=%FFMPEG_DIR%\lib"

REM 生成版本号头文件。
> version.h echo // 构建脚本生成的版本号头文件（请勿手工修改）。
>> version.h echo #ifndef MEDIAKIT_VERSION_H
>> version.h echo #define MEDIAKIT_VERSION_H
>> version.h echo #define MEDIAKIT_VERSION "%VERSION%"
>> version.h echo #endif

if not exist "%OUT_DIR%" mkdir "%OUT_DIR%"
set "OUT=%OUT_DIR%\libmediakit-windows-%TARGET_ARCH%.dll"

REM 逐个查找静态库：优先 .a（BtbN 等 MinGW 包），其次 .lib（vcpkg/MSVC）。
set "STATIC_LIBS="
for %%L in (avformat avcodec swscale swresample avutil) do (
  if exist "%LIB_DIR%\%%L.a" (
    set "STATIC_LIBS=!STATIC_LIBS! "%LIB_DIR%\%%L.a""
  ) else if exist "%LIB_DIR%\%%L.lib" (
    set "STATIC_LIBS=!STATIC_LIBS! "%LIB_DIR%\%%L.lib""
  ) else (
    echo 错误：FFMPEG 静态库缺失：%LIB_DIR%\%%L.a 或 %%L.lib
    echo 请用 vcpkg 静态 triplet 或 BtbN 静态包。
    exit /b 1
  )
)

REM Windows 静态库常见系统依赖。
set "SYS_LIBS=-lbcrypt -luser32 -lws2_32 -lpsapi -ladvapi32 -lshell32 -lole32 -lstdc++ -lm"

echo 构建 windows/%TARGET_ARCH% 动态库：%OUT%
echo FFMPEG_DIR=%FFMPEG_DIR%

set "CGO_ENABLED=1"
set "GOOS=windows"
set "GOARCH=%TARGET_ARCH%"
set "CGO_CFLAGS=-I%INC_DIR%"
set "CGO_LDFLAGS=%STATIC_LIBS% %SYS_LIBS% %FFMPEG_EXTRA_LDFLAGS%"

go build -buildmode=c-shared -ldflags="-w -s" -o "%OUT%" .
if errorlevel 1 (
  echo 构建失败。
  exit /b 1
)

echo 完成：%OUT%
endlocal
