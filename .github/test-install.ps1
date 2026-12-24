# Exercise the installer offline without modifying PATH or registering tasks.
$ErrorActionPreference = "Stop"
$installer = Join-Path $PSScriptRoot "../install.ps1"
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
$target = Join-Path $root "Test Install"
$oldArch = $env:PROCESSOR_ARCHITEW6432
$release = "1.2.3"
New-Item -ItemType Directory -Path $root | Out-Null

function Invoke-RestMethod($Uri) {
    return @{ tag_name = "v$release" }
}

function Invoke-WebRequest($Uri, $OutFile, [switch]$UseBasicParsing) {
    switch ($Uri) {
        "https://github.com/janpgu/kronk/releases/download/v$release/$asset" {
            Copy-Item -LiteralPath $fixture -Destination $OutFile
        }
        "https://github.com/janpgu/kronk/releases/download/v$release/checksums.txt" {
            "$expected  $asset" | Set-Content -LiteralPath $OutFile -Encoding ascii
        }
        default { throw "Unexpected URL: $Uri" }
    }
}

try {
    foreach ($arch in "amd64", "arm64") {
        $env:PROCESSOR_ARCHITEW6432 = $arch.ToUpperInvariant()
        $asset = "kronk-$release-windows-$arch.zip"
        $fixture = Join-Path $root $asset
        $exe = Join-Path $root "kronk.exe"
        Set-Content -LiteralPath $exe -Value $arch
        $launcher = Join-Path $root "kronk-tick.exe"
        Set-Content -LiteralPath $launcher -Value "launcher-$arch"
        Compress-Archive -LiteralPath $exe, $launcher -DestinationPath $fixture
        $expected = (Get-FileHash -LiteralPath $fixture).Hash.ToLowerInvariant()
        & $installer -InstallDir $target -NoPath
        if ((Get-Content -LiteralPath (Join-Path $target "kronk.exe")) -ne $arch) {
            throw "Wrong executable installed for $arch"
        }
        if ((Get-Content -LiteralPath (Join-Path $target "kronk-tick.exe")) -ne "launcher-$arch") {
            throw "Wrong launcher installed for $arch"
        }
        if (@(Get-ChildItem -LiteralPath $target -Force).Count -ne 2) {
            throw "Expected only the CLI and the native launcher"
        }
    }

    $expected = "0" * 64
    try {
        & $installer -Version "1.2.3" -InstallDir $target -NoPath
        throw "Installer accepted a bad checksum"
    } catch {
        if ($_.Exception.Message -notlike "SHA-256 verification failed*") { throw }
    }

    Compress-Archive -LiteralPath $exe -DestinationPath $fixture -Force
    $expected = (Get-FileHash -LiteralPath $fixture).Hash.ToLowerInvariant()
    $legacy = Join-Path $root "CLI only"
    try {
        & $installer -InstallDir $legacy -NoPath
        throw "Installer accepted an incomplete release"
    } catch {
        if ($_.Exception.Message -ne "Release archive is missing kronk-tick.exe.") { throw }
    }
    if (Test-Path -LiteralPath $legacy) { throw "Partial install after missing launcher" }

    $release = "0.4.0"
    $asset = "kronk-$release-windows-$arch.zip"
    & $installer -Version "v0.4.0" -InstallDir $legacy -NoPath
    if ((Get-Content -LiteralPath (Join-Path $legacy "kronk.exe")) -ne $arch) {
        throw "Failed to install a legacy CLI-only archive"
    }
} finally {
    $env:PROCESSOR_ARCHITEW6432 = $oldArch
    Remove-Item -LiteralPath $root -Recurse -Force
}
