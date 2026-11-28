//go:build mainv2

// MITM Domain Fronting Proxy (certificate generator variant)
//
// A Go implementation that replicates the V2Ray MITM-DomainFronting_v23 config.
// This proxy intercepts HTTPS traffic, decrypts it with a local CA, then re-encrypts it
// with domain fronting to bypass censorship. DNS lookups are also fronted (DoH over a
// fake SNI), so a poisoned local resolver can't block a domain before fronting even starts.
//
// Setup:
//  1. Build this variant: go build -tags mainv2 -o mitm-v2.exe mainv2.go
//  2. Generate a CA pair once: .\mitm-v2.exe -generate-cert
//     Existing valid mycert.crt and mycert.key files are read and kept.
//  3. Install mycert.crt as a trusted root certificate on your system
//  4. Run: .\mitm-v2.exe (add -v to log every host visited, for debugging only)
//  5. Configure your client to use HTTP proxy or SOCKS5: 127.0.0.1:10808
//
// Known limits (see chat for details): IPv4 (A records) only in the DoH resolver;
// plain http:// (non-CONNECT) requests aren't handled; test "github.com" against the
// Fastly anchor yourself, since the main site may not sit on the same edge as
// github.githubassets.com.
package main

import (
	"bufio"
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	utls "github.com/refraction-networking/utls"
)

var verbose bool // set by -v; controls per-connection host logging

// ═══════════════════════════════════════════════════════════════════════════
// CONFIGURATION: Domain Fronting Profiles
// ═══════════════════════════════════════════════════════════════════════════

// Front represents a domain fronting profile (tls-repack-* outbound in V2Ray)
type Front struct {
	SNI      string   // Fake SNI shown to ISP (e.g., www.google.com)
	DialHost string   // Optional: redirect to specific CDN edge (empty = use real IP)
	VerifyAs []string // Allowed certificate names for validation
}

var (
	// DNS profile - for DNS over HTTPS queries. This is now actually used
	// (see resolveHost / dohQuery below) instead of being dead config.
	dnsFront = &Front{
		SNI:      "www.microsoft.com",
		DialHost: "1.1.1.1", // Cloudflare DNS
		VerifyAs: []string{
			"www.microsoft.com", "www.google.com", "dns.google",
			"cloudflare-dns.com", "one.one.one.one",
		},
	}

	// Google profile - for Google services
	googleFront = &Front{
		SNI: "www.google.com",
		VerifyAs: []string{
			"www.google.com", "dns.google", "www.googlevideo.com",
			"www.youtube.com", "script.google.com", "googleapis.com",
			"gstatic.com", "ytimg.com", "ggpht.com", "googleusercontent.com",
		},
	}

	// Fastly profile - for Fastly CDN sites (GitHub Pages, Reddit, etc.)
	fastlyFront = &Front{
		SNI:      "github.githubassets.com",
		DialHost: "github.githubassets.com",
		VerifyAs: []string{
			"github.githubassets.com", "githubassets.com",
			"github.io", "githubusercontent.com", "fastly.com",
			"www.fastly.com", "developer.fastly.com", "reddit.com",
			"redd.it", "redditstatic.com", "www.python.org", "pypi.org",
			"cnn.com", "buzzfeed.com",
		},
	}

	// Meta profile - for Facebook, Instagram, WhatsApp
	metaFront = &Front{
		SNI: "www.microsoft.com",
		VerifyAs: []string{
			"www.microsoft.com", "www.google.com", "www.facebook.com",
			"www.instagram.com", "www.whatsapp.com", "www.meta.com",
			"www.fb.com", "www.whatsapp.net", "www.atlassolutions.com",
			"www.secure.facebook.com", "www.extern.facebook.com",
			"www.internet.org", "www.oculus.com", "www.wit.ai",
			"fbcdn.net", "cdninstagram.com",
		},
	}
)

// ═══════════════════════════════════════════════════════════════════════════
// ROUTING RULES
// ═══════════════════════════════════════════════════════════════════════════

// Action represents what to do with a connection.
// ActionDirect is the zero value on purpose: a Rule{} that forgets to set
// Action falls back to the safe "just connect normally" behavior instead of
// silently blocking.
type Action int

const (
	ActionDirect Action = iota // Direct connection (no fronting)
	ActionFront                // Use domain fronting
	ActionBlock                // Block the connection (403)
)

// Rule defines routing behavior for matched domains
type Rule struct {
	Suffixes  []string // Domain suffixes to match
	Action    Action   // What to do
	Front     *Front   // Which fronting profile to use (if ActionFront)
	HTTP1Only bool     // Force HTTP/1.1 only (for compatibility)
	LocalDNS  bool     // Resolve with the system resolver, not DoH (.ir and LAN names)
}

