#Requires -Version 7
[CmdletBinding()]
param([switch]$NativeOnly)
$ErrorActionPreference='Stop'
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
$old=$env:CGO_ENABLED
try {
    $env:CGO_ENABLED='0'
    $root=(Get-Location).Path
    $baseName='OWStats'
    $buildArgs=@()
    if($NativeOnly){
        $baseName='OWStats-native'
        $buildArgs=@('-tags','nativeonly')
    }
    $exe=Join-Path $root "dist\$baseName.exe"
    $artifact=& .\scripts\test-release.ps1 -Path $exe
    $modules=go list -deps @buildArgs -f '{{if .Module}}{{if not .Module.Main}}{{.Module.Path}}|{{.Module.Version}}|{{.Module.Dir}}{{end}}{{end}}' ./cmd/owstats | Sort-Object -Unique
    if($LASTEXITCODE -ne 0){throw '读取依赖失败'}
    $notice=[Collections.Generic.List[string]]::new()
    $notice.Add([IO.File]::ReadAllText((Join-Path $root 'docs\KNOWLEDGE_NOTICE.txt')))
    $notice.Add([IO.File]::ReadAllText((Join-Path $root 'docs\OFFICIAL_ICONS.md')))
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
    $noticeBytes=[Text.Encoding]::UTF8.GetBytes(($notice -join [Environment]::NewLine))
    $archive=Join-Path $root "dist\$baseName-win-x64.zip"
    $temp=[IO.Path]::Combine($root,'dist',[IO.Path]::GetRandomFileName())
    $allowed='OWStats.exe','portable.flag','使用说明.txt','LICENSE','THIRD_PARTY_NOTICES.txt'
    try {
        $zip=[IO.Compression.ZipFile]::Open($temp,[IO.Compression.ZipArchiveMode]::Create)
        try{
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,$exe,'OWStats.exe')
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,(Join-Path $root 'docs\QUICKSTART.txt'),'使用说明.txt')
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip,(Join-Path $root 'LICENSE'),'LICENSE')
            $noticeStream=$zip.CreateEntry('THIRD_PARTY_NOTICES.txt').Open()
            try{$noticeStream.Write($noticeBytes,0,$noticeBytes.Length)}finally{$noticeStream.Dispose()}
            [void]$zip.CreateEntry('portable.flag')
        } finally {$zip.Dispose()}
        $zip=[IO.Compression.ZipFile]::OpenRead($temp)
        try {
            if(Compare-Object -CaseSensitive $allowed $zip.Entries.FullName){throw '压缩包内文件不符合交付清单'}
            if($zip.GetEntry('portable.flag').Length -ne 0){throw '便携标志必须为空'}
            if($zip.GetEntry('THIRD_PARTY_NOTICES.txt').Length -ne $noticeBytes.Length){throw '第三方许可清单长度不一致'}
            $exeStream=$zip.GetEntry('OWStats.exe').Open()
            try{$digest=(Get-FileHash -InputStream $exeStream -Algorithm SHA256).Hash}finally{$exeStream.Dispose()}
            if($digest -ne $artifact.SHA256){throw '压缩包内程序校验不一致'}
        } finally {$zip.Dispose()}
        [IO.File]::Move($temp,$archive,$true)
    } finally {if(Test-Path -LiteralPath $temp -PathType Leaf){Remove-Item -LiteralPath $temp}}
    Get-Item -LiteralPath $archive|Select-Object Name,Length
    Get-FileHash -LiteralPath $archive -Algorithm SHA256|Format-List
} finally {$env:CGO_ENABLED=$old;Pop-Location}
