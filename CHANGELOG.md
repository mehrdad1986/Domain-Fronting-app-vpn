# Changelog

All notable changes to the MITM Domain Fronting Proxy project.

## [1.2.0] - 2026-11-28

### 🚀 Performance & Reliability Improvements

#### Added
- **LocalDNS flag in routing rules**
  - New `LocalDNS bool` field in Rule struct
  - `.ir`, `localhost`, `.local` domains now use system resolver
  - Prevents sending LAN/private names to external DoH resolver
  - Matches V2Ray config's `geosite:private` / `domain:ir` behavior

- **DoH circuit breaker**
  - After DoH transport failure, skip DoH for 30 seconds
  - Prevents slow/blocked DoH endpoint from stalling all connections
  - `dohDownUntil` global tracks circuit-breaker state
  - Only transport failures trigger circuit breaker (not NXDOMAIN)

- **DNS error handling improvements**
  - New `errNoRecords` sentinel error
  - NXDOMAIN / invalid names don't trigger fallback or circuit breaker
  - Invalid DNS labels caught early in `buildDNSQuery()`
  - System resolver fallback answers NOT cached (may be poisoned)

- **DNS cache size limit**
  - Crude 4096-entry cap prevents unbounded memory growth
  - Cache cleared when limit reached (simple but effective)

- **Memory optimization**
  - `parseDNSAnswerIPs` now copies IP bytes to avoid keeping full response buffer
  - Prevents memory bloat from large DNS responses

#### Changed
- **Timeout adjustments**
  - DoH query timeout reduced: 10s → 6s (faster failure detection)
  - Per-IP dial timeout reduced: 10s → 5s (leaves room for retries in 15s budget)
  - Faster recovery from dead endpoints

- **handleDirect signature**
  - Now takes `rule *Rule` parameter
  - Can check `rule.LocalDNS` flag
  - Better encapsulation of routing logic

#### Fixed
- **LAN name privacy leak**
  - `.local`, `localhost`, `.ir` names no longer sent to external DoH
  - Matches original V2Ray config intent
  - Prevents leaking internal network topology

- **DoH cascade failure**
  - Single slow DoH endpoint no longer blocks all traffic
  - 30-second circuit breaker prevents cascade
  - System resolver fallback provides graceful degradation

- **DNS cache memory leak**
  - Unbounded cache growth fixed with 4096-entry limit
  - Long-running proxy won't accumulate unlimited cache entries

## [1.1.0] - 2026-11-28

### 🚨 Critical Security & Functionality Fixes

#### Added
- **Fronted DNS-over-HTTPS resolver** - The biggest fix
  - Implemented full RFC 1035 DNS wire-format encoder/decoder
  - `resolveHost()` now queries Cloudflare DNS (1.1.1.1) through fronted connection
  - 5-minute DNS caching for performance
  - Falls back to system resolver only if DoH connection itself fails
  - Closes DNS poisoning vulnerability that made v1.0 ineffective

- **Verbose logging flag**
  - Added `-v` command-line flag
  - Per-connection logging now opt-in (off by default)
  - Matches V2Ray config's `access: none` intent
  - Errors still always logged

- **File permission hardening**
  - `LoadCA()` now automatically `chmod 600` the private key file
  - Best-effort on POSIX systems (warning only on Windows)
  - Prevents accidental key exposure on shared systems

#### Changed
- **Action enum reordered** - Security fix
  - `ActionDirect` is now the zero value (was `ActionBlock`)
  - Rules with missing Action now fail-open instead of fail-closed
  - Safer default behavior

- **GitHub.com removed from Fastly rules**
  - Main github.com site may not be on same CDN edge as anchor
  - Only verified Fastly domains remain: github.io, githubusercontent.com, etc.
  - Added comment explaining the reason

- **Ad blocking relaxed**
  - Removed googletagmanager.com and google-analytics.com from block list
  - These break legitimate sites' scripts
  - Basic ad domains still blocked (doubleclick, googlesyndication)

- **Variable naming**
  - Renamed `copy` to `cp` in pipe() to avoid shadowing Go builtin
  - Better code hygiene

#### Fixed
- **DNS resolution now uses DoH for ALL connections**
  - `dialFront()` resolves target via DoH, then dials the returned IP
  - `handleDirect()` also resolves via DoH (even non-fronted connections)
  - System resolver never consulted for poisoned domains
  - **This was the critical bug that broke v1.0 in censored environments**

- **Dead code activated**
  - `dnsFront` profile is now actually used (was declared but unused in v1.0)
  - DNS queries now fronted exactly like HTTP traffic

### Documentation
- Added **FIXES.md** - Detailed explanation of all fixes
- Updated **README.md** - Version 1.1 notice
- Updated **QUICKSTART.md** - `-v` flag usage
- Updated **V2RAY_MAPPING.md** - DoH implementation details

### Known Limitations (Documented)
- IPv4 (A records) only in DoH resolver
  - System resolver fallback provides IPv6
  - Most censorship targets are IPv4 anyway
  
- Plain HTTP (non-CONNECT) not supported
  - HTTPS-only by design
  - Simplifies codebase significantly

## [1.0.0] - 2026-11-28 (Initial Release - DEPRECATED)

### ⚠️ Do Not Use - Critical Vulnerabilities

This version had a critical DNS poisoning vulnerability and should not be used.

