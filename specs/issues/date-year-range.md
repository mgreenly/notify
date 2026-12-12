# The Date round trip cannot hold outside years 0 to 9999

## Filing context

Filed by the `build-spec` run building the internal packages (D2 to D6) on 2026-12-11, from the implementer's report for `internal/message` and a fresh validator's confirmation. Low severity: in practice `h.Date` is always the clock's now (R-W94R-YYXD).

## Requirements

- R-UE2A-XL56 (D5): "`net/mail.ParseDate` of the `Date` field MUST give the same instant as `h.Date` truncated to the second", with no limit on `h.Date`.

## Friction

`net/mail.ParseDate` accepts only four-digit years and zone offsets up to ±2359, so no `Date` field can express an instant more than about a day outside years 0 to 9999.

## Why it is unresolvable in-role

The requirement is unsatisfiable for those instants, and the build run cannot narrow it. The implementation meets it for every instant `ParseDate` can express (writing UTC when the zone offset is not whole minutes or is 24 hours or more); no test uses an out-of-range year.

## Evidence

Measured with go1.26.5: years 0, 50, 999 and 9999 round-trip. `ParseDate` of `Sat, 01 Jan 10000 00:00:00 +0000` and of a year -1 date both return `mail: header could not be parsed`, in every layout tried; offsets `-4800` and `-9959` also fail.

## Suggested resolution

Replace R-UE2A-XL56 with a newly minted requirement limited to "when `h.Date` in UTC falls in years 0 to 9999".
