# Exercise the installer offline without modifying PATH or registering tasks.
$ErrorActionPreference = "Stop"
$installer = Join-Path $PSScriptRoot "../install.ps1"
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
$target = Join-Path $root "Test Install"
$oldArch = $env:PROCESSOR_ARCHITEW6432
New-Item -ItemType Directory -Path $root | Out-Null

function Invoke-RestMethod($Uri) {
    return @{ tag_name = "v1.2.3" }
}

function Invoke-WebRequest($Uri, $OutFile, [switch]$UseBasicParsing) {
    switch ($Uri) {
        "https://github.com/janpgu/kronk/releases/download/v1.2.3/$asset" {
            Copy-Item -LiteralPath $fixture -Destination $OutFile
        }
        "https://github.com/janpgu/kronk/releases/download/v1.2.3/checksums.txt" {
            "$expected  $asset" | Set-Content -LiteralPath $OutFile -Encoding ascii
        }
        default { throw "Unexpected URL: $Uri" }
    }
}

try {
    foreach ($arch in "amd64", "arm64") {
        $env:PROCESSOR_ARCHITEW6432 = $arch.ToUpperInvariant()
        $asset = "kronk-1.2.3-windows-$arch.zip"
        $fixture = Join-Path $root $asset
        $exe = Join-Path $root "kronk.exe"
        Set-Content -LiteralPath $exe -Value $arch
        Compress-Archive -LiteralPath $exe -DestinationPath $fixture
        $expected = (Get-FileHash -LiteralPath $fixture).Hash.ToLowerInvariant()
        & $installer -InstallDir $target -NoPath
        if ((Get-Content -LiteralPath (Join-Path $target "kronk.exe")) -ne $arch) {
            throw "Wrong executable installed for $arch"
        }
        if (@(Get-ChildItem -LiteralPath $target -Force).Count -ne 1) {
            throw "Expected only kronk.exe in the installation"
        }
    }

    $expected = "0" * 64
    try {
        & $installer -Version "1.2.3" -InstallDir $target -NoPath
        throw "Installer accepted a bad checksum"
    } catch {
        if ($_.Exception.Message -notlike "SHA-256 verification failed*") { throw }
    }
} finally {
    $env:PROCESSOR_ARCHITEW6432 = $oldArch
    Remove-Item -LiteralPath $root -Recurse -Force
}
