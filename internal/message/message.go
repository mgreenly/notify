// Package message writes a plain-text RFC 5322 message around a body it
// streams as base64, so memory stays fixed however long the body is.
package message

import (
	"encoding/base64"
	"errors"
	"io"
	"strings"
	"time"
	"unicode/utf8"
)

// Header holds what the message's header fields are made from.
type Header struct {
	From     string
	FromName string
	To       string
	Subject  string
	Date     time.Time
}

// LineLength is the length of every base64 line of the body but the last.
const LineLength = 76

const (
	// maxLine is the longest a header line may be before its CRLF.
	maxLine = 998
	// wordBytes is the most input one encoded word carries: 45 bytes give 60
	// base64 characters, so a word is at most 72 characters long.
	wordBytes = 45
	wordStart = "=?UTF-8?B?"
	wordEnd   = "?="
	// lineBytes is the input one full body line encodes.
	lineBytes = LineLength / 4 * 3
	// batchLines is how many body lines are encoded per write.
	batchLines = 64
)

// Write writes to w a message with h's header fields and body, read until
// io.EOF, as its base64-encoded text.
func Write(w io.Writer, h Header, body io.Reader) error {
	if _, err := io.WriteString(w, header(h)); err != nil {
		return err
	}
	return writeBody(w, body)
}

func header(h Header) string {
	var b strings.Builder
	b.WriteString("From: ")
	from := addrText(h.From)
	switch {
	case h.FromName == "":
		b.WriteString(from)
	case plainName(h.FromName, from):
		b.WriteString(`"` + h.FromName + `" <` + from + ">")
	default:
		b.WriteString(encodeWords(h.FromName))
		b.WriteString("\r\n <" + from + ">")
	}
	b.WriteString("\r\nTo: ")
	b.WriteString(addrText(h.To))
	b.WriteString("\r\nSubject: ")
	if plainSubject(h.Subject) {
		b.WriteString(h.Subject)
	} else {
		b.WriteString(encodeWords(h.Subject))
	}
	b.WriteString("\r\nDate: ")
	b.WriteString(date(h.Date))
	b.WriteString("\r\nMIME-Version: 1.0")
	b.WriteString("\r\nContent-Type: text/plain; charset=UTF-8")
	b.WriteString("\r\nContent-Transfer-Encoding: base64")
	b.WriteString("\r\n\r\n")
	return b.String()
}

// addrText keeps the printable ASCII of an address, so the header holds no
// line break and nothing that is not ASCII.
func addrText(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return -1
		}
		return r
	}, s)
}

func printable(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < 0x20 || s[i] > 0x7e {
			return false
		}
	}
	return true
}

// plainName reports whether name survives as a quoted string on one line.
func plainName(name, from string) bool {
	return printable(name) && !strings.ContainsAny(name, `"\`) &&
		len(`From: "" <>`)+len(name)+len(from) <= maxLine
}

// plainSubject reports whether s survives as is: printable ASCII that the
// header reader would not trim and the decoder would not take for an
// encoded word, short enough for one line.
func plainSubject(s string) bool {
	return printable(s) && !strings.Contains(s, "=?") &&
		strings.TrimSpace(s) == s && len("Subject: ")+len(s) <= maxLine
}

// encodeWords encodes s as RFC 2047 B encoded words, each holding whole
// UTF-8 sequences, folded one per line.
func encodeWords(s string) string {
	if s == "" {
		return wordStart + wordEnd
	}
	var b strings.Builder
	for s != "" {
		n := 0
		for n < len(s) {
			_, size := utf8.DecodeRuneInString(s[n:])
			if n+size > wordBytes {
				break
			}
			n += size
		}
		if b.Len() > 0 {
			b.WriteString("\r\n ")
		}
		b.WriteString(wordStart)
		b.WriteString(base64.StdEncoding.EncodeToString([]byte(s[:n])))
		b.WriteString(wordEnd)
		s = s[n:]
	}
	return b.String()
}

// maxOffset bounds the zone offsets net/mail.ParseDate reads back.
const maxOffset = 24 * 3600

// date formats t to the second, in its own zone unless that zone's offset is
// not whole minutes or is a day or more, which the format cannot carry, or
// the year there is outside 0 through 9999, which net/mail cannot parse.
func date(t time.Time) string {
	_, off := t.Zone()
	if off%60 != 0 || off >= maxOffset || off <= -maxOffset || t.Year() < 0 || t.Year() > 9999 {
		t = t.UTC()
	}
	return t.Format(time.RFC1123Z)
}

// writeBody streams body as base64 in lines of LineLength characters through
// fixed buffers.
func writeBody(w io.Writer, body io.Reader) error {
	var in [lineBytes * batchLines]byte
	var out [(LineLength + 2) * batchLines]byte
	for {
		n, rerr := fill(body, in[:])
		if rerr != nil && !errors.Is(rerr, io.EOF) {
			return rerr
		}
		m := 0
		for i := 0; i < n; i += lineBytes {
			chunk := in[i:min(i+lineBytes, n)]
			base64.StdEncoding.Encode(out[m:], chunk)
			m += base64.StdEncoding.EncodedLen(len(chunk))
			out[m], out[m+1] = '\r', '\n'
			m += 2
		}
		if m > 0 {
			if _, err := w.Write(out[:m]); err != nil {
				return err
			}
		}
		if rerr != nil {
			return nil
		}
	}
}

// fill reads into p until it is full or a read reports an error, which it
// returns whatever it is, together with the bytes read.
func fill(r io.Reader, p []byte) (int, error) {
	n := 0
	for n < len(p) {
		k, err := r.Read(p[n:])
		n += k
		if err != nil {
			return n, err
		}
	}
	return n, nil
}
