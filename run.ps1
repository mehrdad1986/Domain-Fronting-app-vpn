# Quick run script for MITM Proxy
# This script checks prerequisites and runs the proxy

Write-Host "Starting MITM Domain Fronting Proxy..." -ForegroundColor Cyan
Write-Host ""

# Check if binary exists
if (-not (Test-Path "mitm.exe")) {
    Write-Host "❌ mitm.exe not found!" -ForegroundColor Red
    Write-Host "   Run setup.ps1 first to build the application" -ForegroundColor Yellow
    exit 1
}

# Check if certificates exist
if (-not (Test-Path "mycert.crt") -or -not (Test-Path "mycert.key")) {
    Write-Host "❌ Certificate files not found!" -ForegroundColor Red
    Write-Host "   Run setup.ps1 first to generate certificates" -ForegroundColor Yellow
    exit 1
}

# Check if certificate is trusted (basic check)
try {
    $cert = New-Object System.Security.Cryptography.X509Certificates.X509Certificate2
    $cert.Import("$PWD\mycert.crt")
    
    $store = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "CurrentUser")
    $store.Open("ReadOnly")
    $isTrusted = $store.Certificates | Where-Object { $_.Thumbprint -eq $cert.Thumbprint }
    $store.Close()
    
    if (-not $isTrusted) {
        $store = New-Object System.Security.Cryptography.X509Certificates.X509Store("Root", "LocalMachine")
        $store.Open("ReadOnly")
        $isTrusted = $store.Certificates | Where-Object { $_.Thumbprint -eq $cert.Thumbprint }
        $store.Close()
    }
    
    if (-not $isTrusted) {
        Write-Host "⚠️  Warning: CA certificate may not be trusted" -ForegroundColor Yellow
        Write-Host "   Run setup.ps1 or install mycert.crt manually" -ForegroundColor Yellow
        Write-Host ""
    }
} catch {
    Write-Host "⚠️  Could not verify certificate trust status" -ForegroundColor Yellow
    Write-Host ""
}

# Display configuration info
Write-Host "Configuration:" -ForegroundColor Green
Write-Host "  Proxy Address: 127.0.0.1:10808" -ForegroundColor White
Write-Host "  Certificate:   mycert.crt" -ForegroundColor White
Write-Host ""
Write-Host "Set your system/browser proxy to: 127.0.0.1:10808" -ForegroundColor Yellow
Write-Host ""
Write-Host "Press Ctrl+C to stop the proxy" -ForegroundColor Gray
Write-Host "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━" -ForegroundColor Gray
Write-Host ""

# Run the proxy
& .\mitm.exe
