# Windows x64; the headers are provided under the ONNX Runtime MIT license.
param([string]$Zig = "zig")
$ErrorActionPreference = "Stop"
$Zig = (Get-Command $Zig).Source
Push-Location -LiteralPath $PSScriptRoot
try {
    New-Item -ItemType Directory -Path .build -Force | Out-Null
    & $Zig c++ -target x86_64-windows-gnu -std=c++17 -O2 -s -DNDEBUG -w -Ivendor bridge.cpp -o .build/hs-chiaki.exe
    if ($LASTEXITCODE -ne 0) { throw "Building hs-chiaki.exe failed" }
    New-Item -ItemType Directory -Path ../../voices/CHiAKi -Force | Out-Null
    Copy-Item -LiteralPath .build/hs-chiaki.exe -Destination ../../voices/CHiAKi/hs-chiaki.exe -Force
} finally {
    Pop-Location
}

