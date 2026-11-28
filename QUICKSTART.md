# Quick Start Guide

Get the MITM Domain Fronting Proxy running in 5 minutes.

## Prerequisites

- **Windows 10/11** (or adapt commands for Linux/macOS)
- **Go 1.21+** - [Download](https://go.dev/dl/)
- **OpenSSL** - [Download](https://slproweb.com/products/Win32OpenSSL.html) or use Git Bash

## Installation

### Option 1: Automated Setup (Recommended)

```powershell
# Run as Administrator for system-wide certificate installation
.\setup.ps1
```

This will:
1. ✓ Check for OpenSSL
2. ✓ Generate CA certificate (mycert.crt + mycert.key)
3. ✓ Install certificate to Windows trust store
4. ✓ Download Go dependencies
5. ✓ Build the application (mitm.exe)

### Option 2: Manual Setup

```powershell
# 1. Generate CA certificate
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 `
  -subj "/CN=My Local MITM CA" `
  -addext "basicConstraints=critical,CA:TRUE" `
  -addext "keyUsage=critical,keyCertSign,cRLSign" `
  -keyout mycert.key -out mycert.crt

# 2. Install certificate (double-click mycert.crt)
# - Choose "Local Machine" (requires admin) or "Current User"
# - Select "Trusted Root Certification Authorities"

# 3. Build application
go mod download
go build -o mitm.exe
```

## Running the Proxy

```powershell
# Start the proxy
.\run.ps1

# Or directly:
.\mitm.exe
```

You should see:
```
╔════════════════════════════════════════════════════════════════╗
║      MITM Domain Fronting Proxy v1.0                          ║
║      Based on V2Ray MITM-DomainFronting_v23 config            ║
╚════════════════════════════════════════════════════════════════╝

✓ CA certificate loaded successfully
✓ Proxy listening on 127.0.0.1:10808

Ready to accept connections...
```

## Configure System Proxy

### Windows

**Method 1: Settings**
1. Settings → Network & Internet → Proxy
2. Manual proxy setup → Use a proxy server: **ON**
3. Address: `127.0.0.1`
4. Port: `10808`
5. Don't use proxy for: `localhost;127.*;10.*;192.168.*;*.local`
6. Save

**Method 2: PowerShell**
```powershell
# Enable proxy
Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -Name ProxyEnable -Value 1
Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -Name ProxyServer -Value "127.0.0.1:10808"

# Disable proxy (when done)
Set-ItemProperty -Path 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Internet Settings' -Name ProxyEnable -Value 0
```

### Firefox

1. Settings → Network Settings → Settings button
2. Manual proxy configuration
3. HTTP Proxy: `127.0.0.1`, Port: `10808`
4. ☑ Also use this proxy for HTTPS
5. No Proxy for: `localhost, 127.0.0.1`
6. OK

### Chrome/Edge

Uses system proxy settings (see Windows method above).

## Testing

### Quick Test

```powershell
# Test with curl (in a new terminal)
curl -x http://127.0.0.1:10808 https://www.youtube.com

# Or with PowerShell
$env:HTTPS_PROXY="http://127.0.0.1:10808"
Invoke-WebRequest https://www.google.com
```

### Full Test Suite

```powershell
# Run automated tests
.\test.ps1
```

### Browser Test

1. Open browser with proxy configured
2. Visit https://youtube.com
3. Check proxy logs - you should see:
   ```
   FRONT: youtube.com:443 via www.google.com
   ```

## What Gets Fronted?

| Service | Fronted Via | Protocol |
|---------|-------------|----------|
| YouTube | www.google.com | HTTP/1.1 (video), HTTP/2 (pages) |
| Google Services | www.google.com | HTTP/2 |
| GitHub | github.githubassets.com | HTTP/2 |
| Reddit | github.githubassets.com | HTTP/2 |
| Facebook/Instagram | www.microsoft.com | HTTP/2 |
| WhatsApp | www.microsoft.com | HTTP/2 |

**Everything else:** Direct connection (no fronting)

**Ad domains:** Blocked (403)

## Stopping the Proxy

```powershell
# Press Ctrl+C in the proxy window
```

Then disable system proxy:
- Settings → Network & Internet → Proxy → Use a proxy server: **OFF**

## Common Issues

### "Certificate signed by unknown authority"

**Cause:** CA certificate not trusted by system.

**Fix:**
```powershell
# Re-run setup as Administrator
.\setup.ps1
```

Or install manually:
1. Double-click `mycert.crt`
2. Install Certificate → Local Machine (requires admin)
3. Place in: Trusted Root Certification Authorities

### "Connection timeout" or "Cannot connect"

**Cause:** Proxy not running or wrong port.

**Fix:**
1. Check proxy is running: `.\run.ps1`
2. Verify port in proxy settings: `127.0.0.1:10808`
3. Check firewall: Allow mitm.exe

### "Site doesn't work through proxy"

**Cause:** Site uses certificate pinning or isn't in rules.

**Fix for pinned sites:**
```powershell
# Temporarily disable proxy for that site
# Add to Windows proxy bypass list:
# *.example.com
```

**Fix for unrecognized sites:**
- They go through direct connection (no fronting)
- Add a rule in `main.go` if you want fronting

### "Video buffering issues"

**Cause:** HTTP/2 for video streams.

**Current config:** googlevideo.com already uses HTTP/1.1

**If still issues:**
Edit `main.go`, find the rule, ensure:
```go
{
    Suffixes:  []string{"googlevideo.com"},
    HTTP1Only: true,  // ← Should be true
}
```

## Performance Tips

**For better speeds:**
- Use wired Ethernet (not WiFi)
- Close other proxy/VPN software
- Disable antivirus HTTPS scanning (conflicts with MITM)
- Use HTTP/1.1 for video streaming (already configured)

**Expected overhead:**
- Latency: +20-50ms per request
- Throughput: 500-1000 Mbps (CPU dependent)
- Memory: ~100MB

## Security Warnings

⚠️ **Keep mycert.key private!**
- Anyone with this file can decrypt your HTTPS traffic
- Never upload it to cloud storage
- Never share it
- Delete it when you're done

⚠️ **Banking & Financial Apps**
- May not work (certificate pinning)
- Add to proxy bypass list
- Or disable proxy temporarily

⚠️ **Legal Notice**
- Domain fronting may violate CDN terms of service
- May be illegal in some jurisdictions
- Use at your own risk
- Intended for research and bypassing censorship only

## Next Steps

**Customize the proxy:**
- Read [CONFIGURATION.md](CONFIGURATION.md) to add new fronting profiles
- Read [README.md](README.md) for detailed documentation

**Advanced usage:**
- Run as Windows service (use NSSM)
- Configure per-app proxy (use Proxifier)
- Chain with upstream proxy/VPN

## Uninstallation

```powershell
# 1. Stop the proxy (Ctrl+C)

# 2. Disable system proxy
# Settings → Network & Internet → Proxy → OFF

# 3. Remove CA certificate
certmgr.msc
# Navigate to: Trusted Root Certification Authorities → Certificates
# Find "My Local MITM CA" and delete it

# 4. Delete files
Remove-Item D:\mitm -Recurse -Force
```

---

**Happy Fronting! 🚀**

For issues or questions, check the full [README.md](README.md) or [CONFIGURATION.md](CONFIGURATION.md).
