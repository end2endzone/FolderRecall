$ErrorActionPreference = "Stop"

# Get the projet's root directory
$ProjectRoot = Convert-Path("$PSScriptRoot/../..")

Set-Location $ProjectRoot

# go test -v ./...
gotestsum --format github-actions --junitfile test-report.xml
if ($LASTEXITCODE -ne 0) {
    throw "Failed to build test or a test has failed: exit code $LASTEXITCODE"
}