// Routing rules (order matters - first match wins!)
var rules = []Rule{
	// Block ads and tracking
	{
		Suffixes: []string{
			"doubleclick.net", "googlesyndication.com", "googleadservices.com",
			"google-analytics.com", "googletagmanager.com", "googletagservices.com",
		},
		Action: ActionBlock,
	},

	// Direct connections (no fronting) for local/Iranian sites
	{
		Suffixes: []string{
			"ir", "localhost", "local",
		},
		Action:   ActionDirect,
		LocalDNS: true, // like the original config: .ir / private names use the local resolver
	},

	// Google Video - HTTP/1.1 only for stability
	{
		Suffixes:  []string{"googlevideo.com"},
		Action:    ActionFront,
		Front:     googleFront,
		HTTP1Only: true,
	},

	// Google services - full fronting with HTTP/2 support
	{
		Suffixes: []string{
			"google.com", "youtube.com", "ytimg.com", "ggpht.com",
			"gstatic.com", "googleapis.com", "googleusercontent.com",
		},
		Action: ActionFront,
		Front:  googleFront,
	},

	// Fastly CDN sites. NOTE: "github.com" (the main site) is deliberately
	// left out here - test it yourself before adding it back, since it may
	// not be served from the same edge as the github.githubassets.com anchor.
	{
		Suffixes: []string{
			"github.io", "githubusercontent.com",
			"githubassets.com", "reddit.com", "redd.it", "redditstatic.com",
			"cnn.com", "buzzfeed.com", "python.org", "pypi.org",
			"fastly.com", "fastly.net",
		},
		Action: ActionFront,
		Front:  fastlyFront,
	},

	// Meta/Facebook services
	{
		Suffixes: []string{
			"facebook.com", "instagram.com", "whatsapp.com",
			"fbcdn.net", "cdninstagram.com", "meta.com", "fb.com",
		},
		Action: ActionFront,
		Front:  metaFront,
	},
}

// match finds the first matching rule for a given hostname
func match(host string) *Rule {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for i := range rules {
		for _, suffix := range rules[i].Suffixes {
			if host == suffix || strings.HasSuffix(host, "."+suffix) {
				return &rules[i]
			}
		}
	}
	return nil // No match = direct connection
}

// ═══════════════════════════════════════════════════════════════════════════
// FRONTED DNS-OVER-HTTPS RESOLVER
// ═══════════════════════════════════════════════════════════════════════════
//
// Without this, net.Dialer falls back to the system resolver, which a censor
// can poison. We resolve A records ourselves over a TLS connection that uses
// the same domain-fronting trick as everything else (fake SNI, real request
// aimed at Cloudflare's DoH endpoint), then dial the returned IP directly so
// the system resolver is never consulted for a fronted domain.

type dnsCacheEntry struct {
	ips     []net.IP
	expires time.Time
}

var (
	dnsCacheMu   sync.Mutex
	dnsCache     = map[string]dnsCacheEntry{}
	dohDownUntil time.Time // circuit breaker: skip DoH until this moment after a transport failure
)

// errNoRecords means DoH worked but the name has no usable A record (NXDOMAIN,
// AAAA-only, or an invalid name). That is an answer, not an outage: no
// fallback to the system resolver and no circuit-breaker trip.
var errNoRecords = errors.New("doh: no A records")
var errCACreationDeclined = errors.New("CA certificate creation declined")

// buildDNSQuery encodes a minimal RFC 1035 question for an A record.
func buildDNSQuery(name string) ([]byte, error) {
	var msg []byte
	msg = append(msg, 0xAB, 0xCD) // ID (arbitrary, unused over DoH)
	msg = append(msg, 0x01, 0x00) // flags: standard query, recursion desired
	msg = append(msg, 0x00, 0x01) // QDCOUNT = 1
	msg = append(msg, 0x00, 0x00) // ANCOUNT
	msg = append(msg, 0x00, 0x00) // NSCOUNT
	msg = append(msg, 0x00, 0x00) // ARCOUNT

	for _, label := range strings.Split(strings.TrimSuffix(name, "."), ".") {
		if label == "" || len(label) > 63 {
			return nil, fmt.Errorf("%w: invalid DNS label in %q", errNoRecords, name)
		}
		msg = append(msg, byte(len(label)))
		msg = append(msg, label...)
	}
	msg = append(msg, 0x00)       // root label
	msg = append(msg, 0x00, 0x01) // QTYPE = A
	msg = append(msg, 0x00, 0x01) // QCLASS = IN
	return msg, nil
}

// parseDNSAnswerIPs extracts A-record IPs from a wire-format DNS response.
// It does not need to fully parse the question section's content, only skip
// past it, since we already know what we asked.
func parseDNSAnswerIPs(resp []byte) ([]net.IP, error) {
	if len(resp) < 12 {
		return nil, errors.New("dns response too short")
	}
	qdcount := binary.BigEndian.Uint16(resp[4:6])
	ancount := binary.BigEndian.Uint16(resp[6:8])

	pos := 12
	skipName := func(p int) (int, error) {
		for {
			if p >= len(resp) {
				return 0, errors.New("name runs past end of message")
			}
			l := int(resp[p])
			if l == 0 {
				return p + 1, nil
			}
			if l&0xC0 == 0xC0 { // compression pointer
				return p + 2, nil
			}
			p += 1 + l
		}
	}

	var err error
	for i := 0; i < int(qdcount); i++ {
		pos, err = skipName(pos)
		if err != nil {
			return nil, err
		}
		pos += 4 // QTYPE + QCLASS
	}

	var ips []net.IP
	for i := 0; i < int(ancount); i++ {
		pos, err = skipName(pos)
		if err != nil {
			return nil, err
		}
		if pos+10 > len(resp) {
			return nil, errors.New("answer record truncated")
		}
		rtype := binary.BigEndian.Uint16(resp[pos : pos+2])
		rdlen := int(binary.BigEndian.Uint16(resp[pos+8 : pos+10]))
		pos += 10
		if pos+rdlen > len(resp) {
			return nil, errors.New("rdata truncated")
		}
		if rtype == 1 && rdlen == 4 { // A record
			ip := make(net.IP, 4)
			copy(ip, resp[pos:pos+4]) // don't keep the whole response buffer alive
			ips = append(ips, ip)
		}
		pos += rdlen
	}
	return ips, nil
}

