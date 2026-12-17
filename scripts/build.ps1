$ErrorActionPreference = "Stop"
Set-Location (Join-Path $PSScriptRoot "..")
New-Item -ItemType Directory -Force -Path dist | Out-Null
$env:CGO_ENABLED = "0"
function Invoke-CreativeGoBuild([string] $Target, [string] $Package) {
    go build -trimpath -buildvcs=false -o $Target $Package
    if ($LASTEXITCODE -ne 0) { throw "Build failed for $Target" }
}
$oldOS = $env:GOOS
$oldArch = $env:GOARCH
try {
    Invoke-CreativeGoBuild "dist/creative.exe" "./cmd/creative"
    foreach ($platform in @("windows", "linux", "darwin")) {
        foreach ($arch in @("amd64", "arm64")) {
            $env:GOOS = $platform
            $env:GOARCH = $arch
            $ext = if ($platform -eq "windows") { ".exe" } else { "" }
            Invoke-CreativeGoBuild "dist/creative-$platform-$arch$ext" "./cmd/creative"
        }
    }
    $env:GOARCH = "wasm"
    $env:GOOS = "js"
    Invoke-CreativeGoBuild "dist/policy.wasm" "./cmd/policywasm"
    $env:GOOS = "wasip1"
    Invoke-CreativeGoBuild "dist/policy-wasi.wasm" "./cmd/wasi"
} finally {
    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch
}
