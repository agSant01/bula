package crypto

import (
	"fmt"
	"strings"
)

// FormatConnection is the CLI view of a TLS hop. Sections keep key exchange
// apart from the certificate.
func FormatConnection(c Connection) string {
	var b strings.Builder
	writeSection(&b, "Connection")
	writeField(&b, "Profile", c.Profile)
	writeField(&b, "TLS", c.Version)
	writeField(&b, "Cipher", c.Cipher)

	writeSection(&b, "Key exchange")
	writeField(&b, "Negotiated", c.KEX)
	if len(c.PreferredKEX) > 0 {
		writeField(&b, "Server preferred", strings.Join(c.PreferredKEX, ", "))
	}
	if c.KEX != "" {
		writeField(&b, "Took preferred", yesNo(c.PreferredTaken))
		writeField(&b, "PQC Secure", yesNo(c.KEXPQC || c.PQC))
		writeField(&b, "CNSA 2.0", yesNo(c.KEXCNSA))
	}

	if c.CertAlgo != "" || c.CertCN != "" || c.CertFingerprint != "" {
		writeSection(&b, "Certificate")
		writeField(&b, "Algorithm", c.CertAlgo)
		writeField(&b, "Name", c.CertCN)
		writeField(&b, "Fingerprint", c.CertFingerprint)
		if c.CertAlgo != "" {
			writeField(&b, "PQ signature", yesNo(c.CertPQC))
			writeField(&b, "CNSA 2.0", yesNo(c.CertCNSA))
		}
	}

	writeSection(&b, "This hop")
	writeField(&b, "CNSA 2.0", yesNo(c.CNSA))
	if c.Terminating {
		via := c.TerminatingVia
		if via == "" {
			via = "yes"
		}
		writeField(&b, "Terminating TLS", via)
	}
	if c.QUICInitialAES128 {
		writeField(&b, "QUIC Initial", "AES-128-GCM (RFC 9001, not CNSA 2.0)")
	}
	writeField(&b, "Note", c.Note)
	return b.String()
}

func writeSection(b *strings.Builder, title string) {
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	fmt.Fprintf(b, "%s\n", title)
}

func writeField(b *strings.Builder, label, value string) {
	if value == "" {
		return
	}
	fmt.Fprintf(b, "  %-16s %s\n", label, value)
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}