// dohQuery performs one fronted DNS-over-HTTPS lookup for an A record.
func dohQuery(ctx context.Context, name string) ([]net.IP, error) {
	// Own, shorter budget so a dead DoH endpoint can't eat the whole 15s.
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	body, err := buildDNSQuery(name)
	if err != nil {
		return nil, err
	}

	conn, err := dialFront(ctx, dnsFront, dnsFront.DialHost, dnsFront.SNI, "http/1.1")
	if err != nil {
		return nil, fmt.Errorf("doh dial: %w", err)
	}
	defer conn.Close()

	req := fmt.Sprintf(
		"POST /dns-query HTTP/1.1\r\nHost: cloudflare-dns.com\r\nContent-Type: application/dns-message\r\nContent-Length: %d\r\nConnection: close\r\n\r\n",
		len(body),
	)
	if _, err := conn.Write(append([]byte(req), body...)); err != nil {
		return nil, fmt.Errorf("doh write: %w", err)
	}

	conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	resp, err := http.ReadResponse(bufio.NewReader(conn), nil)
	if err != nil {
		return nil, fmt.Errorf("doh read: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh status %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, fmt.Errorf("doh body: %w", err)
	}
	ips, err := parseDNSAnswerIPs(raw)
	if err != nil {
		return nil, fmt.Errorf("doh parse: %w", err)
	}
	if len(ips) == 0 {
		return nil, errNoRecords
	}
	return ips, nil
}

// resolveHost resolves via fronted DoH first, falling back to the system
// resolver only if DoH itself is unreachable - never the reverse, since the
// system resolver is the thing we don't trust.
//   - DoH answers are cached for 5 minutes.
//   - System-resolver fallback answers are NOT cached (they may be poisoned).
//   - After a DoH transport failure, DoH is skipped for 30 seconds so one
//     blocked or slow DoH endpoint can't stall every new connection.
func resolveHost(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}

	dnsCacheMu.Lock()
	if e, ok := dnsCache[host]; ok && time.Now().Before(e.expires) {
		dnsCacheMu.Unlock()
		return e.ips, nil
	}
	skipDoH := time.Now().Before(dohDownUntil)
	dnsCacheMu.Unlock()

	var dohErr error
	if !skipDoH {
		ips, err := dohQuery(ctx, host)
		if err == nil {
			dnsCacheMu.Lock()
			if len(dnsCache) > 4096 { // crude cap so the map can't grow forever
				dnsCache = map[string]dnsCacheEntry{}
			}
			dnsCache[host] = dnsCacheEntry{ips: ips, expires: time.Now().Add(5 * time.Minute)}
			dnsCacheMu.Unlock()
			return ips, nil
		}
		if errors.Is(err, errNoRecords) {
			return nil, err // DoH answered: the name has no usable A record
		}
		dohErr = err
		dnsCacheMu.Lock()
		dohDownUntil = time.Now().Add(30 * time.Second)
		dnsCacheMu.Unlock()
		if verbose {
			log.Printf("DoH failed for %s (%v); using system resolver for 30s", host, err)
		}
	}

	ips, err := resolveLocal(ctx, host)
	if err != nil {
		if dohErr != nil {
			return nil, fmt.Errorf("doh: %w; system resolver: %v", dohErr, err)
		}
		return nil, err
	}
	return ips, nil
}

// resolveLocal uses the system resolver (IPv4 only, to match the DoH path).
func resolveLocal(ctx context.Context, host string) ([]net.IP, error) {
	if ip := net.ParseIP(host); ip != nil {
		return []net.IP{ip}, nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	if len(ips) == 0 {
		return nil, fmt.Errorf("no addresses for %s", host)
	}
	return ips, nil
}

// ═══════════════════════════════════════════════════════════════════════════
// LOCAL CA: Dynamic Certificate Generation
// ═══════════════════════════════════════════════════════════════════════════

// GenerateCA creates a self-signed P-256 CA certificate and matching private
// key. Existing files are never overwritten.
func GenerateCA(crtFile, keyFile string) error {
	if crtFile == "" || keyFile == "" {
		return errors.New("certificate and key file paths must not be empty")
	}
	if crtFile == keyFile {
		return errors.New("certificate and key must use different file paths")
	}
	for _, path := range []string{crtFile, keyFile} {
		if _, err := os.Lstat(path); err == nil {
			return fmt.Errorf("refusing to overwrite existing file %s", path)
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("cannot check %s: %w", path, err)
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return fmt.Errorf("generate CA private key: %w", err)
	}

	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return fmt.Errorf("generate CA serial number: %w", err)
	}
	if serial.Sign() == 0 {
		serial.SetInt64(1)
	}

	now := time.Now()
	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "My Local MITM CA"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(825 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}

	certDER, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return fmt.Errorf("create CA certificate: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return fmt.Errorf("encode CA private key: %w", err)
	}

	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certDER})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := writeNewFile(crtFile, certPEM, 0o644); err != nil {
		return fmt.Errorf("write CA certificate: %w", err)
	}
	if err := writeNewFile(keyFile, keyPEM, 0o600); err != nil {
		if cleanupErr := os.Remove(crtFile); cleanupErr != nil && !errors.Is(cleanupErr, os.ErrNotExist) {
			return fmt.Errorf("write CA private key: %w (could not remove partial certificate %s: %v)", err, crtFile, cleanupErr)
		}
		return fmt.Errorf("write CA private key: %w", err)
	}
	return nil
}

