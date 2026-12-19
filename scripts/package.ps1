#Requires -Version 7
[CmdletBinding()]
param()
$ErrorActionPreference='Stop'
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
$old=$env:CGO_ENABLED
try {
    $env:CGO_ENABLED='0'
    $artifact=& .\scripts\test-release.ps1
    $root=(Get-Location).Path
    $modules=go list -deps -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}' ./cmd/owstats | Sort-Object -Unique
    if($LASTEXITCODE -ne 0){throw '读取依赖失败'}
    $notice=[Collections.Generic.List[string]]::new()
    $notice.Add([IO.File]::ReadAllText((Join-Path $root 'web\fonts\OFL.txt')))
    $notice.Add('Go Runtime')
    $notice.Add([IO.File]::ReadAllText((Join-Path (go env GOROOT) 'LICENSE')))
    foreach($item in $modules){
        $p=$item.Split('|')
        if($p.Count -ne 3){continue}
        $license=Get-ChildItem -LiteralPath $p[2] -File |Where-Object Name -Match '^(LICENSE|COPYING|NOTICE)(\.|$)'
        if(!$license){throw "缺少依赖许可 $($p[0])"}
        foreach($file in $license){
            $notice.Add("$($p[0]) $($p[1])")
            $notice.Add([IO.File]::ReadAllText($file.FullName))
        }
        if($p[0] -eq 'github.com/jchv/go-webview2'){
            $notice.Add('Microsoft WebView2 Loader')
            $notice.Add([IO.File]::ReadAllText((Join-Path $p[2] 'webviewloader\sdk\LICENSE.txt')))
        }
    }
    [IO.File]::WriteAllText((Join-Path $root 'THIRD_PARTY_NOTICES.txt'),($notice -join [Environment]::NewLine))
    $fileName='OWStats-win-x64.zip'
    $archive=Join-Path $root "dist\$fileName"
    $temp=[IO.Path]::Combine($root,'dist',[IO.Path]::GetRandomFileName())
    $allowed='OWStats.exe','portable.flag','使用说明.txt','LICENSE','THIRD_PARTY_NOTICES.txt'
    try {
        $zip=[IO.Compression.ZipFile]::Open($temp,[IO.Compression.ZipArchiveMode]::Create)
        try{
            foreach($mapping in @(@('dist\OWStats.exe','OWStats.exe'),@('docs\QUICKSTART.txt','使用说明.txt'),@('LICENSE','LICENSE'),@('THIRD_PARTY_NOTICES.txt','THIRD_PARTY_NOTICES.txt'))){
                [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,(Join-Path $root $mapping[0]),$mapping[1])
            }
            [void]$zip.CreateEntry('portable.flag')
        } finally {$zip.Dispose()}
        $zip=[IO.Compression.ZipFile]::OpenRead($temp)
        try {
            if(Compare-Object $allowed $zip.Entries.FullName){throw '压缩包内文件不符合交付清单'}
            $exeStream=$zip.GetEntry('OWStats.exe').Open()
            try{$digest=(Get-FileHash -InputStream $exeStream -Algorithm SHA256).Hash}finally{$exeStream.Dispose()}
            if($digest -ne $artifact.SHA256){throw '压缩包内程序校验不一致'}
        } finally {$zip.Dispose()}
        [IO.File]::Move($temp,$archive,$true)
    } finally {if(Test-Path -LiteralPath $temp -PathType Leaf){Remove-Item -LiteralPath $temp}}
    Get-Item -LiteralPath $archive|Select-Object Name,Length
    Get-FileHash -LiteralPath $archive -Algorithm SHA256|Format-List
} finally {$env:CGO_ENABLED=$old;Pop-Location}
