@echo off
cd /d "%~dp0"
set GOOS=windows
set GOARCH=amd64
set CGO_ENABLED=0
go build -trimpath -ldflags="-H windowsgui -s -w" -o ControleVacinal.exe .
if errorlevel 1 (echo Falha na compilacao. Verifique se o Go esta instalado.) else (echo ControleVacinal.exe compilado.)
pause