// writeNewFile creates a file exclusively, so a race or existing file cannot
// cause certificate material to be silently replaced.
func writeNewFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	if n, writeErr := f.Write(data); writeErr != nil || n != len(data) {
		_ = f.Close()
		_ = os.Remove(path)
		if writeErr != nil {
			return writeErr
		}
		return io.ErrShortWrite
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return err
	}
	return nil
}

// loadOrCreateCA reuses a complete existing CA pair. It generates one only
// when neither file exists, and refuses to guess when the pair is incomplete.
func loadOrCreateCA(crtFile, keyFile string) (*CA, bool, error) {
	certExists, err := fileExists(crtFile)
	if err != nil {
		return nil, false, fmt.Errorf("check CA certificate: %w", err)
	}
	keyExists, err := fileExists(keyFile)
	if err != nil {
		return nil, false, fmt.Errorf("check CA private key: %w", err)
	}
	if certExists != keyExists {
		return nil, false, fmt.Errorf("incomplete CA pair: both %s and %s must exist; existing files were left untouched", crtFile, keyFile)
	}

	generated := false
	if !certExists {
		if !confirmCACreation(crtFile, keyFile) {
			return nil, false, errCACreationDeclined
		}
		if err := GenerateCA(crtFile, keyFile); err != nil {
			return nil, false, err
		}
		generated = true
	}
	ca, err := LoadCA(crtFile, keyFile)
	if err != nil {
		return nil, generated, err
	}
	return ca, generated, nil
}

func confirmCACreation(crtFile, keyFile string) bool {
	fmt.Println("No CA certificate and private key were found.")
	fmt.Println("The proxy needs a CA pair to create certificates for intercepted HTTPS sites.")
	fmt.Printf("Create %s and %s now? [y/N]: ", crtFile, keyFile)

	input := bufio.NewScanner(os.Stdin)
	if !input.Scan() {
		fmt.Println("No confirmation received; no certificate files were created.")
		return false
	}
	answer := strings.ToLower(strings.TrimSpace(input.Text()))
	if answer != "y" && answer != "yes" {
		fmt.Println("Certificate creation cancelled; no certificate files were created.")
		return false
	}
	return true
}

func fileExists(path string) (bool, error) {
	_, err := os.Stat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, err
}

// CA manages the local certificate authority for MITM
type CA struct {
	cert  *x509.Certificate
	key   crypto.Signer
	mu    sync.Mutex
	cache map[string]*tls.Certificate
}

// LoadCA loads the CA certificate and private key from files
func LoadCA(crtFile, keyFile string) (*CA, error) {
	// Best-effort lockdown: the CA key can mint a cert for anything, so it
	// should not be world/group readable. This only works on POSIX systems;
	// ignore the error on platforms where chmod isn't meaningful (Windows).
	if err := os.Chmod(keyFile, 0o600); err != nil && !os.IsNotExist(err) {
		log.Printf("warning: could not chmod %s to 0600: %v", keyFile, err)
	}

	pair, err := tls.LoadX509KeyPair(crtFile, keyFile)
	if err != nil {
		return nil, fmt.Errorf("failed to load CA files: %w", err)
	}

	cert, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, fmt.Errorf("failed to parse CA certificate: %w", err)
	}

	if !cert.IsCA {
		return nil, errors.New("certificate is not a CA (basicConstraints CA:TRUE missing)")
	}

	signer, ok := pair.PrivateKey.(crypto.Signer)
	if !ok {
		return nil, errors.New("CA private key cannot sign")
	}

	return &CA{
		cert:  cert,
		key:   signer,
		cache: make(map[string]*tls.Certificate),
	}, nil
}

// leafFor generates or retrieves a cached leaf certificate for the given hostname
func (ca *CA) leafFor(host string) (*tls.Certificate, error) {
	ca.mu.Lock()
	defer ca.mu.Unlock()

	// Return cached cert if still valid
	if cached, ok := ca.cache[host]; ok {
		if time.Until(cached.Leaf.NotAfter) > 5*time.Minute {
			return cached, nil
		}
	}

	// Generate new leaf certificate
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("failed to generate leaf key: %w", err)
	}

	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, fmt.Errorf("failed to generate serial: %w", err)
	}

	template := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: host},
		NotBefore:             time.Now().Add(-5 * time.Minute), // Clock skew tolerance
		NotAfter:              time.Now().Add(time.Hour),        // 1 hour validity
		KeyUsage:              x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	// Add SAN (Subject Alternative Name)
	if ip := net.ParseIP(host); ip != nil {
		template.IPAddresses = []net.IP{ip}
	} else {
		template.DNSNames = []string{host}
	}

	// Sign the certificate
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &leafKey.PublicKey, ca.key)
	if err != nil {
		return nil, fmt.Errorf("failed to create certificate: %w", err)
	}

	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, fmt.Errorf("failed to parse created certificate: %w", err)
	}

	cert := &tls.Certificate{
		Certificate: [][]byte{der},
		PrivateKey:  leafKey,
		Leaf:        leaf,
	}

	ca.cache[host] = cert
	return cert, nil
}

