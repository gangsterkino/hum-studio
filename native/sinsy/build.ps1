# Windows x64. This builds the optional offline singing backend only.
# Requires Zig 0.14.1 on PATH, or .\build.ps1 -Zig C:\path\to\zig.exe
param([string]$Zig = "zig")
$ErrorActionPreference = 'Stop'
$Zig = (Get-Command $Zig).Source
Push-Location -LiteralPath $PSScriptRoot
try {
    $out = "../../voices/NIT-F001"
    $hts = "vendor/lib/hts_engine_API/hts_engine/src"
    $includes = @("-Ivendor/include/sinsy", "-I$hts/include", "-I$hts/lib", "-Ivendor/lib")
    $includes += Get-ChildItem vendor/lib -Directory | ForEach-Object { "-Ivendor/lib/" + $_.Name }
    $cpp = @(Get-ChildItem -Path vendor/lib -Recurse -Filter *.cpp | ForEach-Object { Resolve-Path -LiteralPath $_.FullName -Relative })
    $core = @(Get-ChildItem -Path "$hts/lib" -Filter *.c | ForEach-Object { Resolve-Path -LiteralPath $_.FullName -Relative })
    # Use HTS's non-playing backend. All playback is handled by MyGo.
    $objects = @()
    New-Item -ItemType Directory -Force -Path .build | Out-Null
    foreach ($src in $core) {
        $obj = ".build/" + [IO.Path]::GetFileNameWithoutExtension($src) + ".o"
        & $Zig cc -target x86_64-windows-gnu -O2 -DAUDIO_PLAY_NONE -DNDEBUG @includes -c $src -o $obj
        if ($LASTEXITCODE -ne 0) { throw "Could not build $src" }
        $objects += $obj
    }
    & $Zig c++ -target x86_64-windows-gnu -std=c++14 -O2 -s -DAUDIO_PLAY_NONE -DNDEBUG -Wno-deprecated-declarations @includes bridge.cpp @cpp @objects -o ".build/hs-sinsy.exe"
    if ($LASTEXITCODE -ne 0) { throw "Could not build hs-sinsy.exe" }
    Copy-Item -LiteralPath ".build/hs-sinsy.exe" -Destination "$out/hs-sinsy.exe" -Force
} finally {
    Pop-Location
}
