# Build & Deployment Guide

Comprehensive guide for building and deploying the MITM Domain Fronting Proxy.

## Table of Contents

1. [Quick Build](#quick-build)
2. [Manual Build](#manual-build)
3. [Cross-Platform Compilation](#cross-platform-compilation)
4. [Production Deployment](#production-deployment)
5. [Running as a Service](#running-as-a-service)
6. [Docker Deployment](#docker-deployment)

---

## Quick Build

### Windows

```powershell
# Using automated setup script (recommended)
.\setup.ps1

# This creates: mitm.exe
```

### Linux/macOS

```bash
# Install Go if not already installed
# https://go.dev/dl/

# Build
go mod download
go build -o mitm

# Generate certificates
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 \
  -subj "/CN=My Local MITM CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout mycert.key -out mycert.crt
```

---

## Manual Build

### Prerequisites

**Go 1.21 or higher:**
```powershell
# Check version
go version

# Should output: go version go1.21.x ...
```

**OpenSSL:**
```powershell
# Check if installed
openssl version

# If not found, install:
# Windows: https://slproweb.com/products/Win32OpenSSL.html
# Or: winget install OpenSSL.Light
```

### Step-by-Step Build

```powershell
# 1. Navigate to project directory
cd D:\mitm

# 2. Initialize Go module (if starting fresh)
go mod init mitm-fronting

# 3. Add dependencies
go get github.com/refraction-networking/utls@latest

# 4. Download dependencies
go mod download

# 5. Verify dependencies
go mod verify

# 6. Build
go build -o mitm.exe main.go

# 7. Test build
.\mitm.exe --help  # Will fail (no --help implemented), but binary works
```

### Build Flags

**Standard build:**
```powershell
go build -o mitm.exe main.go
```

**Optimized build (smaller binary):**
```powershell
go build -ldflags="-s -w" -o mitm.exe main.go
# -s: Strip symbol table
# -w: Strip DWARF debugging info
# Result: ~50% smaller binary
```

**Static build (no external dependencies):**
```powershell
$env:CGO_ENABLED="0"
go build -ldflags="-s -w" -o mitm.exe main.go
```

---

## Cross-Platform Compilation

Build for different platforms from Windows:

### Linux (amd64)

```powershell
$env:GOOS="linux"
$env:GOARCH="amd64"
go build -o mitm-linux-amd64 main.go
```

### Linux (arm64, e.g., Raspberry Pi)

```powershell
$env:GOOS="linux"
$env:GOARCH="arm64"
go build -o mitm-linux-arm64 main.go
```

### macOS (Intel)

```powershell
$env:GOOS="darwin"
$env:GOARCH="amd64"
go build -o mitm-darwin-amd64 main.go
```

### macOS (Apple Silicon)

```powershell
$env:GOOS="darwin"
$env:GOARCH="arm64"
go build -o mitm-darwin-arm64 main.go
```

### Android (Termux)

```powershell
$env:GOOS="android"
$env:GOARCH="arm64"
go build -o mitm-android-arm64 main.go
```

### Build All Platforms (script)

```powershell
# build-all.ps1
$platforms = @(
    @{OS="windows"; ARCH="amd64"; EXT=".exe"},
    @{OS="linux"; ARCH="amd64"; EXT=""},
    @{OS="linux"; ARCH="arm64"; EXT=""},
    @{OS="darwin"; ARCH="amd64"; EXT=""},
    @{OS="darwin"; ARCH="arm64"; EXT=""}
)

foreach ($p in $platforms) {
    $env:GOOS = $p.OS
    $env:GOARCH = $p.ARCH
    $output = "mitm-$($p.OS)-$($p.ARCH)$($p.EXT)"
    
    Write-Host "Building $output..." -ForegroundColor Green
    go build -ldflags="-s -w" -o $output main.go
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "✓ Built $output" -ForegroundColor Green
    } else {
        Write-Host "✗ Failed to build $output" -ForegroundColor Red
    }
}

# Reset environment
Remove-Item Env:\GOOS -ErrorAction SilentlyContinue
Remove-Item Env:\GOARCH -ErrorAction SilentlyContinue
```

---

## Production Deployment

### Systemd Service (Linux)

Create `/etc/systemd/system/mitm-proxy.service`:

```ini
[Unit]
Description=MITM Domain Fronting Proxy
After=network.target

[Service]
Type=simple
User=proxy
Group=proxy
WorkingDirectory=/opt/mitm
ExecStart=/opt/mitm/mitm
Restart=on-failure
RestartSec=5

# Security hardening
NoNewPrivileges=true
PrivateTmp=true
ProtectSystem=strict
ProtectHome=true
ReadWritePaths=/opt/mitm

[Install]
WantedBy=multi-user.target
```

Setup:
```bash
# Create user
sudo useradd -r -s /bin/false proxy

# Install files
sudo mkdir -p /opt/mitm
sudo cp mitm mycert.crt mycert.key /opt/mitm/
sudo chown -R proxy:proxy /opt/mitm
sudo chmod 600 /opt/mitm/mycert.key

# Enable and start
sudo systemctl enable mitm-proxy
sudo systemctl start mitm-proxy

# Check status
sudo systemctl status mitm-proxy
```

### Windows Service (NSSM)

```powershell
# 1. Download NSSM: https://nssm.cc/download
# 2. Install as service

nssm install MITMProxy "D:\mitm\mitm.exe"
nssm set MITMProxy AppDirectory "D:\mitm"
nssm set MITMProxy Description "MITM Domain Fronting Proxy"
nssm set MITMProxy Start SERVICE_AUTO_START

# Start service
nssm start MITMProxy

# Check status
nssm status MITMProxy
```

### macOS Launch Daemon

Create `/Library/LaunchDaemons/com.mitm.proxy.plist`:

```xml
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>Label</key>
    <string>com.mitm.proxy</string>
    <key>ProgramArguments</key>
    <array>
        <string>/usr/local/bin/mitm</string>
    </array>
    <key>WorkingDirectory</key>
    <string>/usr/local/etc/mitm</string>
    <key>RunAtLoad</key>
    <true/>
    <key>KeepAlive</key>
    <true/>
    <key>StandardOutPath</key>
    <string>/var/log/mitm-proxy.log</string>
    <key>StandardErrorPath</key>
    <string>/var/log/mitm-proxy-error.log</string>
</dict>
</plist>
```

Setup:
```bash
# Install
sudo cp mitm /usr/local/bin/
sudo mkdir -p /usr/local/etc/mitm
sudo cp mycert.crt mycert.key /usr/local/etc/mitm/
sudo chmod 600 /usr/local/etc/mitm/mycert.key

# Load daemon
sudo launchctl load /Library/LaunchDaemons/com.mitm.proxy.plist

# Check status
sudo launchctl list | grep mitm
```

---

## Docker Deployment

### Dockerfile

Create `Dockerfile`:

```dockerfile
FROM golang:1.21-alpine AS builder

# Install build dependencies
RUN apk add --no-cache git

# Set working directory
WORKDIR /build

# Copy go mod files
COPY go.mod go.sum ./
RUN go mod download

# Copy source
COPY main.go ./

# Build
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o mitm main.go

# Runtime image
FROM alpine:latest

# Install CA certificates and OpenSSL
RUN apk --no-cache add ca-certificates openssl

WORKDIR /app

# Copy binary
COPY --from=builder /build/mitm .

# Copy or generate certificates
COPY mycert.crt mycert.key ./

# Expose proxy port
EXPOSE 10808

# Run
CMD ["./mitm"]
```

### Build and Run

```bash
# Build image
docker build -t mitm-proxy:latest .

# Run container
docker run -d \
  --name mitm-proxy \
  -p 10808:10808 \
  -v $(pwd)/mycert.crt:/app/mycert.crt:ro \
  -v $(pwd)/mycert.key:/app/mycert.key:ro \
  --restart unless-stopped \
  mitm-proxy:latest

# View logs
docker logs -f mitm-proxy
```

### Docker Compose

Create `docker-compose.yml`:

```yaml
version: '3.8'

services:
  mitm-proxy:
    build: .
    container_name: mitm-proxy
    ports:
      - "10808:10808"
    volumes:
      - ./mycert.crt:/app/mycert.crt:ro
      - ./mycert.key:/app/mycert.key:ro
    restart: unless-stopped
    environment:
      - TZ=UTC
    networks:
      - proxy-net

networks:
  proxy-net:
    driver: bridge
```

Run:
```bash
docker-compose up -d
```

---

## Optimization

### Profile-Guided Optimization (PGO)

```bash
# 1. Build with profiling
go build -o mitm-instrumented main.go

# 2. Run and generate profile
./mitm-instrumented &
MITM_PID=$!

# Generate some traffic...
curl -x http://127.0.0.1:10808 https://google.com
# ... more requests ...

kill $MITM_PID

# 3. Rebuild with profile
go build -pgo=default.pgo -o mitm main.go
```

### Memory Optimization

Add to `main.go`:

```go
import "runtime/debug"

func init() {
    // Reduce GC overhead
    debug.SetGCPercent(50)
    
    // Limit memory
    debug.SetMemoryLimit(100 * 1024 * 1024) // 100MB
}
```

---

## Troubleshooting Build Issues

### "package github.com/refraction-networking/utls: no such file or directory"

```bash
go mod tidy
go get github.com/refraction-networking/utls@latest
go mod download
```

### "build constraints exclude all Go files"

Wrong GOOS/GOARCH combination. Reset:
```bash
unset GOOS GOARCH  # Linux/macOS
Remove-Item Env:\GOOS, Env:\GOARCH  # Windows
```

### "undefined: utls.HelloChrome_Auto"

Old version of utls. Update:
```bash
go get -u github.com/refraction-networking/utls
go mod tidy
```

### Large binary size

Use build flags:
```bash
go build -ldflags="-s -w" -trimpath -o mitm main.go
```

Then compress with UPX:
```bash
upx --best mitm
```

---

## Verification

After building, verify the binary:

```powershell
# Check binary exists
Test-Path .\mitm.exe

# Check dependencies (should show no external DLLs)
dumpbin /dependents mitm.exe  # Windows
ldd mitm                       # Linux
otool -L mitm                  # macOS

# Test run
.\mitm.exe
# Should output: "✓ Proxy listening on 127.0.0.1:10808"
```

---

## Distribution

Create a release package:

```powershell
# Windows distribution
$version = "1.0.0"
$archive = "mitm-windows-amd64-v$version.zip"

# Create clean directory
New-Item -ItemType Directory -Path "release" -Force
Copy-Item mitm.exe, README.md, QUICKSTART.md, setup.ps1, run.ps1 release/

# Create archive
Compress-Archive -Path release\* -DestinationPath $archive

# Calculate checksum
Get-FileHash $archive -Algorithm SHA256 | Format-List
```

Include in release:
- ✓ Binary (mitm.exe)
- ✓ README.md
- ✓ QUICKSTART.md
- ✓ setup.ps1
- ✓ run.ps1
- ✗ **NOT** mycert.key (users generate their own!)

---

**Happy Building! 🔨**
