@echo off
REM ============================================================
REM  Reasonix Studio - local build launcher
REM
REM  Usage:
REM    start-studio.bat              incremental rebuild + launch
REM    start-studio.bat --rebuild    full rebuild (wipe SPA + kernel), then launch
REM    start-studio.bat --shared     use the official install's data home
REM                                  (reuse model config + sessions; the
REM                                  installed Studio must be closed first)
REM    start-studio.bat --check      verify prerequisites, do not launch
REM
REM  Every run rebuilds: the SPA through vite, the kernel host through
REM  `go build`, both incrementally. Dependency installs stay on
REM  missing-only, since they reach the network.
REM
REM  First run downloads dependencies and compiles ~1M lines of Go, so it
REM  takes a few minutes. Later runs are incremental.
REM ============================================================

setlocal EnableExtensions
set "ROOT=%~dp0"
set "ELECTRON_DIR=%ROOT%desktop\electron"
set "WEB_DIR=%ROOT%desktop\frontend-next"
set "DIST_HTML=%WEB_DIR%\dist\index.html"
set "HOST_BIN=%ELECTRON_DIR%\bin\reasonix-studio-host.exe"
set "ELECTRON_BIN=%ELECTRON_DIR%\node_modules\electron\dist\electron.exe"

REM --- Do not remove. Anything Electron-shaped in this machine (WorkBuddy
REM --- included) exports ELECTRON_RUN_AS_NODE, which makes this shell start
REM --- in Node mode and die with "Cannot read properties of undefined
REM --- (reading 'commandLine')". NODE_OPTIONS injects an unrelated shim.
set "ELECTRON_RUN_AS_NODE="
set "NODE_OPTIONS="

REM --- GitHub release downloads are slow from here, so pull binaries from the
REM --- npmmirror mirrors.
set "ELECTRON_MIRROR=https://npmmirror.com/mirrors/electron/"
set "ELECTRON_BUILDER_BINARIES_MIRROR=https://npmmirror.com/mirrors/electron-builder-binaries/"

REM --- Default is an isolated data home: the installed Studio holds a
REM --- single-instance lock per data home, and a second launch against the same
REM --- home only raises the existing window and exits.
if /i "%~1"=="--shared" (
  set "REASONIX_HOME="
) else if not defined REASONIX_HOME (
  set "REASONIX_HOME=%LOCALAPPDATA%\reasonix-studio-dev"
)

if /i "%~1"=="--rebuild" (
  if exist "%WEB_DIR%\dist" rmdir /s /q "%WEB_DIR%\dist"
  if exist "%HOST_BIN%" del /q "%HOST_BIN%"
)

set "HOME_LABEL=%REASONIX_HOME%"
if not defined HOME_LABEL set "HOME_LABEL=default - same data as the installed Studio"

echo.
echo == root      : %ROOT%
echo == data home : %HOME_LABEL%
if exist "%ELECTRON_BIN%" (echo == electron  : built) else (echo == electron  : missing)
if /i "%~1"=="--check" goto :eof
echo == rebuild   : SPA + kernel host (incremental)

REM --- Electron is only a shell; a missing binary cannot be launched around, so
REM --- fetch it before anything that costs time can fail ahead of it.
if not exist "%ELECTRON_BIN%" goto :install_electron

:build_web
echo.
echo == building SPA (needs pnpm 10)
pushd "%WEB_DIR%" || goto :fail
call pnpm install --frozen-lockfile || (popd & goto :fail)
call pnpm build || (popd & goto :fail)
popd

:build_host
echo.
echo == building kernel host (needs Go, CGO_ENABLED=0)
pushd "%ROOT%" || goto :fail
set "CGO_ENABLED=0"
REM --- The output path must not end in a backslash: cmd hands it to Go as
REM --- "desktop\electron\bin\", where \" is an escaped quote, so the path
REM --- swallows the package argument and Go builds the empty root instead
REM --- ("no Go files in ...").
call go build -ldflags "-s -w" -o desktop\electron\bin\reasonix-studio-host.exe .\cmd\reasonix-studio-host || (popd & goto :fail)
popd

if exist "%ELECTRON_BIN%" goto :run

:install_electron
echo.
echo == installing Electron shell
pushd "%ELECTRON_DIR%" || goto :fail
call pnpm install --frozen-lockfile || (popd & goto :fail)
if not exist "%ELECTRON_BIN%" node node_modules\electron\install.js || (popd & goto :fail)
popd
goto :build_web

:run
echo.
echo == starting Reasonix Studio (close the window to exit)
pushd "%ELECTRON_DIR%" || goto :fail
call pnpm start
popd
goto :eof

:fail
echo.
echo !! step failed - see the output above
exit /b 1
