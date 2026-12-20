#Requires -Version 7
$ErrorActionPreference='Stop'
$root=Split-Path -Parent $PSScriptRoot
Add-Type -AssemblyName System.Drawing
$source=[Drawing.Image]::FromFile((Join-Path $root 'assets\logo.png'))
$sizes=16,20,24,32,40,48,64,96,128,256
$variants=[Collections.Generic.List[byte[]]]::new()
try {
    foreach($size in $sizes){
        $image=[Drawing.Bitmap]::new($size,$size,[Drawing.Imaging.PixelFormat]::Format32bppArgb)
        $g=[Drawing.Graphics]::FromImage($image)
        $stream=[IO.MemoryStream]::new()
        try {
            $g.InterpolationMode=[Drawing.Drawing2D.InterpolationMode]::HighQualityBicubic
            $g.PixelOffsetMode=[Drawing.Drawing2D.PixelOffsetMode]::HighQuality
            $g.CompositingQuality=[Drawing.Drawing2D.CompositingQuality]::HighQuality
            $g.DrawImage($source,0,0,$size,$size)
            $image.Save($stream,[Drawing.Imaging.ImageFormat]::Png)
            $variants.Add($stream.ToArray())
            if($size -eq 256){[IO.File]::WriteAllBytes((Join-Path $root 'web\logo.png'),$stream.ToArray())}
        } finally { $stream.Dispose();$g.Dispose();$image.Dispose() }
    }
} finally { $source.Dispose() }
$writer=[IO.BinaryWriter]::new([IO.File]::Create((Join-Path $root 'assets\app.ico')))
try {
    $writer.Write([uint16]0);$writer.Write([uint16]1);$writer.Write([uint16]$sizes.Count)
    $offset=6+16*$sizes.Count
    for($i=0;$i -lt $sizes.Count;$i++){
        $s=[byte]($sizes[$i] -band 255)
        $writer.Write($s);$writer.Write($s);$writer.Write([uint16]0)
        $writer.Write([uint16]1);$writer.Write([uint16]32)
        $writer.Write([uint32]$variants[$i].Length);$writer.Write([uint32]$offset)
        $offset+=$variants[$i].Length
    }
    foreach($variant in $variants){$writer.Write($variant)}
} finally {$writer.Dispose()}
Push-Location -LiteralPath (Join-Path $root 'assets')
try {
    windres --codepage=65001 -i app.rc -O coff -o ..\internal\desktop\app_windows_amd64.syso
    if($LASTEXITCODE -ne 0){throw 'Windows 图标资源生成失败'}
} finally {Pop-Location}