// ═══════════════════════════════════════════════════════════════════════════
// DOMAIN FRONTING DIALER
// ═══════════════════════════════════════════════════════════════════════════

// dialFront establishes a TLS connection with domain fronting.
// If front.DialHost is empty, the real target is resolved via resolveHost
// (fronted DoH, falling back to system DNS) instead of letting net.Dialer
// use the system resolver directly - this is what closes the DNS-poisoning
// gap from the previous version.
func dialFront(ctx context.Context, front *Front, target, clientSNI, alpn string) (net.Conn, error) {
	raw, err := dialFrontRaw(ctx, front, target)
	if err != nil {
		return nil, err
	}
	return dialFrontConn(ctx, front, clientSNI, alpn, raw)
}

// dialFrontRaw resolves the selected front and establishes its TCP connection.
// SOCKS5 uses this before replying success, since its success reply promises
// that the requested TCP tunnel has been established.
func dialFrontRaw(ctx context.Context, front *Front, target string) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	dialTo := front.DialHost
	if dialTo == "" {
		dialTo = target
	}

	ips, err := resolveHost(ctx, dialTo)
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", dialTo, err)
	}

	dialer := &net.Dialer{
		Timeout:       5 * time.Second, // per IP: leaves room to try the next one inside the 15s budget
		KeepAlive:     11 * time.Second,
		FallbackDelay: 300 * time.Millisecond,
		Control:       rejectBlockPage, // Reject known block-page IPs
	}

	var raw net.Conn
	var lastErr error
	for _, ip := range ips {
		raw, lastErr = dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), "443"))
		if lastErr == nil {
			break
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("dial failed for all resolved IPs of %s: %w", dialTo, lastErr)
	}
	return raw, nil
}

// dialFrontConn performs the TLS handshake over an already-established TCP
// connection using the selected front's SNI and the client's negotiated ALPN.
func dialFrontConn(ctx context.Context, front *Front, clientSNI, alpn string, raw net.Conn) (net.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	// Create uTLS client with fake SNI
	config := &utls.Config{
		ServerName:         front.SNI, // FAKE SNI (what ISP sees)
		InsecureSkipVerify: true,      // We verify manually below
	}
	uconn := utls.UClient(raw, config, utls.HelloCustom)

	// Apply Chrome fingerprint
	spec, err := utls.UTLSIdToSpec(utls.HelloChrome_Auto)
	if err != nil {
		raw.Close()
		return nil, fmt.Errorf("failed to get Chrome spec: %w", err)
	}

	// Set ALPN to match browser's protocol
	for _, ext := range spec.Extensions {
		if alpnExt, ok := ext.(*utls.ALPNExtension); ok {
			alpnExt.AlpnProtocols = []string{alpn}
		}
	}

	if err := uconn.ApplyPreset(&spec); err != nil {
		raw.Close()
		return nil, fmt.Errorf("failed to apply uTLS preset: %w", err)
	}

	// Perform TLS handshake
	if err := uconn.HandshakeContext(ctx); err != nil {
		raw.Close()
		return nil, fmt.Errorf("TLS handshake failed (SNI: %s): %w", front.SNI, err)
	}

	// Verify ALPN match
	state := uconn.ConnectionState()
	negotiated := state.NegotiatedProtocol
	if negotiated == "" {
		negotiated = "http/1.1"
	}
	if negotiated != alpn {
		raw.Close()
		return nil, fmt.Errorf("ALPN mismatch: edge negotiated %q, browser uses %q", negotiated, alpn)
	}

	// Verify certificate against allowed names
	allowedNames := append([]string{clientSNI}, front.VerifyAs...)
	if err := verifyChain(state.PeerCertificates, allowedNames); err != nil {
		raw.Close()
		return nil, fmt.Errorf("certificate verification failed: %w", err)
	}

	return uconn, nil
}

// verifyChain verifies the certificate chain and hostname
func verifyChain(certs []*x509.Certificate, allowedNames []string) error {
	if len(certs) == 0 {
		return errors.New("no peer certificate")
	}

	// Build intermediate pool
	intermediates := x509.NewCertPool()
	for _, cert := range certs[1:] {
		intermediates.AddCert(cert)
	}

	// Verify chain to system roots
	if _, err := certs[0].Verify(x509.VerifyOptions{Intermediates: intermediates}); err != nil {
		return fmt.Errorf("chain verification failed: %w", err)
	}

	// Verify at least one allowed name matches
	for _, name := range allowedNames {
		if certs[0].VerifyHostname(name) == nil {
			return nil // Success!
		}
	}

	return fmt.Errorf("certificate names %v don't match any allowed name", certs[0].DNSNames)
}

// ISP block-page detection (from V2Ray config)
var blockPageCIDRs = []*net.IPNet{
	mustParseCIDR("10.10.34.0/24"),
	mustParseCIDR("2001:4188:2:600::/64"),
}

