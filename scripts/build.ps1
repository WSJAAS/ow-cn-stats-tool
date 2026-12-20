#Requires -Version 7
[CmdletBinding()]
param([switch]$RefreshIcon,[switch]$SkipTests,[switch]$NativeOnly,[string]$Name='OWStats.exe',[switch]$Sign)
$buildArgs=@()
if($NativeOnly){
    $buildArgs=@('-tags','nativeonly')
    if(!$PSBoundParameters.ContainsKey('Name')){$Name='OWStats-native.exe'}
}
$ErrorActionPreference='Stop'
if($Name -notmatch '^[a-zA-Z0-9_.-]+\.exe$'){throw '文件名需为 .exe 且不含路径'}
if($Sign){
    if($NativeOnly){throw '-Sign 仅适用于标准版'}
    $now=Get-Date
    $certs=@(Get-ChildItem -LiteralPath 'Cert:\CurrentUser\My' -CodeSigningCert | Where-Object {
        $_.HasPrivateKey -and $_.NotBefore -le $now -and $_.NotAfter -gt $now -and
        $_.EnhancedKeyUsageList.ObjectId -contains '1.3.6.1.5.5.7.3.3'
    })
    if($certs.Count -ne 1){throw "需要当前用户唯一有效且带私钥的代码签名证书，找到 $($certs.Count) 张"}
    $signer=$certs[0]
}
$oldCGO=$env:CGO_ENABLED
Push-Location -LiteralPath (Split-Path -Parent $PSScriptRoot)
try {
    $env:CGO_ENABLED='0'
    if((go env GOOS) -ne 'windows' -or (go env GOARCH) -ne 'amd64'){throw '请使用 Windows amd64 Go 工具链'}
    if($RefreshIcon -or !(Test-Path -LiteralPath 'internal\desktop\app_windows_amd64.syso')){& "$PSScriptRoot\icons.ps1"}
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
    if($Sign){
        $exe=(Resolve-Path -LiteralPath $out).Path
        Set-AuthenticodeSignature -LiteralPath $exe -Certificate $signer -HashAlgorithm SHA256 | Out-Null
        # Reopen the EXE. PowerShell's coarse NotTrusted status alone cannot
        # distinguish an untrusted development root from explicit distrust.
        $stream=[IO.File]::OpenRead($exe)
        try{$signature=[Microsoft.Security.Extensions.FileSignatureInfo]::GetFromFileStream($stream)}
        finally{$stream.Dispose()}
        # WinTrust can return Kind=None and State=Unsigned for an embedded
        # signature chained to an untrusted root. Check the PE and the
        # signer separately, and accept only that specific policy failure.
        $embedded=Get-AuthenticodeSignature -LiteralPath $exe
        if($embedded.SignatureType -ne 'Authenticode' -or
           $embedded.SignerCertificate.Thumbprint -ne $signer.Thumbprint -or
           $signature.SigningCertificate.Thumbprint -ne $signer.Thumbprint){
            throw 'EXE 缺少内嵌签名或签名证书与所选证书不一致'
        }
        if($signature.StateReason -eq 'UntrustedRoot' -and $signer.Subject -eq $signer.Issuer){
            Write-Warning '已确认本机开发证书的内嵌签名，Windows 不信任此证书。未更改系统信任，未添加时间戳。'
        }elseif($embedded.Status -ne 'Valid'){
            throw "Authenticode 校验失败 $($signature.State) / $($signature.StateReason)"
        }else{
            Write-Host '标准版 SHA-256 代码签名校验通过，未添加时间戳。'
        }
    }
    Get-Item -LiteralPath $out | Select-Object FullName,Length
    Get-FileHash -LiteralPath $out -Algorithm SHA256 | Format-List
} finally { $env:CGO_ENABLED=$oldCGO;Pop-Location }
