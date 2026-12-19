#Requires -Version 7
[CmdletBinding()]
param([switch]$RefreshIcon,[switch]$SkipTests,[switch]$NativeOnly,[string]$Name='OWStats.exe')
$buildArgs=@()
if($NativeOnly){
    $buildArgs=@('-tags','nativeonly')
    if(!$PSBoundParameters.ContainsKey('Name')){$Name='OWStats-native.exe'}
}
$ErrorActionPreference='Stop'
if($Name -notmatch '^[a-zA-Z0-9_.-]+\.exe$'){throw '文件名需为 .exe 且不含路径'}
$oldCGO=$env:CGO_ENABLED
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
try {
    $env:CGO_ENABLED='0'
    if((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64'){throw '请使用 Windows amd64 Go 工具链'}
    if($RefreshIcon -or !(Test-Path -LiteralPath 'cmd\owstats\app_windows_amd64.syso')){& "$PSScriptRoot\icons.ps1"}
    if(!$SkipTests){
        go test @buildArgs ./...
        if($LASTEXITCODE -ne 0){throw 'Go 测试失败'}
        go vet @buildArgs ./...
        if($LASTEXITCODE -ne 0){throw '静态检查失败'}
        if(Get-Command node -ErrorAction SilentlyContinue){
            foreach($js in @('web/format.js','web/views.js','web/icons.js','web/app.js')){
                node --check $js
                if($LASTEXITCODE -ne 0){throw "界面语法检查失败: $js"}
            }
            node --test scripts/signin.test.mjs scripts/frontend.test.mjs
            if($LASTEXITCODE -ne 0){throw '前端测试失败'}
        }
    }
    New-Item -ItemType Directory -Force -Path dist | Out-Null
    $out=Join-Path 'dist' $Name
    go build @buildArgs -trimpath -buildvcs=false -ldflags '-H=windowsgui -s -w' -o $out ./cmd/owstats
    if($LASTEXITCODE -ne 0){throw '构建失败，如程序正在运行请从托盘退出后再构建'}
    Get-Item -LiteralPath $out | Select-Object FullName,Length
    Get-FileHash -LiteralPath $out -Algorithm SHA256 | Format-List
} finally { $env:CGO_ENABLED=$oldCGO;Pop-Location }
