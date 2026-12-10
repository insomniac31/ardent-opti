#!/bin/sh
# Builds dist/ArdentOpti.exe and dist/ArdentOpti-Setup.exe (Windows x64) from Linux/macOS.
set -e
cd "$(dirname "$0")"
mkdir -p dist
VERSION=$(sed -n 's/^const appVersion = "\(.*\)"/\1/p' app/core.go)
python3 -I tools/mkres.py dist/ArdentOpti.ico app/rsrc_windows_amd64.syso setup/rsrc_windows_amd64.syso "$VERSION"
go test ./app/ ./setup/ ./ngui/
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/ArdentOpti.exe ./app
mkdir -p setup/payload && cp dist/ArdentOpti.exe setup/payload/ArdentOpti.exe
GOOS=windows GOARCH=amd64 go vet -composites=false ./app/ ./setup/ ./ngui/ 2>&1 | grep -v "possible misuse\|^#" || true
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o dist/ArdentOpti-Setup.exe ./setup
(cd dist && sha256sum ArdentOpti-Setup.exe | cut -d' ' -f1 > ArdentOpti-Setup.exe.sha256)
echo "Ardent Opti $VERSION"
ls -la dist
