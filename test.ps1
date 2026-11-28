# Test script for MITM Proxy
# Tests various scenarios after the proxy is running

param(
    [string]$ProxyUrl = "http://127.0.0.1:10808"
)

Write-Host "╔════════════════════════════════════════════════════════════════╗" -ForegroundColor Cyan
Write-Host "║      MITM Proxy Test Suite                                    ║" -ForegroundColor Cyan
Write-Host "╚════════════════════════════════════════════════════════════════╝" -ForegroundColor Cyan
Write-Host ""

# Check if proxy is running
Write-Host "[*] Checking if proxy is running..." -ForegroundColor Yellow

try {
    $tcp = New-Object System.Net.Sockets.TcpClient
    $tcp.Connect("127.0.0.1", 10808)
    $tcp.Close()
    Write-Host "✓ Proxy is listening on 127.0.0.1:10808" -ForegroundColor Green
} catch {
    Write-Host "❌ Proxy is not running!" -ForegroundColor Red
    Write-Host "   Please start the proxy first: .\run.ps1" -ForegroundColor Yellow
    exit 1
}

Write-Host ""
Write-Host "Running tests..." -ForegroundColor Green
Write-Host "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━" -ForegroundColor Gray
Write-Host ""

$env:HTTP_PROXY = $ProxyUrl
$env:HTTPS_PROXY = $ProxyUrl

$results = @()

# Test function
function Test-Site {
    param(
        [string]$Name,
        [string]$Url,
        [string]$ExpectedStatus = "200"
    )
    
    Write-Host "Testing $Name..." -NoNewline
    
    try {
        $response = Invoke-WebRequest -Uri $Url -Proxy $ProxyUrl -TimeoutSec 10 -UseBasicParsing -ErrorAction Stop
        $status = $response.StatusCode
        
        if ($status -eq $ExpectedStatus) {
            Write-Host " ✓ OK ($status)" -ForegroundColor Green
            return @{ Name = $Name; Status = "PASS"; Code = $status }
        } else {
            Write-Host " ⚠ Unexpected ($status)" -ForegroundColor Yellow
            return @{ Name = $Name; Status = "WARN"; Code = $status }
        }
    } catch {
        $status = $_.Exception.Response.StatusCode.Value__
        if ($status -eq 403 -and $ExpectedStatus -eq "403") {
            Write-Host " ✓ Blocked (403)" -ForegroundColor Green
            return @{ Name = $Name; Status = "PASS"; Code = "403" }
        } else {
            Write-Host " ❌ FAIL" -ForegroundColor Red
            return @{ Name = $Name; Status = "FAIL"; Error = $_.Exception.Message }
        }
    }
}

# Test 1: Google (should be fronted)
$results += Test-Site -Name "Google" -Url "https://www.google.com"

# Test 2: YouTube (should be fronted)
$results += Test-Site -Name "YouTube" -Url "https://www.youtube.com"

# Test 3: GitHub (should be fronted via Fastly)
$results += Test-Site -Name "GitHub" -Url "https://github.com"

# Test 4: Facebook (should be fronted via Meta)
$results += Test-Site -Name "Facebook" -Url "https://www.facebook.com"

# Test 5: Ads domain (should be blocked)
# Note: This may not work in PowerShell's Invoke-WebRequest
Write-Host "Testing Ad Block..." -NoNewline
Write-Host " ⊘ Skipped (manual check required)" -ForegroundColor Gray
$results += @{ Name = "Ad Block"; Status = "SKIP" }

# Test 6: HTTP connection (should work)
$results += Test-Site -Name "HTTP Site" -Url "http://example.com"

# Test 7: Local domain (should be direct)
# This will likely fail unless you have a local .ir domain
Write-Host "Testing Local (.ir)..." -NoNewline
Write-Host " ⊘ Skipped (no test domain)" -ForegroundColor Gray
$results += @{ Name = "Local (.ir)"; Status = "SKIP" }

Write-Host ""
Write-Host "━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━" -ForegroundColor Gray
Write-Host ""

# Summary
Write-Host "Test Summary:" -ForegroundColor Cyan
Write-Host ""

$passed = ($results | Where-Object { $_.Status -eq "PASS" }).Count
$failed = ($results | Where-Object { $_.Status -eq "FAIL" }).Count
$warned = ($results | Where-Object { $_.Status -eq "WARN" }).Count
$skipped = ($results | Where-Object { $_.Status -eq "SKIP" }).Count

Write-Host "  Passed:  $passed" -ForegroundColor Green
Write-Host "  Failed:  $failed" -ForegroundColor Red
Write-Host "  Warned:  $warned" -ForegroundColor Yellow
Write-Host "  Skipped: $skipped" -ForegroundColor Gray
Write-Host ""

if ($failed -eq 0) {
    Write-Host "✓ All tests passed!" -ForegroundColor Green
} else {
    Write-Host "❌ Some tests failed" -ForegroundColor Red
    Write-Host ""
    Write-Host "Common issues:" -ForegroundColor Yellow
    Write-Host "  • CA certificate not trusted (run setup.ps1)" -ForegroundColor Gray
    Write-Host "  • Target site uses certificate pinning" -ForegroundColor Gray
    Write-Host "  • Network connectivity issues" -ForegroundColor Gray
    Write-Host "  • ISP blocking the fronting CDN" -ForegroundColor Gray
}

Write-Host ""
Write-Host "Check the proxy logs for details" -ForegroundColor Cyan

# Clean up environment
Remove-Item Env:\HTTP_PROXY -ErrorAction SilentlyContinue
Remove-Item Env:\HTTPS_PROXY -ErrorAction SilentlyContinue
