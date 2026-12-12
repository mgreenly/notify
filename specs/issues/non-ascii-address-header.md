# A non-ASCII bare address cannot satisfy both D3 and D5

## Filing context

Filed by the `build-spec` run building the internal packages (D2 to D6) on 2026-12-11, from the implementer's report for `internal/message` and a fresh validator's confirmation.

## Requirements

- R-SWEQ-3OIM (D3): a bare address is "a string `net/mail.ParseAddress` accepts with an empty name whose parsed address equals the string, and which is at most 254 bytes long". Nothing in D3 excludes non-ASCII.
- R-UAEL-S9X3 (D5): "When `h.From` is a bare address of at most 254 bytes, `net/mail.ParseAddress` of the `From` field MUST give the address `h.From`". R-UBMI-61NS says the same for `To`.
- R-U7YT-0QFP (D5): the written message has "only ASCII bytes in the header section".
- R-W94R-YYXD (D7) passes the config's `from` and `to` into `message.Header` unchanged.

## Friction

The config accepts `josé@example.com`. For it, R-UAEL-S9X3 requires the `From` field to parse back to the non-ASCII address, and R-U7YT-0QFP forbids non-ASCII bytes in the header. An addr-spec cannot carry RFC 2047 encoded words, and `net/mail` does not decode them in an address, so no ASCII-only field parses back to a non-ASCII address.

## Why it is unresolvable in-role

The requirements are jointly unsatisfiable for input the design admits, and the build run cannot change the design. The current `message.Write` drops bytes outside 0x20 to 0x7E from `From` and `To`: it keeps R-U7YT-0QFP and breaks R-UAEL-S9X3 and R-UBMI-61NS for non-ASCII addresses only. No test uses a non-ASCII address.

## Evidence

Measured with go1.26.5, `net/mail.ParseAddress`:

```
"josé@example.com" -> name="" addr="josé@example.com" eq=true
"user@exämple.com" -> name="" addr="user@exämple.com" eq=true
"<=?UTF-8?Q?jos=C3=A9?=@example.com>" -> addr="=?UTF-8?Q?jos=C3=A9?=@example.com" eq=false
"\"=?UTF-8?Q?jos=C3=A9?=\"@example.com" -> addr="=?UTF-8?Q?jos=C3=A9?=@example.com" eq=false
```

## Suggested resolution

Recommended: add "and consists only of ASCII bytes" to D3's bare-address definition (replacing R-SWEQ-3OIM with a newly minted id). The addresses are the owner's own, and headers stay 7-bit. Alternative: relax R-U7YT-0QFP to allow raw UTF-8 in the `From` and `To` addresses (RFC 6532).
