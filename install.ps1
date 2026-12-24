# Install Kronk for Windows. Run 'kronk setup' separately to enable scheduling.
param(
    [string]$Version = "latest",
    [string]$InstallDir = "$env:USERPROFILE\bin",
    [switch]$NoPath
)

$ErrorActionPreference = "Stop"
$repo = "janpgu/kronk"

if ($Version -eq "latest") {
    $Version = (Invoke-RestMethod "https://api.github.com/repos/$repo/releases/latest").tag_name
}
if ($Version -notmatch '^v?\d+\.\d+\.\d+$') {
    throw "Expected a release version such as v0.4.0."
}
$number = $Version.TrimStart('v')

$machine = $env:PROCESSOR_ARCHITEW6432
if (-not $machine) { $machine = $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($machine) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default { throw "Unsupported Windows architecture: $machine" }
}

$base = "https://github.com/$repo/releases/download/v$number"
$archive = "kronk-$number-windows-$arch.zip"
$temp = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString())
New-Item -ItemType Directory -Path $temp | Out-Null
try {
    $zip = Join-Path $temp $archive
    $checksums = Join-Path $temp "checksums.txt"
    Invoke-WebRequest -Uri "$base/$archive" -OutFile $zip -UseBasicParsing
    Invoke-WebRequest -Uri "$base/checksums.txt" -OutFile $checksums -UseBasicParsing

    $hash = (Get-FileHash -LiteralPath $zip -Algorithm SHA256).Hash
    if ((Get-Content -LiteralPath $checksums) -notcontains "$hash  $archive") {
        throw "SHA-256 verification failed for $archive."
    }

    $unpacked = Join-Path $temp "unpacked"
    Expand-Archive -LiteralPath $zip -DestinationPath $unpacked
    $files = @((Join-Path $unpacked "kronk.exe"))
    # Older releases shipped only the CLI.
    if ([version]$number -gt [version]"0.4.0") {
        $files += Join-Path $unpacked "kronk-tick.exe"
    }
    foreach ($file in $files) {
        if (-not (Test-Path -LiteralPath $file -PathType Leaf)) {
            throw "Release archive is missing $(Split-Path -Leaf $file)."
        }
    }
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -LiteralPath $files -Destination $InstallDir -Force
} finally {
    Remove-Item -LiteralPath $temp -Recurse -Force
}

if (-not $NoPath) {
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    if (($userPath -split ';') -notcontains $InstallDir) {
        [Environment]::SetEnvironmentVariable("Path", "$userPath;$InstallDir", "User")
    }
    if (($env:Path -split ';') -notcontains $InstallDir) {
        $env:Path = "$env:Path;$InstallDir"
    }
}

Write-Host "Installed Kronk $number in $InstallDir."
Write-Host "To enable automatic scheduling, run 'kronk setup'."
