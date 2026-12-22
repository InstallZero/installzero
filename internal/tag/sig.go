package tag

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/binary"
	"errors"
	"io"
	"math/big"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

// A signed Windows executable keeps its project in an extra certificate in
// its Authenticode signature: the signature's hash leaves out the certificate
// table, so the project slot cannot change after signing but this can.
// Windows ignores certificates the signer does not chain to.

// tagName is that certificate's common name.
const tagName = "InstallZero project tag"

// peCerts locates a PE file's certificate table: the file offset of its
// data-directory entry, and the table's offset and size (0 when unsigned).
// ok is false for anything that is not a PE file.
func peCerts(r io.ReaderAt) (dir, off, n int64, ok bool) {
	var h [4]byte
	if _, err := r.ReadAt(h[:2], 0); err != nil || string(h[:2]) != "MZ" {
		return 0, 0, 0, false
	}
	if _, err := r.ReadAt(h[:], 0x3c); err != nil {
		return 0, 0, 0, false
	}
	pe := int64(binary.LittleEndian.Uint32(h[:]))
	var hdr [26]byte
	if _, err := r.ReadAt(hdr[:], pe); err != nil || string(hdr[:4]) != "PE\x00\x00" {
		return 0, 0, 0, false
	}
	opt := pe + 24
	switch binary.LittleEndian.Uint16(hdr[24:]) {
	case 0x10b:
		dir = opt + 96 + 4*8
	case 0x20b:
		dir = opt + 112 + 4*8
	default:
		return 0, 0, 0, false
	}
	var d [8]byte
	if _, err := r.ReadAt(d[:], dir); err != nil {
		return 0, 0, 0, false
	}
	return dir, int64(binary.LittleEndian.Uint32(d[:])), int64(binary.LittleEndian.Uint32(d[4:])), true
}

// signedTag is the project in a signed executable's signature, or "".
func signedTag(r io.ReaderAt) string {
	_, off, n, ok := peCerts(r)
	if !ok || n == 0 {
		return ""
	}
	table := make([]byte, n)
	if _, err := r.ReadAt(table, off); err != nil {
		return ""
	}
	_, certs, _, err := splitSignature(table)
	if err != nil {
		return ""
	}
	for _, c := range certs {
		if p, ok := tagIn(c); ok {
			return p
		}
	}
	return ""
}

// ownSignedTag is signedTag of the running executable.
func ownSignedTag() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	defer f.Close()
	return signedTag(f)
}

// writeSigned replaces the project certificate in a signed executable's
// signature (none for "") and returns the new file.
func writeSigned(data []byte, dir, off, n int64, project string) ([]byte, error) {
	if off+n != int64(len(data)) {
		return nil, errors.New("the signature is not at the end of the file")
	}
	pre, certs, post, err := splitSignature(data[off:])
	if err != nil {
		return nil, err
	}
	var kept []byte
	for _, c := range certs {
		if _, ok := tagIn(c); !ok {
			kept = append(kept, c...)
		}
	}
	if project != "" {
		c, err := tagCert(project)
		if err != nil {
			return nil, err
		}
		kept = append(kept, c...)
	}
	signed := append(append(append([]byte(nil), pre...), der(0xa0, kept)...), post...)
	signedData := der(0x30, signed)
	content, _, _ := next(data[off+8:])
	oid, _, _ := next(content.body)
	pkcs7 := der(0x30, append(append([]byte(nil), oid.all...), der(0xa0, signedData)...))

	size := 8 + len(pkcs7)
	size += -size & 7
	table := make([]byte, size)
	binary.LittleEndian.PutUint32(table, uint32(size))
	copy(table[4:8], data[off+4:off+8])
	copy(table[8:], pkcs7)

	out := append(append([]byte(nil), data[:off]...), table...)
	binary.LittleEndian.PutUint32(out[dir+4:], uint32(size))
	return out, nil
}

