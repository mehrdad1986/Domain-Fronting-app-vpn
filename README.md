# MITM Domain Fronting Proxy v1.2

A Go implementation of the V2Ray MITM-DomainFronting_v23 configuration that enables domain fronting to bypass network censorship.

## ⚠️ Version 1.2 - Latest Stable

**Production ready with performance improvements!** v1.2 adds circuit-breaker resilience, local DNS handling for private names, and better memory management. See [CHANGELOG.md](CHANGELOG.md) for details.

## What is Domain Fronting?

Domain fronting is a censorship circumvention technique where:
1. The TLS SNI (Server Name Indication) shows an allowed domain (e.g., `www.google.com`)
2. But the actual HTTP Host header contains the real destination (e.g., `youtube.com`)

This proxy acts as a MITM (Man-in-the-Middle) to:
- Intercept your HTTPS traffic
- Decrypt it using a local CA certificate
- Re-encrypt it with domain fronting to a CDN
- The CDN then routes to the real destination

## Credits

Based on the excellent work by **@patterniha**:
- Original V2Ray config: MITM-DomainFronting_v23
- Donations:
  - USDT (BEP20): `0x76a768B53Ca77B43086946315f0BDF21156bF424`
  - USDT (TRC20): `TU5gKvKqcXPn8itp1DouBCwcqGHMemBm8o`
  - TON: `UQAc-mZB3y7uxWHKiMmq0ORZEYgycWDWZ4V1k73HsXvTJx-i`

## Features

✅ **Mixed local proxy:** HTTP CONNECT and SOCKS5 CONNECT on `127.0.0.1:10808`

✅ **Domain Fronting Profiles:**
- Google/YouTube (via www.google.com)
- GitHub/Reddit/Fastly CDN (via github.githubassets.com)
- Facebook/Instagram/WhatsApp (via www.microsoft.com)

✅ **Fronted DNS-over-HTTPS (v1.1):**
- DNS queries routed through Cloudflare (1.1.1.1) with fake SNI
- Bypasses ISP DNS poisoning
- 5-minute caching for performance
- Falls back to system resolver only if DoH fails

✅ **Advanced Features:**
- Chrome TLS fingerprinting (uTLS)
- HTTP/2 and HTTP/1.1 support
- Ad blocking
- DNS block-page detection
- Happy Eyeballs (dual-stack IPv4/IPv6)
- Certificate validation with multiple allowed names

## Setup

### 1. Generate CA Certificate (One-time)

```bash
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 825 \
  -subj "/CN=My Local MITM CA" \
  -addext "basicConstraints=critical,CA:TRUE" \
  -addext "keyUsage=critical,keyCertSign,cRLSign" \
  -keyout mycert.key -out mycert.crt
```

This creates:
- `mycert.crt` - Public CA certificate (safe to share)
- `mycert.key` - Private key (KEEP SECRET!)

### 2. Install CA Certificate

**Windows:**
1. Double-click `mycert.crt`
2. Click "Install Certificate"
3. Select "Local Machine" (requires admin)
4. Choose "Place all certificates in the following store"
5. Select "Trusted Root Certification Authorities"
6. Complete the wizard

**macOS:**
```bash
sudo security add-trusted-cert -d -r trustRoot -k /Library/Keychains/System.keychain mycert.crt
```

**Linux:**
```bash
sudo cp mycert.crt /usr/local/share/ca-certificates/mitm-ca.crt
sudo update-ca-certificates
```

**Android:**
1. Copy `mycert.crt` to device
2. Settings → Security → Install from storage
3. Select the certificate file

**iOS:**
1. Email/AirDrop `mycert.crt` to device
2. Settings → Profile Downloaded → Install
3. Settings → General → About → Certificate Trust Settings
4. Enable the certificate

### 3. Build and Run

```bash
# Install dependencies
go mod download

# Build
go build -o mitm.exe

# Run
./mitm.exe
```

### 4. Configure Proxy

Set your system or browser HTTP proxy to:
```
127.0.0.1:10808
```

**Windows System Proxy:**
- Settings → Network & Internet → Proxy
- Manual proxy setup → HTTP: `127.0.0.1:10808`

**Browser (Firefox):**
- Settings → Network Settings
- Manual proxy configuration
- HTTP Proxy: `127.0.0.1:10808`
- Check "Use this proxy server for all protocols"

Apps that support SOCKS5 can use `127.0.0.1:10808` as a SOCKS5 proxy. This app accepts SOCKS5 CONNECT; SOCKS5 UDP ASSOCIATE is not implemented.

## How It Works

### Request Flow

```
┌─────────┐         ┌──────────┐         ┌─────────┐         ┌──────────┐
│ Browser │◄───────►│   Proxy  │◄───────►│   CDN   │◄───────►│  Target  │
└─────────┘         └──────────┘         └─────────┘         └──────────┘
   TLS w/              Decrypt              TLS w/             HTTP Host:
   Real SNI            & Re-encrypt         Fake SNI           youtube.com
   (youtube.com)                            (google.com)
```

