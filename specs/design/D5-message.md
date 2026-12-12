# D5-message

The message is built as a stream. `internal/body` decides whether stdin holds a body at all; `internal/message` writes an RFC 5322 message around it. Neither holds the body whole: memory stays fixed however long the body is.

Emptiness is decided by looking ahead, not by reading everything. `body.Check` reads only until it sees a character that is not whitespace, and replays what it read in front of the rest. A body that ends while still all whitespace is empty, and `send` stops before it runs a credential command. If the look-ahead passes `PeekBytes` bytes of whitespace first, the decision moves to the end of the stream: the reader `Check` returns fails with `ErrEmpty` instead of ending, which aborts the upload so Gmail never receives a complete request. Only a body that starts with that much whitespace reaches the network before being found empty.

The message is plain text in UTF-8 with seven headers and nothing else: `From` (with an RFC 2047 encoded display name when one is configured and needs it), `To`, `Subject` (encoded when it is not plain ASCII or would not survive as is), `Date` from the injected clock (designed for the years 0 through 9999 only, all `net/mail` can parse; the date is always the clock's now), `MIME-Version`, `Content-Type: text/plain; charset=UTF-8` and `Content-Transfer-Encoding: base64`. Base64 in 76-character lines keeps any body valid, however long its lines and whatever bytes it holds, and decoding it gives back exactly what was read. No `Message-ID` is set; Gmail assigns one.

## REQUIREMENTS

- R-TUJW-T9A2: The package `internal/body` MUST export `const PeekBytes = 65536`, `var ErrEmpty *diag.Error`, whose `Summary` is `the message body on stdin is empty` and whose `Detail` is empty, and `func Check(r io.Reader) (io.Reader, error)`.
- R-TVRT-710R: In `body`, whitespace MUST mean a rune for which `unicode.IsSpace` is true, read as UTF-8; a byte that does not begin a valid UTF-8 encoding MUST count as not whitespace, and a rune's bytes MUST count together however the reads from `r` split them, so a multi-byte whitespace rune such as U+00A0 or U+3000 split across two reads is whitespace.
- R-TWZP-KSRG: `Check` MUST stop reading from `r` and return once it has read a rune that is not whitespace, once `r` reports `io.EOF`, or once it has read more than `PeekBytes` bytes, whichever comes first.
- R-TY7L-YKI5: When `r` reaches `io.EOF` within `Check` and every byte read was whitespace, zero bytes included, `Check` MUST return a nil reader and `ErrEmpty`.
- R-TZFI-CC8U: When `Check` returns a reader, that reader MUST yield exactly the bytes of `r` in order, those `Check` read included, and then `io.EOF`, except as the next requirement states.
- R-U0NE-Q3ZJ: When `Check` returned after reading more than `PeekBytes` bytes, all whitespace, and `r` holds nothing but whitespace, the reader `Check` returned MUST return `ErrEmpty` instead of `io.EOF` once `r` is exhausted.
- R-U1VB-3VQ8: When reading `r` fails with an error other than `io.EOF`, `Check` or the reader it returned MUST return an error that wraps it (`errors.Is`).
- R-U4B3-VF7M: Reading a 64 MiB input to its end through `Check` and the reader it returns MUST allocate less than 1 MiB in total, whether the input starts with a non-whitespace rune or with more than `PeekBytes` bytes of whitespace.
- R-U5J0-96YB: The package `internal/message` MUST export `type Header struct { From string; FromName string; To string; Subject string; Date time.Time }`, `const LineLength = 76` and `func Write(w io.Writer, h Header, body io.Reader) error`.
- R-U6QW-MYP0: `Write` MUST write to `w` a message that `net/mail.ReadMessage` parses, every line of it ending `\r\n`, with no `\r` or `\n` anywhere else, and, when `h.From` and `h.To` are at most 254 bytes each, no line longer than 998 bytes before its `\r\n`.
- R-U7YT-0QFP: The message `Write` writes MUST have exactly the header fields `From`, `To`, `Subject`, `Date`, `MIME-Version`, `Content-Type` and `Content-Transfer-Encoding`, each once, with only ASCII bytes in the header section.
- R-U96P-EI6E: The `MIME-Version` field MUST be `1.0`, the `Content-Type` field MUST be `text/plain; charset=UTF-8`, and the `Content-Transfer-Encoding` field MUST be `base64`.
- R-W24P-S58H: When `h.From` is a bare address of only ASCII bytes and at most 254 bytes, `net/mail.ParseAddress` of the `From` field MUST give the address `h.From` and the name `h.FromName`, an empty name when `h.FromName` is empty.
- R-W3CM-5WZ6: When `h.To` is a bare address of only ASCII bytes and at most 254 bytes, `net/mail.ParseAddress` of the `To` field MUST give the address `h.To` and an empty name.
- R-UCUE-JTEH: The `Subject` field as `net/mail.ReadMessage` returns it, decoded with `mime.WordDecoder.DecodeHeader`, MUST equal `h.Subject` exactly for every subject that contains no `\r` or `\n`, non-ASCII text, leading or trailing spaces, runs of spaces and text that looks like an encoded word included.
- R-W4KI-JOPV: When `h.Date` in UTC falls in the years 0 through 9999, `net/mail.ParseDate` of the `Date` field MUST give the same instant as `h.Date` truncated to the second.
- R-UFA7-BCVV: The message body MUST be the base64 (standard alphabet, padded) encoding of exactly the bytes `body` yields until `io.EOF`, in lines of `LineLength` characters each but the last, which holds the rest and is not empty; an empty `body` gives an empty message body.
- R-UGI3-P4MK: When reading `body` fails, `Write` MUST stop and return an error that wraps the read error (`errors.Is`).
- R-UHQ0-2WD9: Writing a message whose body is 64 MiB MUST allocate less than 1 MiB in total within `Write`.