func mustParseCIDR(s string) *net.IPNet {
	_, network, err := net.ParseCIDR(s)
	if err != nil {
		panic(fmt.Sprintf("invalid CIDR %s: %v", s, err))
	}
	return network
}

// rejectBlockPage rejects connections to known ISP block-page IPs
func rejectBlockPage(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return nil // Can't parse, let it through
	}

	ip := net.ParseIP(host)
	if ip == nil {
		return nil
	}

	for _, cidr := range blockPageCIDRs {
		if cidr.Contains(ip) {
			return errors.New("rejected: DNS answer is ISP block-page")
		}
	}

	return nil
}

// ═══════════════════════════════════════════════════════════════════════════
// PROXY SERVER
// ═══════════════════════════════════════════════════════════════════════════

// Proxy is the main MITM proxy server
type Proxy struct {
	ca *CA
}

// NewProxy creates a new proxy instance
func NewProxy(ca *CA) *Proxy {
	return &Proxy{ca: ca}
}

// handleFronted handles a fronted HTTPS connection
func (p *Proxy) handleFronted(ctx context.Context, clientConn net.Conn, host string, rule *Rule) error {
	return p.handleFrontedWithUpstream(ctx, clientConn, host, rule, nil)
}

// handleFrontedWithUpstream accepts an optional preconnected upstream socket.
// SOCKS5 supplies one so its success reply follows a successful TCP dial.
func (p *Proxy) handleFrontedWithUpstream(ctx context.Context, clientConn net.Conn, host string, rule *Rule, upstreamRaw net.Conn) error {
	if upstreamRaw != nil {
		defer upstreamRaw.Close()
	}

	// Determine ALPN protocols based on rule
	protocols := []string{"h2", "http/1.1"}
	if rule.HTTP1Only {
		protocols = []string{"http/1.1"}
	}

	// Step 1: Terminate client TLS with our CA certificate
	tlsConfig := &tls.Config{
		NextProtos: protocols,
		GetCertificate: func(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
			name := hello.ServerName
			if name == "" {
				name = host
			}
			return p.ca.leafFor(name)
		},
	}

	serverConn := tls.Server(clientConn, tlsConfig)

	// Perform server-side handshake
	hsCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	if err := serverConn.HandshakeContext(hsCtx); err != nil {
		return fmt.Errorf("MITM handshake failed (is mycert.crt trusted?): %w", err)
	}

	// Extract negotiated protocol and SNI
	state := serverConn.ConnectionState()
	alpn := state.NegotiatedProtocol
	if alpn == "" {
		alpn = "http/1.1"
	}
	sni := state.ServerName
	if sni == "" {
		sni = host
	}

	// Step 2: Establish fronted connection to upstream
	var upstreamConn net.Conn
	var err error
	if upstreamRaw != nil {
		upstreamConn, err = dialFrontConn(ctx, rule.Front, sni, alpn, upstreamRaw)
	} else {
		upstreamConn, err = dialFront(ctx, rule.Front, host, sni, alpn)
	}
	if err != nil {
		serverConn.Close()
		return fmt.Errorf("fronting failed: %w", err)
	}
	defer upstreamConn.Close()

	// Step 3: Bidirectional copy (the actual proxying)
	pipe(serverConn, upstreamConn)
	return nil
}

// handleDirect handles a direct (non-fronted) connection. Unmatched hosts
// resolve via DoH-first resolveHost, so a poisoned answer doesn't get through.
// Hosts whose rule sets LocalDNS (.ir, localhost, .local) use the system
// resolver instead: they must get local answers, and LAN names must never be
// sent to an outside resolver.
func (p *Proxy) handleDirect(ctx context.Context, clientConn net.Conn, host, port string, rule *Rule) error {
	upstreamConn, err := dialDirect(ctx, host, port, rule)
	if err != nil {
		return err
	}
	defer upstreamConn.Close()

	pipe(clientConn, upstreamConn)
	return nil
}

// dialDirect returns a connection to the destination using the same DNS policy
// as the regular proxy path. It is also used to make SOCKS5 success replies
// accurately reflect whether the destination TCP connection was established.
func dialDirect(ctx context.Context, host, port string, rule *Rule) (net.Conn, error) {
	var ips []net.IP
	var err error
	if rule != nil && rule.LocalDNS {
		ips, err = resolveLocal(ctx, host)
	} else {
		ips, err = resolveHost(ctx, host)
	}
	if err != nil {
		return nil, fmt.Errorf("resolve %s: %w", host, err)
	}

	dialer := &net.Dialer{
		Timeout:       5 * time.Second,
		KeepAlive:     11 * time.Second,
		FallbackDelay: 300 * time.Millisecond,
		Control:       rejectBlockPage,
	}

	var upstreamConn net.Conn
	var lastErr error
	for _, ip := range ips {
		upstreamConn, lastErr = dialer.DialContext(ctx, "tcp", net.JoinHostPort(ip.String(), port))
		if lastErr == nil {
			break
		}
	}
	if upstreamConn == nil {
		return nil, fmt.Errorf("direct dial failed for all resolved IPs of %s: %w", host, lastErr)
	}
	return upstreamConn, nil
}