### Example: Accessing YouTube

1. **Browser → Proxy:** HTTPS to youtube.com (normal TLS)
2. **Proxy decrypts:** Using our CA certificate
3. **Proxy → CDN:** New TLS with:
   - SNI: `www.google.com` (what ISP sees)
   - Host header: `youtube.com` (what CDN routes to)
4. **CDN → YouTube:** Normal connection
5. **Response flows back** through the same path

The ISP only sees encrypted traffic to `www.google.com` and cannot block YouTube!

## Configuration

Edit `main.go` to customize:

### Add New Fronting Profile

```go
customFront := &Front{
    SNI:      "allowed-domain.com",        // Fake SNI
    DialHost: "cdn-edge.example.com",      // Optional: specific CDN edge
    VerifyAs: []string{                    // Allowed cert names
        "allowed-domain.com",
        "real-target.com",
    },
}
```

### Add Routing Rule

```go
{
    Suffixes: []string{"example.com", "sub.example.com"},
    Action:   ActionFront,
    Front:    customFront,
    HTTP1Only: false,  // Set true for HTTP/1.1 only
}
```

### Available Actions

- `ActionBlock` - Block connection (403)
- `ActionDirect` - Direct connection (no fronting)
- `ActionFront` - Use domain fronting

## Security Warnings

⚠️ **Certificate Security:**
- Anyone with `mycert.key` can decrypt your HTTPS traffic
- Never share your private key
- Use only on devices you control
- Consider using different CA for different purposes

⚠️ **Legal Considerations:**
- Domain fronting may violate CDN terms of service
- May be illegal in some jurisdictions
- Use at your own risk
- Intended for research and bypassing censorship only

⚠️ **Network Security:**
- This breaks certificate pinning
- May cause issues with some apps
- Banking/financial apps may refuse to work

## Troubleshooting

### "x509: certificate signed by unknown authority"
- CA certificate not installed correctly
- Try installing to system store (not just user)

### "ALPN mismatch" errors
- Target doesn't support required protocol
- Try adding `HTTP1Only: true` to the rule

### "Certificate verification failed"
- Target domain not in `VerifyAs` list
- Add the domain to the appropriate Front profile

### No traffic flowing
- Proxy not set correctly
- Check firewall settings
- Verify proxy is `127.0.0.1:10808` (not 10809)

### Specific site not working
- May not match any fronting rule
- Check logs to see if it's going DIRECT or BLOCKED
- Add a custom rule if needed

## Performance

- **Latency:** +20-50ms per request (MITM overhead)
- **Throughput:** ~500-1000 Mbps (CPU dependent)
- **Memory:** ~50-100MB baseline + ~1KB per connection
- **CPU:** Moderate (TLS encryption/decryption)

## Development

### Project Structure

```
mitm/
├── main.go           # Complete proxy implementation
├── go.mod            # Go module definition
├── go.sum            # Dependency checksums
├── mycert.crt        # CA certificate (you generate)
├── mycert.key        # CA private key (you generate)
└── README.md         # This file
```

### Dependencies

- `github.com/refraction-networking/utls` - TLS fingerprinting

### Testing

```bash
# Run with verbose logging
go run main.go

# In another terminal, test with curl
curl -x http://127.0.0.1:10808 https://youtube.com

# Or set browser proxy and browse normally
```

## Comparison with V2Ray Config

This Go implementation replicates:

| V2Ray Feature | Go Implementation |
|--------------|-------------------|
| `inbounds[].protocol=mixed` | HTTP CONNECT and SOCKS5 CONNECT |
| `inbounds[].protocol=tunnel` | TLS Server (MITM decryption) |
| `outbounds[].tls-repack-*` | `dialFront()` function |
| `routing.rules` | `rules[]` array |
| `dns.hosts` | Hardcoded redirects |
| `policy.levels` | Connection timeouts |
| Certificate `usage=issue` | CA.leafFor() |
| `fingerprint=chrome` | uTLS HelloChrome_Auto |
| `alpn=fromMitM` | ALPN copying |
| `verifyPeerCertByName` | verifyChain() |
| Block IPs | rejectBlockPage() |

This is an approximation of the supplied config. Geosite and GeoIP groups are
represented by hand-maintained domain rules, and the V2Ray fake DNS and DNS
server inbounds are not reproduced. SOCKS5 UDP ASSOCIATE is also unsupported.

## License

This is free and open source software for educational and research purposes.

**Use responsibly and at your own risk.**

## Donations

If you find this useful, consider supporting the original author **@patterniha**:

- **USDT (BEP20):** `0x76a768B53Ca77B43086946315f0BDF21156bF424`
- **USDT (TRC20):** `TU5gKvKqcXPn8itp1DouBCwcqGHMemBm8o`
- **TON:** `UQAc-mZB3y7uxWHKiMmq0ORZEYgycWDWZ4V1k73HsXvTJx-i`

---

**Happy Fronting! 🚀**