// splitSignature parses the first WIN_CERTIFICATE's PKCS#7 SignedData into
// the elements before its certificates, the certificates, and those after.
func splitSignature(table []byte) (pre []byte, certs [][]byte, post []byte, err error) {
	bad := errors.New("unrecognised Authenticode signature")
	if len(table) < 8 || binary.LittleEndian.Uint16(table[6:]) != 2 {
		return nil, nil, nil, bad
	}
	n := int(binary.LittleEndian.Uint32(table))
	if n < 8 || n > len(table) {
		return nil, nil, nil, bad
	}
	content, _, err := next(table[8:n])
	if err != nil || content.tag != 0x30 {
		return nil, nil, nil, bad
	}
	_, rest, err := next(content.body)
	if err != nil {
		return nil, nil, nil, bad
	}
	wrap, _, err := next(rest)
	if err != nil || wrap.tag != 0xa0 {
		return nil, nil, nil, bad
	}
	sd, _, err := next(wrap.body)
	if err != nil || sd.tag != 0x30 {
		return nil, nil, nil, bad
	}
	found := false
	for b := sd.body; len(b) > 0; {
		e, r, err := next(b)
		if err != nil {
			return nil, nil, nil, bad
		}
		b = r
		switch {
		case e.tag == 0xa0 && !found:
			found = true
			for c := e.body; len(c) > 0; {
				ce, cr, err := next(c)
				if err != nil {
					return nil, nil, nil, bad
				}
				certs, c = append(certs, ce.all), cr
			}
		case found:
			post = append(post, e.all...)
		default:
			pre = append(pre, e.all...)
		}
	}
	if !found {
		return nil, nil, nil, bad
	}
	return pre, certs, post, nil
}

// tagIn is the project in a certificate made by tagCert.
func tagIn(c []byte) (string, bool) {
	if !bytes.Contains(c, []byte(tagName)) {
		return "", false
	}
	cert, err := x509.ParseCertificate(c)
	if err != nil || cert.Subject.CommonName != tagName {
		return "", false
	}
	var p strings.Builder
	for _, a := range cert.Subject.Names {
		if s, ok := a.Value.(string); ok && a.Type.Equal(ouOID) {
			p.WriteString(s)
		}
	}
	return p.String(), true
}

var ouOID = asn1.ObjectIdentifier{2, 5, 4, 11}

// tagCert is a throwaway self-signed certificate named tagName carrying
// project in organizational units of at most 64 bytes, the X.520 limit.
func tagCert(project string) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	name := pkix.Name{CommonName: tagName}
	for p := project; p != ""; {
		n := min(len(p), 64)
		for n < len(p) && !utf8.RuneStart(p[n]) {
			n--
		}
		// One RDN each: values in one RDN are a SET, which DER reorders.
		name.ExtraNames = append(name.ExtraNames, pkix.AttributeTypeAndValue{Type: ouOID, Value: p[:n]})
		p = p[n:]
	}
	t := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      name,
		Issuer:       name,
		NotBefore:    time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		NotAfter:     time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
	}
	return x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
}

type element struct {
	tag       byte
	body, all []byte
}

// next reads one DER element with a single-byte tag and a definite length.
func next(b []byte) (element, []byte, error) {
	bad := errors.New("bad DER")
	if len(b) < 2 {
		return element{}, nil, bad
	}
	n, h := int(b[1]), 2
	if n&0x80 != 0 {
		k := n & 0x7f
		if k == 0 || k > 4 || len(b) < 2+k {
			return element{}, nil, bad
		}
		n = 0
		for _, x := range b[2 : 2+k] {
			n = n<<8 | int(x)
		}
		h += k
	}
	if n < 0 || h+n > len(b) {
		return element{}, nil, bad
	}
	return element{b[0], b[h : h+n], b[:h+n]}, b[h+n:], nil
}

// der encodes one element.
func der(tag byte, body []byte) []byte {
	n := len(body)
	var h []byte
	switch {
	case n < 0x80:
		h = []byte{tag, byte(n)}
	case n < 0x100:
		h = []byte{tag, 0x81, byte(n)}
	case n < 0x10000:
		h = []byte{tag, 0x82, byte(n >> 8), byte(n)}
	default:
		h = []byte{tag, 0x83, byte(n >> 16), byte(n >> 8), byte(n)}
	}
	return append(h, body...)
}
