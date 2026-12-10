$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Install Go 1.25.8 or newer from https://go.dev/dl/ first.'
}
$env:CGO_ENABLED = '0'
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
go mod tidy
if ($LASTEXITCODE -ne 0) { throw 'go mod tidy failed' }
go test ./...
if ($LASTEXITCODE -ne 0) { throw 'Tests failed (run this script on Windows x64)' }
go build -trimpath -o tdl-forumclone.exe .
if ($LASTEXITCODE -ne 0) { throw 'Build failed' }
Write-Host 'Build complete: tdl-forumclone.exe'
Write-Host 'Install with: tdl extension install --force .\tdl-forumclone.exe'
