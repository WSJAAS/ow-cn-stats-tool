#Requires -Version 7
[CmdletBinding()]
param([string]$Path=(Join-Path $PSScriptRoot '..\dist\OWStats.exe'))
$ErrorActionPreference='Stop'
$exe=(Resolve-Path -LiteralPath $Path).Path
$bin=[IO.File]::ReadAllBytes($exe)
$pe=[BitConverter]::ToInt32($bin,60)
if([BitConverter]::ToUInt16($bin,$pe+4) -ne 0x8664 -or [BitConverter]::ToUInt16($bin,$pe+92) -ne 2){throw '必须为 Windows x64 GUI 文件'}
$ico=[IO.File]::ReadAllBytes((Resolve-Path -LiteralPath (Join-Path $PSScriptRoot '..\assets\app.ico')).Path)
if([BitConverter]::ToUInt16($ico,4) -ne 10){throw '图标分辨率不完整'}
for($i=0;$i -lt 10;$i++){
    $offset=6+16*$i
    $size=[BitConverter]::ToUInt32($ico,$offset+8)
    $start=[BitConverter]::ToUInt32($ico,$offset+12)
    $encoded=[Text.Encoding]::Latin1.GetString($ico,$start,$size)
    if(![Text.Encoding]::Latin1.GetString($bin).Contains($encoded)){throw "EXE 缺少 ICO 资源 $i"}
}
$meta=Get-Item -LiteralPath $exe
if($meta.VersionInfo.ProductName -ne '守望战报'){throw '文件版本信息缺少产品名'}
[PSCustomObject]@{File=$meta.Name;Bytes=$meta.Length;Architecture='amd64';Subsystem='Windows GUI';Icons=10;SHA256=(Get-FileHash -LiteralPath $exe).Hash}
