# Configuration Guide

This document explains how to customize the MITM Domain Fronting Proxy.

## Table of Contents

1. [Adding New Fronting Profiles](#adding-new-fronting-profiles)
2. [Routing Rules](#routing-rules)
3. [Advanced Configuration](#advanced-configuration)
4. [Examples](#examples)

## Adding New Fronting Profiles

A fronting profile defines how to disguise traffic to a target domain.

### Profile Structure

```go
customFront := &Front{
    SNI:      "fake-domain.com",           // What the ISP sees
    DialHost: "cdn-edge.example.com",      // Optional: specific CDN IP/hostname
    VerifyAs: []string{                    // Certificate validation list
        "fake-domain.com",
        "real-target.com",
        "*.cdn.example.com",
    },
}
```

### Fields Explained

- **SNI** (required): The fake Server Name Indication sent in TLS ClientHello
  - This is what your ISP/firewall sees
  - Should be a commonly-allowed domain (e.g., Google, Microsoft, Cloudflare)
  - Must be served by the same CDN as your target

- **DialHost** (optional): Where to actually connect
  - If empty: connects to the target's real IP address
  - If set: connects to this specific hostname/IP instead
  - Useful for: CDN edge servers, DNS redirects, load balancers
  - Example: `"github.githubassets.com"` for Fastly CDN

- **VerifyAs**: List of allowed certificate names
  - The proxy verifies the CDN's certificate matches at least one name
  - Prevents MITM attacks from fake CDN servers
  - Include: fake SNI, real targets, CDN domains

## Routing Rules

Rules determine how traffic is handled. First match wins!

### Rule Structure

```go
{
    Suffixes:  []string{"example.com", "sub.example.com"},
    Action:    ActionFront,
    Front:     customFront,
    HTTP1Only: false,
}
```

### Fields

- **Suffixes**: Domain suffixes to match
  - Matches exact domain or any subdomain
  - Example: `"google.com"` matches `google.com` and `www.google.com`
  
- **Action**: What to do (required)
  - `ActionBlock`: Return 403 Forbidden
  - `ActionDirect`: Direct connection (no fronting)
  - `ActionFront`: Use domain fronting
  
- **Front**: Which profile to use (required if Action is ActionFront)
  
- **HTTP1Only**: Protocol restriction
  - `true`: Only offer HTTP/1.1 (no HTTP/2)
  - `false`: Offer both HTTP/2 and HTTP/1.1
  - Use `true` for video streaming (more stable)

## Advanced Configuration

### Block-Page Detection

The proxy can detect and avoid known block-page IPs:

```go
var blockPageCIDRs = []*net.IPNet{
    mustParseCIDR("10.10.34.0/24"),        // Iranian ISP block page
    mustParseCIDR("2001:4188:2:600::/64"), // IPv6 block page
}
```

Add more CIDRs as needed for your region.

### Timeouts

Adjust connection timeouts in the code:

```go
Timeout:       10 * time.Second,  // Connection timeout
KeepAlive:     11 * time.Second,  // TCP keepalive
FallbackDelay: 300 * time.Millisecond, // Happy Eyeballs delay
```

### Certificate Lifetime

Leaf certificates are valid for 1 hour by default:

```go
NotAfter: time.Now().Add(time.Hour),
```

Increase for better performance (less re-generation), decrease for security.

## Examples

### Example 1: Netflix via Cloudflare

```go
// Add to fronting profiles
netflixFront := &Front{
    SNI: "www.cloudflare.com",
    VerifyAs: []string{
        "www.cloudflare.com",
        "netflix.com",
        "*.netflix.com",
        "nflxvideo.net",
    },
}

// Add to routing rules (put BEFORE catch-all rules)
{
    Suffixes: []string{"netflix.com", "nflxvideo.net"},
    Action:   ActionFront,
    Front:    netflixFront,
},
```

### Example 2: Telegram via Google

```go
// Telegram uses Google Cloud CDN
telegramFront := &Front{
    SNI: "www.google.com",
    VerifyAs: []string{
        "www.google.com",
        "web.telegram.org",
        "*.telegram.org",
    },
}

{
    Suffixes: []string{"telegram.org", "t.me"},
    Action:   ActionFront,
    Front:    telegramFront,
},
```

### Example 3: Block All Ads

```go
// Add to rules (at the top for priority)
{
    Suffixes: []string{
        "doubleclick.net",
        "googlesyndication.com",
        "googleadservices.com",
        "adservice.google.com",
        "facebook.com/tr",        // Facebook tracking pixel
        "connect.facebook.net",   // Facebook SDK
        "analytics.google.com",
        "googletagmanager.com",
    },
    Action: ActionBlock,
},
```

### Example 4: Direct Local Traffic

```go
// Routes for local/internal domains (no fronting needed)
{
    Suffixes: []string{
        "localhost",
        "local",
        "internal",
        "lan",
        "home",
        "ir",              // Iranian TLD
        "192.168.0.0/16",  // Note: This won't work in Suffixes!
    },
    Action: ActionDirect,
},
```

**Note:** For IP-based routing, you need to modify the code's IP matching logic.

### Example 5: HTTP/1.1 Only for Streaming

```go
// Use HTTP/1.1 for better video streaming stability
{
    Suffixes: []string{
        "googlevideo.com",
        "video.google.com",
        "youtube.com/videoplayback",
    },
    Action:    ActionFront,
    Front:     googleFront,
    HTTP1Only: true,  // Force HTTP/1.1
},
```

### Example 6: Custom CDN Edge

```go
// Connect to specific Fastly edge for better routing
customFastly := &Front{
    SNI:      "github.githubassets.com",
    DialHost: "151.101.1.194",  // Specific Fastly IP
    VerifyAs: []string{
        "github.githubassets.com",
        "github.com",
        "*.github.com",
    },
}

{
    Suffixes: []string{"github.com"},
    Action:   ActionFront,
    Front:    customFastly,
},
```

## Finding the Right CDN

To determine which CDN serves a domain:

```bash
# Method 1: DNS lookup
nslookup target.com

# Method 2: Check IP ownership
whois 1.2.3.4

# Method 3: Check certificate
echo | openssl s_client -connect target.com:443 -servername target.com 2>/dev/null | openssl x509 -noout -text
```

Common CDN SNIs:
- **Cloudflare:** `www.cloudflare.com`, `one.one.one.one`
- **Fastly:** `www.fastly.com`, `github.com`
- **Google Cloud CDN:** `www.google.com`, `googleapis.com`
- **Akamai:** `www.akamai.com`, `akamaihd.net`
- **Amazon CloudFront:** `d1.awsstatic.com`, `aws.amazon.com`

## Testing Your Configuration

After modifying the rules, rebuild and test:

```powershell
# Rebuild
go build -o mitm.exe

# Test specific domain
$env:http_proxy="http://127.0.0.1:10808"
$env:https_proxy="http://127.0.0.1:10808"
curl -v https://your-test-domain.com
```

Look for these log lines to confirm fronting:
```
FRONT: youtube.com:443 via www.google.com
```

vs direct connection:
```
DIRECT: example.com:443
```

vs blocked:
```
BLOCKED: ads.example.com:443
```

## Performance Tuning

### For High Throughput

```go
// Increase certificate cache lifetime
NotAfter: time.Now().Add(24 * time.Hour),

// Increase TCP buffers (requires OS tuning too)
// In dialFront and handleDirect functions:
raw.(*net.TCPConn).SetReadBuffer(4 * 1024 * 1024)
raw.(*net.TCPConn).SetWriteBuffer(4 * 1024 * 1024)
```

### For Low Latency

```go
// Reduce handshake timeouts
ctx, cancel := context.WithTimeout(ctx, 5*time.Second)

// Disable Happy Eyeballs delay
FallbackDelay: 0,
```

### For Maximum Compatibility

```go
// Force HTTP/1.1 everywhere
protocols := []string{"http/1.1"}

// Use older TLS version
// (requires modifying uTLS configuration)
```

## Security Considerations

### Logging Sensitive Data

The current implementation logs connection attempts. To disable:

```go
// Comment out or remove log lines in serve():
// log.Printf("FRONT: %s:%s via %s", host, port, rule.Front.SNI)
// log.Printf("DIRECT: %s:%s", host, port)
```

### Certificate Pinning

Some apps use certificate pinning. They will fail with MITM. Solutions:

1. **Add to direct rules** (bypass MITM):
   ```go
   {
       Suffixes: []string{"banking-app.com"},
       Action:   ActionDirect,
   }
   ```

2. **Disable pinning** (Android):
   - Use Frida, Xposed, or LSPosed modules
   - Root device and modify app

3. **Use VPN mode** (non-MITM):
   - Consider using V2Ray directly for these apps
   - Or a VPN solution instead of HTTP proxy

## Troubleshooting

### "Certificate signed by unknown authority"

Your CA isn't trusted. Verify installation:

```powershell
certutil -store -user Root | Select-String "My Local MITM CA"
```

Should show your certificate. If not, re-run `setup.ps1` as Administrator.

### "ALPN mismatch"

The CDN doesn't support your requested protocol. Try:

```go
HTTP1Only: true,  // Force HTTP/1.1
```

### "Certificate verification failed"

The CDN's certificate doesn't match any name in `VerifyAs`. Add the missing name:

```go
// Check the error message for the actual certificate names
// Then add them to VerifyAs
VerifyAs: []string{
    "existing-name.com",
    "new-name-from-error.com",  // Add this
},
```

---

**Need help?** Check the main README.md or examine the V2Ray JSON config for more examples.
