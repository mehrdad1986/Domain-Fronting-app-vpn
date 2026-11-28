# Setup script for MITM Domain Fronting Proxy
# Run as Administrator for system-wide certificate installation

Write-Host "╔════════════════════════════════════════════════════════════════╗" -ForegroundColor Cyan
Write-Host "║      MITM Domain Fronting Proxy - Setup Script                ║" -ForegroundColor Cyan
Write-Host "╚════════════════════════════════════════════════════════════════╝" -ForegroundColor Cyan
Write-Host ""

# Check if running as Administrator
$isAdmin = ([Security.Principal.WindowsPrincipal] [Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)

if (-not $isAdmin) {
    Write-Host "⚠️  Warning: Not running as Administrator" -ForegroundColor Yellow
    Write-Host "   System-wide certificate installation requires admin rights" -ForegroundColor Yellow
    Write-Host "   Current user installation will proceed..." -ForegroundColor Yellow
    Write-Host ""
}

# Step 1: Check for OpenSSL
Write-Host "[1/5] Checking for OpenSSL..." -ForegroundColor Green

$opensslPath = Get-Command openssl -ErrorAction SilentlyContinue

if (-not $opensslPath) {
    Write-Host "❌ OpenSSL not found!" -ForegroundColor Red
    Write-Host ""
    Write-Host "Please install OpenSSL:" -ForegroundColor Yellow
    Write-Host "  - Download from: https://slproweb.com/products/Win32OpenSSL.html" -ForegroundColor Yellow
    Write-Host "  - Or install via: winget install OpenSSL.Light" -ForegroundColor Yellow
    Write-Host "  - Or use Git Bash which includes OpenSSL" -ForegroundColor Yellow
    exit 1
}

Write-Host "✓ OpenSSL found at: $($opensslPath.Source)" -ForegroundColor Green
Write-Host ""

# Step 2: Generate CA certificate
Write-Host "[2/5] Generating CA certificate..." -ForegroundColor Green

if (Test-Path "mycert.crt") {
    Write-Host "⚠️  mycert.crt already exists" -ForegroundColor Yellow
    $overwrite = Read-Host "Do you want to overwrite it? (y/N)"
    if ($overwrite -ne "y" -and $overwrite -ne "Y") {
        Write-Host "Skipping certificate generation" -ForegroundColor Yellow
    } else {
        Remove-Item "mycert.crt", "mycert.key" -ErrorAction SilentlyContinue
        & openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 `
            -subj "/CN=My Local MITM CA" `
            -addext "basicConstraints=critical,CA:TRUE" `
            -addext "keyUsage=critical,keyCertSign,cRLSign" `
            -keyout mycert.key -out mycert.crt
        
        if ($LASTEXITCODE -eq 0) {
            Write-Host "✓ CA certificate generated successfully" -ForegroundColor Green
        } else {
            Write-Host "❌ Failed to generate certificate" -ForegroundColor Red
            exit 1
        }
    }
} else {
    & openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 `
        -subj "/CN=My Local MITM CA" `
        -addext "basicConstraints=critical,CA:TRUE" `
        -addext "keyUsage=critical,keyCertSign,cRLSign" `
        -keyout mycert.key -out mycert.crt
    
    if ($LASTEXITCODE -eq 0) {
        Write-Host "✓ CA certificate generated successfully" -ForegroundColor Green
    } else {
        Write-Host "❌ Failed to generate certificate" -ForegroundColor Red
        exit 1
    }
}
Write-Host ""

# Step 3: Install certificate
Write-Host "[3/5] Installing CA certificate..." -ForegroundColor Green

try {
    $cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2
    $cert.Import("$PWD\mycert.crt")
    
    if ($isAdmin) {
        # Install to LocalMachine (system-wide)
        $store = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "LocalMachine")
        $store.Open("ReadWrite")
        $store.Add($cert)
        $store.Close()
        Write-Host "✓ Certificate installed to system trust store (LocalMachine)" -ForegroundColor Green
    } else {
        # Install to CurrentUser
        $store = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "CurrentUser")
        $store.Open("ReadWrite")
        $store.Add($cert)
        $store.Close()
        Write-Host "✓ Certificate installed to user trust store (CurrentUser)" -ForegroundColor Green
        Write-Host "   For system-wide trust, re-run as Administrator" -ForegroundColor Yellow
    }
} catch {
    Write-Host "❌ Failed to install certificate: $_" -ForegroundColor Red
    Write-Host "   You can install manually by double-clicking mycert.crt" -ForegroundColor Yellow
}
Write-Host ""

# Step 4: Check Go installation
Write-Host "[4/5] Checking for Go..." -ForegroundColor Green

$goPath = Get-Command go -ErrorAction SilentlyContinue

if (-not $goPath) {
    Write-Host "❌ Go not found!" -ForegroundColor Red
    Write-Host ""
    Write-Host "Please install Go:" -ForegroundColor Yellow
    Write-Host "  - Download from: https://go.dev/dl/" -ForegroundColor Yellow
    Write-Host "  - Or install via: winget install GoLang.Go" -ForegroundColor Yellow
    exit 1
}

Write-Host "✓ Go found: $(go version)" -ForegroundColor Green
Write-Host ""

# Step 5: Build the application
Write-Host "[5/5] Building application..." -ForegroundColor Green

& go mod download
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Failed to download dependencies" -ForegroundColor Red
    exit 1
}

& go build -o mitm.exe
if ($LASTEXITCODE -ne 0) {
    Write-Host "❌ Build failed" -ForegroundColor Red
    exit 1
}

Write-Host "✓ Application built successfully: mitm.exe" -ForegroundColor Green
Write-Host ""

# Summary
Write-Host "╔════════════════════════════════════════════════════════════════╗" -ForegroundColor Cyan
Write-Host "║                    Setup Complete!                             ║" -ForegroundColor Cyan
Write-Host "╚════════════════════════════════════════════════════════════════╝" -ForegroundColor Cyan
Write-Host ""
Write-Host "Next steps:" -ForegroundColor Green
Write-Host "  1. Run the proxy:    .\mitm.exe" -ForegroundColor White
Write-Host "  2. Configure proxy:  127.0.0.1:10808" -ForegroundColor White
Write-Host ""
Write-Host "Windows Proxy Settings:" -ForegroundColor Yellow
Write-Host "  Settings → Network & Internet → Proxy → Manual proxy setup" -ForegroundColor Gray
Write-Host "  HTTP proxy: 127.0.0.1:10808" -ForegroundColor Gray
Write-Host ""
Write-Host "To test:" -ForegroundColor Yellow
Write-Host '  curl -x http://127.0.0.1:10808 https://youtube.com' -ForegroundColor Gray
Write-Host ""
Write-Host "⚠️  SECURITY WARNING:" -ForegroundColor Red
Write-Host "   • Keep mycert.key private and secure" -ForegroundColor Yellow
Write-Host "   • Anyone with this key can decrypt your HTTPS traffic" -ForegroundColor Yellow
Write-Host "   • Use only on devices you control" -ForegroundColor Yellow
Write-Host ""