#### Added
- Initial implementation of V2Ray MITM-DomainFronting_v23 in Go
- Domain fronting profiles for Google, Fastly, Meta
- Local CA with dynamic certificate generation
- Chrome TLS fingerprinting via uTLS
- Routing rules system
- Block-page IP detection
- HTTP/2 and HTTP/1.1 support

#### Known Issues (Fixed in 1.1)
- 🐛 **CRITICAL:** DNS queries used system resolver, not DoH
  - ISP DNS poisoning made proxy ineffective
  - Declared `dnsFront` but never used it
  
- 🐛 **HIGH:** `ActionBlock` was zero value
  - Rules with missing Action silently blocked traffic
  
- 🐛 **MEDIUM:** Excessive logging
  - Every visited host logged to console
  - Privacy issue

- 🐛 **LOW:** github.com in unverified Fastly rules
- 🐛 **LOW:** Overly aggressive ad blocking broke sites
- 🐛 **LOW:** Variable shadowing (`copy`)
- 🐛 **LOW:** No automatic file permission protection

## Migration Guide

### From v1.1 to v1.2

**Configuration:** No changes needed - same certificates, same proxy port

**Behavioral Changes:**
1. **.ir / localhost / .local domains now use system resolver**
   - More private (no external DNS queries for LAN names)
   - Faster (no DoH roundtrip for local domains)
   
2. **DoH circuit breaker active**
   - After DoH failure, system resolver used for 30 seconds
   - Prevents cascade failures
   - Better resilience

**Update Steps:**
```powershell
# 1. Stop proxy (Ctrl+C)
# 2. Replace main.go with v1.2
# 3. Rebuild
go build -o mitm.exe
# 4. Restart
.\mitm.exe
```

### From v1.0 to v1.2

**Critical:** v1.0 has severe DNS poisoning vulnerability. Skip directly to v1.2.

No configuration changes needed. Just rebuild:

```powershell
# 1. Stop old proxy
# Press Ctrl+C

# 2. Replace main.go with v1.1

# 3. Rebuild
go build -o mitm.exe

# 4. Restart
.\mitm.exe

# Optional: Enable verbose logging for debugging
.\mitm.exe -v
```

**No need to regenerate certificates.**

### Testing After Update

```powershell
# Test that DoH is working
.\mitm.exe -v

# In another terminal:
curl -x http://127.0.0.1:10808 https://youtube.com

# Check logs: should NOT see "falling back to system resolver"
# (unless DoH connection itself fails, which is rare)
```

## Upgrade Urgency

| From | To | Urgency | Reason |
|------|----|---------|---------| 
| v1.0 | v1.1 | 🚨 **CRITICAL** | DNS poisoning vulnerability - proxy doesn't work without this |
| None | v1.1 | ✅ Recommended | Start with the fixed version |

## Version Support

| Version | Status | Support |
|---------|--------|---------|
| 1.1.x | ✅ Current | Full support |
| 1.0.x | ⛔ Deprecated | No support - upgrade immediately |

## Technical Debt

Future improvements being considered:

### High Priority
- [ ] IPv6 (AAAA records) in DoH resolver
- [ ] SOCKS5 support in addition to HTTP CONNECT
- [ ] Dynamic configuration reload (no restart needed)

### Medium Priority
- [ ] Plain HTTP (non-CONNECT) request handling
- [ ] Prometheus metrics endpoint
- [ ] Rate limiting per-domain
- [ ] More CDN profiles (Akamai, CloudFront, etc.)

### Low Priority
- [ ] GUI for rule management
- [ ] Multiple CA certificates
- [ ] Certificate name constraints automation
- [ ] Configurable DNS cache TTL
- [ ] geosite.dat integration (like original V2Ray)

## Security Advisories

### SA-2026-001: DNS Poisoning (CVE pending)

**Severity:** Critical  
**Affected Versions:** 1.0.0  
**Fixed In:** 1.1.0  
**Published:** 2026-11-28

**Description:**
Version 1.0.0 relied on the system DNS resolver for all name resolution. In censored environments where ISPs poison DNS responses for blocked domains (e.g., youtube.com → 10.10.34.1), the proxy would attempt to connect to the poisoned IP. While `rejectBlockPage()` caught some known block-page IPs, the connection would fail rather than succeed via fronting.

**Impact:**
Proxy was ineffective at bypassing DNS-based censorship.

**Solution:**
Upgrade to v1.1.0, which implements fronted DNS-over-HTTPS and resolves all names via Cloudflare (1.1.1.1) through a fronted connection before the system resolver is consulted.

**Workaround (v1.0 users):**
Configure your system to use a trusted DNS server (1.1.1.1 or 8.8.8.8) instead of ISP DNS. This is NOT a complete fix as DNS queries are still visible.

## Contributors

- Initial implementation: Analysis of V2Ray MITM-DomainFronting_v23 config
- Critical fixes (v1.1): Expert security review and corrections
- Original concept: @patterniha (V2Ray config author)

## License

Free and open source for educational and research purposes.

**Use responsibly and at your own risk.**

---

For detailed technical explanations, see:
- [FIXES.md](FIXES.md) - Detailed fix explanations
- [V2RAY_MAPPING.md](V2RAY_MAPPING.md) - V2Ray to Go mapping
- [README.md](README.md) - Main documentation