// pipe performs bidirectional copy between two connections
func pipe(a, b net.Conn) {
	done := make(chan struct{}, 2)

	cp := func(dst, src net.Conn) { // renamed from "copy" - that shadowed the builtin
		io.Copy(dst, src)
		done <- struct{}{}
	}

	go cp(a, b)
	go cp(b, a)

	<-done // Wait for one direction to finish
	a.Close()
	b.Close()
	<-done // Wait for other direction to finish
}

// bufConn wraps a connection with a buffered reader
type bufConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *bufConn) Read(b []byte) (int, error) {
	return c.r.Read(b)
}

// serve handles HTTP CONNECT and SOCKS5 clients on the same listener, matching
// the V2Ray "mixed" inbound. SOCKS5 UDP ASSOCIATE is not implemented.
func (p *Proxy) serve(rawConn net.Conn) {
	defer rawConn.Close()
	reader := bufio.NewReader(rawConn)
	rawConn.SetReadDeadline(time.Now().Add(15 * time.Second))

	first, err := reader.Peek(1)
	if err != nil {
		if verbose {
			log.Printf("Failed to read client protocol: %v", err)
		}
		return
	}
	if first[0] == 0x05 {
		p.serveSOCKS5(rawConn, reader)
		return
	}
	p.serveHTTP(rawConn, reader)
}

func (p *Proxy) serveHTTP(rawConn net.Conn, reader *bufio.Reader) {
	req, err := http.ReadRequest(reader)
	if err != nil {
		if verbose {
			log.Printf("Failed to read request: %v", err)
		}
		return
	}

	rawConn.SetReadDeadline(time.Time{}) // Clear deadline

	// Only handle CONNECT method. Plain http:// (non-TLS) requests are not
	// supported by this proxy - only HTTPS via CONNECT.
	if req.Method != http.MethodConnect {
		if verbose {
			log.Printf("Unsupported method: %s", req.Method)
		}
		rawConn.Write([]byte("HTTP/1.1 405 Method Not Allowed\r\n\r\n"))
		return
	}

	// Parse target host and port
	host, port, err := net.SplitHostPort(req.Host)
	if err != nil {
		if verbose {
			log.Printf("Invalid host: %s", req.Host)
		}
		rawConn.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
		return
	}

	// Find matching routing rule
	rule := match(host)

	// Handle based on action
	if rule != nil && rule.Action == ActionBlock {
		if verbose {
			log.Printf("BLOCKED: %s:%s", host, port)
		}
		rawConn.Write([]byte("HTTP/1.1 403 Forbidden\r\n\r\n"))
		return
	}

	// Send 200 OK to establish tunnel
	if _, err := rawConn.Write([]byte("HTTP/1.1 200 Connection Established\r\n\r\n")); err != nil {
		if verbose {
			log.Printf("Failed to send 200 OK: %v", err)
		}
		return
	}

	// Wrap connection to replay buffered data
	clientConn := &bufConn{rawConn, reader}
	ctx := context.Background()

	var proxyErr error
	if rule != nil && rule.Action == ActionFront && port == "443" {
		if verbose {
			log.Printf("FRONT: %s:%s via %s", host, port, rule.Front.SNI)
		}
		proxyErr = p.handleFronted(ctx, clientConn, host, rule)
	} else {
		if verbose {
			log.Printf("DIRECT: %s:%s", host, port)
		}
		proxyErr = p.handleDirect(ctx, clientConn, host, port, rule)
	}

	if proxyErr != nil {
		log.Printf("Error proxying %s:%s: %v", host, port, proxyErr) // errors always logged
	}
}

