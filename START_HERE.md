# 🚀 START HERE

**MITM Domain Fronting Proxy v1.1** - Your censorship-free internet gateway.

---

## ⚡ Quick Start (5 Minutes)

### Step 1: Setup
```powershell
cd D:\mitm
.\setup.ps1
```
*This generates certificates, installs them, and builds the app.*

### Step 2: Run
```powershell
.\mitm.exe
```
*Or use `.\run.ps1` for a guided start.*

### Step 3: Configure
**Windows:**  
Settings → Network & Internet → Proxy → HTTP: `127.0.0.1:10808`

**Browser:**  
Proxy settings → HTTP: `127.0.0.1:10808`

### Step 4: Browse
Visit YouTube, Facebook, or any blocked site! 🎉

---

## 📚 Documentation Guide

**New user?** Read in this order:

1. **START_HERE.md** ← You are here
2. **[QUICKSTART.md](QUICKSTART.md)** - Detailed 5-minute guide
3. **[README.md](README.md)** - Full user manual

**Want to customize?**

4. **[CONFIGURATION.md](CONFIGURATION.md)** - Add domains, adjust rules
5. **[V2RAY_MAPPING.md](V2RAY_MAPPING.md)** - Understand how it works

**Need to deploy?**

6. **[BUILD.md](BUILD.md)** - Cross-platform builds, services, Docker

**Having issues?**

7. **[FIXES.md](FIXES.md)** - What was fixed in v1.1
8. **[CHANGELOG.md](CHANGELOG.md)** - Version history

**Curious?**

9. **[PROJECT_SUMMARY.md](PROJECT_SUMMARY.md)** - Complete project overview

---

## ⚠️ Critical Information

### Security

🔒 **Keep mycert.key private!**
- Anyone with this file can decrypt your HTTPS traffic
- Never share or upload it
- Delete it when done

### Legal

⚖️ **Domain fronting may:**
- Violate CDN terms of service
- Be illegal in some jurisdictions  
- Use at your own risk
- Intended for research and bypassing censorship only

### Compatibility

✅ **Works with:**
- YouTube, Google, Gmail
- Facebook, Instagram, WhatsApp
- Reddit, GitHub Pages, PyPI
- Most CDN-hosted sites

❌ **May not work with:**
- Banking apps (certificate pinning)
- Some corporate networks
- VPNs (conflicts)
- Sites not served via CDN

---

## 🆘 Troubleshooting

### "Certificate signed by unknown authority"
```powershell
# Re-run setup as Administrator
.\setup.ps1
```

### "Connection timeout" / No traffic
- Check proxy is running: `127.0.0.1:10808`
- Verify system proxy is set
- Check firewall allows mitm.exe

### Sites load slowly
**First request is slower (DoH lookup).** This is normal!
- First visit: ~50-100ms extra
- Cached: No extra delay

### Need debug logs?
```powershell
.\mitm.exe -v
```

---

## 🎯 What This Does

```
Your Browser                    ISP/Firewall                  Internet
    |                                |                            |
    | "CONNECT youtube.com"          |                            |
    |──────────────────────>         |                            |
    |                                |                            |
    | TLS (Real SNI: youtube.com)    |                            |
    |──────────────────────>         |                            |
    |                                |                            |
    |                           [MITM Proxy]                      |
    |                                |                            |
    |                                | TLS (Fake SNI: google.com) |
    |                                |──────────────────────────> |
    |                                |                            |
    |                                | HTTP Host: youtube.com     |
    |                                |──────────────────────────> |
```

**ISP sees:** Encrypted traffic to google.com ✅ (allowed)  
**Actually accessing:** YouTube 🎥 (blocked but works!)

---

## 🔧 Commands Cheat Sheet

```powershell
# Setup (once)
.\setup.ps1

# Run normally
.\mitm.exe

# Run with debug logs
.\mitm.exe -v

# Quick start (checks prerequisites)
.\run.ps1

# Test the proxy
.\test.ps1

# Rebuild after code changes
go build -o mitm.exe
```

---

## 📊 Status Check

After starting, you should see:

```
✓ CA certificate loaded successfully
✓ Proxy listening on 127.0.0.1:10808

Active fronting profiles:
  • Google:  www.google.com
  • Fastly:  github.githubassets.com
  • Meta:    www.microsoft.com
  • DNS:     www.microsoft.com (fronted DoH to 1.1.1.1)

Ready to accept connections...
```

---

## 🎓 Key Concepts

### Domain Fronting
Hides the real destination inside encrypted traffic that appears to go to an allowed domain.

### MITM (Man-in-the-Middle)
Proxy decrypts your HTTPS, then re-encrypts with a fake SNI. **You must trust this proxy** (it's yours!).

### DNS-over-HTTPS (DoH)
DNS queries also fronted through Cloudflare (1.1.1.1) to bypass DNS poisoning.

---

## 🔥 Pro Tips

1. **Leave logging OFF for daily use**
   - Only use `-v` when debugging
   - Protects your privacy

2. **Banking apps won't work**
   - Add to proxy bypass list
   - Or disable proxy temporarily

3. **First visit to each site is slower**
   - DoH lookup takes ~50ms
   - Subsequent visits use cache

4. **Can run as a service**
   - See BUILD.md for Windows Service setup
   - Or Linux systemd service

5. **Test new domains before trusting**
   ```powershell
   .\mitm.exe -v
   # Watch logs to confirm fronting works
   ```

---

## 💡 What's New in v1.1?

🚨 **Critical DNS Fix:**
- v1.0 relied on system DNS (broken with poisoning)
- v1.1 uses fronted DoH (actually works!)
- **If you have v1.0, upgrade immediately**

✅ **Other Improvements:**
- Logging off by default (privacy)
- Better ad blocking (doesn't break sites)
- Automatic key file permissions
- Safer default action on missing rules

See [FIXES.md](FIXES.md) for complete details.

---

## 🎯 Next Steps

### Just Starting?
1. Run `.\setup.ps1`
2. Run `.\mitm.exe`
3. Set proxy to `127.0.0.1:10808`
4. Browse!

### Want to Customize?
1. Read [CONFIGURATION.md](CONFIGURATION.md)
2. Edit `main.go`
3. Rebuild: `go build`
4. Test changes

### Need Help?
1. Check [QUICKSTART.md](QUICKSTART.md)
2. Read [README.md](README.md)
3. Review [FIXES.md](FIXES.md)

---

## 📞 Support

**This is self-hosted software. Support resources:**
- Documentation in this folder
- Comments in `main.go`
- V2Ray original config for reference

**No external support channels - you're the admin! 🛠️**

---

## 🙏 Credits

- **Original concept:** @patterniha (V2Ray MITM-DomainFronting_v23)
- **Go implementation:** Based on V2Ray config analysis
- **Critical fixes:** Expert security review

**Donations to original author:**
- USDT (BEP20): `0x76a768B53Ca77B43086946315f0BDF21156bF424`
- USDT (TRC20): `TU5gKvKqcXPn8itp1DouBCwcqGHMemBm8o`
- TON: `UQAc-mZB3y7uxWHKiMmq0ORZEYgycWDWZ4V1k73HsXvTJx-i`

---

## ✅ Ready?

```powershell
.\setup.ps1
.\mitm.exe
```

**Enjoy your censorship-free internet! 🌐🎉**