// serveSOCKS5 accepts the no-authentication SOCKS5 CONNECT command. The
// destination hostname is retained when the client sends ATYP=DOMAIN, which
// lets the same hostname routing rules used by HTTP CONNECT apply here.
func (p *Proxy) serveSOCKS5(rawConn net.Conn, reader *bufio.Reader) {
	writeFailure := func(code byte) {
		_, _ = rawConn.Write([]byte{0x05, code, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	}

	var greeting [2]byte
	if _, err := io.ReadFull(reader, greeting[:]); err != nil || greeting[0] != 0x05 {
		return
	}
	methods := make([]byte, int(greeting[1]))
	if _, err := io.ReadFull(reader, methods); err != nil {
		return
	}
	noAuth := false
	for _, method := range methods {
		if method == 0x00 {
			noAuth = true
			break
		}
	}
	if !noAuth {
		_, _ = rawConn.Write([]byte{0x05, 0xff})
		return
	}
	if _, err := rawConn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}

	var request [4]byte
	if _, err := io.ReadFull(reader, request[:]); err != nil || request[0] != 0x05 || request[2] != 0x00 {
		return
	}
	if request[1] != 0x01 { // CONNECT only; UDP ASSOCIATE and BIND are unsupported.
		writeFailure(0x07)
		return
	}

	var host string
	switch request[3] {
	case 0x01: // IPv4
		addr := make([]byte, net.IPv4len)
		if _, err := io.ReadFull(reader, addr); err != nil {
			return
		}
		host = net.IP(addr).String()
	case 0x03: // Domain name
		length, err := reader.ReadByte()
		if err != nil || length == 0 {
			writeFailure(0x08)
			return
		}
		name := make([]byte, int(length))
		if _, err := io.ReadFull(reader, name); err != nil {
			return
		}
		host = string(name)
	case 0x04: // IPv6
		addr := make([]byte, net.IPv6len)
		if _, err := io.ReadFull(reader, addr); err != nil {
			return
		}
		host = net.IP(addr).String()
	default:
		writeFailure(0x08)
		return
	}

	var portBytes [2]byte
	if _, err := io.ReadFull(reader, portBytes[:]); err != nil {
		return
	}
	port := fmt.Sprintf("%d", binary.BigEndian.Uint16(portBytes[:]))
	if port == "0" {
		writeFailure(0x01)
		return
	}

	rule := match(host)
	if rule != nil && rule.Action == ActionBlock {
		if verbose {
			log.Printf("BLOCKED: %s:%s (SOCKS5)", host, port)
		}
		writeFailure(0x02)
		return
	}

	ctx := context.Background()
	var proxyErr error
	fronted := rule != nil && rule.Action == ActionFront && port == "443"
	var upstreamConn net.Conn
	if fronted {
		upstreamConn, proxyErr = dialFrontRaw(ctx, rule.Front, host)
	} else {
		upstreamConn, proxyErr = dialDirect(ctx, host, port, rule)
	}
	if proxyErr != nil {
		writeFailure(0x04) // Host unreachable (including resolution and dial errors).
		log.Printf("Error opening SOCKS5 %s:%s: %v", host, port, proxyErr)
		return
	}

	if _, err := rawConn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
		upstreamConn.Close()
		return
	}
	rawConn.SetReadDeadline(time.Time{})

	if fronted {
		if verbose {
			log.Printf("FRONT: %s:%s via %s (SOCKS5)", host, port, rule.Front.SNI)
		}
		proxyErr = p.handleFrontedWithUpstream(ctx, rawConn, host, rule, upstreamConn)
	} else {
		if verbose {
			log.Printf("DIRECT: %s:%s (SOCKS5)", host, port)
		}
		pipe(rawConn, upstreamConn)
	}
	if proxyErr != nil {
		log.Printf("Error proxying SOCKS5 %s:%s: %v", host, port, proxyErr)
	}
}

// ═══════════════════════════════════════════════════════════════════════════
// MAIN
// ═══════════════════════════════════════════════════════════════════════════

func main() {
	flag.BoolVar(&verbose, "v", false, "log every host visited (debugging only - leave off for daily use)")
	generateCertOnly := flag.Bool("generate-cert", false, "create mycert.crt and mycert.key if missing, or validate and reuse the existing pair, then exit")
	flag.Parse()

	if *generateCertOnly {
		_, generated, err := loadOrCreateCA("mycert.crt", "mycert.key")
		if err != nil {
			if errors.Is(err, errCACreationDeclined) {
				return
			}
			log.Fatal("❌ Could not prepare CA certificate: ", err)
		}
		if generated {
			log.Println("✓ Generated mycert.crt and mycert.key")
		} else {
			log.Println("✓ Existing mycert.crt and mycert.key are valid; kept them unchanged")
		}
		log.Println("Install mycert.crt as a trusted root certificate before using HTTPS interception.")
		log.Println("Keep mycert.key private; anyone with it can issue certificates for any site.")
		return
	}

	log.Println("╔════════════════════════════════════════════════════════════════╗")
	log.Println("║      MITM Domain Fronting Proxy v1.2                          ║")
	log.Println("║      Based on V2Ray MITM-DomainFronting_v23 config            ║")
	log.Println("╚════════════════════════════════════════════════════════════════╝")
	log.Println()

	// Reuse a valid CA pair, creating one only on a first run with no files.
	ca, generated, err := loadOrCreateCA("mycert.crt", "mycert.key")
	if err != nil {
		if errors.Is(err, errCACreationDeclined) {
			return
		}
		log.Fatal("❌ Failed to prepare CA certificate:", err)
	}
	if generated {
		log.Println("✓ Generated mycert.crt and mycert.key")
		log.Println("  Install mycert.crt as a trusted root certificate before using HTTPS interception")
		log.Println("  Keep mycert.key private")
	}
	log.Println("✓ CA certificate loaded successfully")

	// Create proxy
	proxy := NewProxy(ca)

	// Start listening
	listener, err := net.Listen("tcp", "127.0.0.1:10808")
	if err != nil {
		log.Fatal("❌ Failed to start listener:", err)
	}
	defer listener.Close()

	log.Println("✓ Proxy listening on 127.0.0.1:10808")
	log.Println()
	log.Println("Configuration:")
	log.Println("  - Configure an HTTP CONNECT or SOCKS5 client: 127.0.0.1:10808")
	log.Println("  - Ensure mycert.crt is installed as trusted root certificate")
	if verbose {
		log.Println("  - Verbose logging is ON: every visited host will be printed")
	}
	log.Println()
	log.Println("Active fronting profiles:")
	log.Println("  • Google:  www.google.com")
	log.Println("  • Fastly:  github.githubassets.com")
	log.Println("  • Meta:    www.microsoft.com")
	log.Println("  • DNS:     www.microsoft.com (fronted DoH to 1.1.1.1)")
	log.Println()
	log.Println("Ready to accept connections...")
	log.Println("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")

	// Accept and handle connections
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("❌ Accept error: %v", err)
			continue
		}

		go proxy.serve(conn)
	}
}
