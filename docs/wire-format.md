# bingen Wire Format

This document specifies the binary format that bingen-generated codecs read and
write. It is the contract every language backend (Go, Java, …) must reproduce
**byte-for-byte** — a payload written by one implementation must decode in any
other.

The format is defined by the core codec walk (`internal/generator/core/walk.go`)
and realized by each backend; the primitive byte layout comes from
`pkg/util/buffer.go` (Go) and `ReadBuffer`/`WriteBuffer` (Java).

---

## 1. Conventions

- **Endianness:** little-endian for every multi-byte primitive. (The one
  exception is the `time.Time` payload — see [§8](#8-external-reference-types).)
- **No alignment / padding:** fields are written back-to-back; the format is a
  byte stream, not a struct layout.
- **No self-description:** the reader must know the schema. The stream carries a
  version byte and presence flags, but not field names or type tags (except the
  fully-qualified type string for polymorphic interfaces — see [§7](#7-interfaces)).
- **Notation:** `u8`, `u16`, `u32`, `u64`, `i8`…`i64`, `f32`, `f64` denote
  fixed-width little-endian values. `int`/`uint` denote the language `int` type,
  which is **4 bytes on the wire** (see below).

### 1.1 Primitive encodings

| IR type | Wire bytes | Notes |
|---|---|---|
| `bool` | 1 | `0x00` false, `0x01` true |
| `int` | **4** | written as `u32(int32(v))` — Go `int` is narrowed to 32 bits on the wire |
| `uint` | **4** | written as `u32` |
| `int8` / `uint8` | 1 | |
| `int16` / `uint16` | 2 | |
| `int32` / `uint32` | 4 | |
| `int64` / `uint64` | 8 | |
| `float32` | 4 | IEEE-754 (`math.Float32bits`) |
| `float64` | 8 | IEEE-754 (`math.Float64bits`) |
| `string` | 2 + N | `u16` byte length, then N bytes of UTF-8 (see [§5](#5-strings)) |

> **The `int` width is the most common cross-language trap.** Despite Go's `int`
> being 64-bit in memory, bingen writes it as a 4-byte `u32`. A Java backend maps
> `int`→`readInt`/`writeInt` (4 bytes) and `int64`→`readInt64`/`writeInt64`
> (8 bytes). Values outside the `int32` range do not survive a round trip.

---

## 2. Top-level struct

A struct encodes as:

```
version : u8          # the struct's schema version (max supported by this codec)
field_0 ...           # each field in declared order, via §3
field_1 ...
...
```

There is no field count and no length prefix on the struct as a whole — the
reader consumes exactly the fields the schema defines, in order.

```mermaid
flowchart LR
  V["version<br/>u8"] --> F["flag<br/>u8"]
  F --> P["*value<br/>(only if flag=1)"]
  P --> N["next field<br/>raw, no prefix if non-nilable"]
```

Each field follows [§3](#3-field-encoding-the-nil-flag-rule): a nilable field is
preceded by its `flag` byte and only carries a value when `flag == 1`; a
non-nilable field is written raw with no prefix.

On decode the reader compares the payload's `version` byte against the codec's
compiled `DefaultCodecVersion`:

- `payload.version > codec.version` → **error** (payload is newer than this
  reader understands).
- otherwise each field is gated on its own version — see [§9](#9-field-versioning).

---

## 3. Field encoding (the nil-flag rule)

Each field is written by the core `encodeType` step, which branches on whether
the type is **nilable**. A type is nilable iff it is a pointer, map, slice, or
interface (with one exception for interfaces — see [§7](#7-interfaces)).

**Non-nilable** type (`bool`, numbers, `string`, non-pointer struct/alias):
the raw value is written directly, with no prefix.

**Nilable** type: a one-byte presence flag precedes the value.

```
present : u8          # 0x00 = nil/absent, 0x01 = present
<raw value>           # written only when present == 1
```

So a `*int` field is `[u8 flag][u32 value?]`, a `[]T` field is
`[u8 flag][slice body?]`, and so on. **The flag is emitted for every nilable
field, always** — including nilable elements nested inside slices/maps, and
including aliases of nilable types (see [§10](#10-aliases)).

---

## 4. Composite types

### 4.1 Slices

```
present : u8          # nil-flag (slices are nilable)
len     : int (u32)   # element count
elem_0  ...           # each element via §3 (a nilable element carries its own flag)
elem_1  ...
```

### 4.2 Maps

```
present : u8          # nil-flag (maps are nilable)
len     : int (u32)   # entry count
key_0, value_0 ...    # for each entry: key via §3, then value via §3
key_1, value_1 ...
```

Key precedes value for each entry. Map iteration order is **not** part of the
format — decoders reconstruct a map, so ordering carries no meaning. (Go's map
iteration is randomized; the string table normalizes this for string payloads,
see [§6](#6-string-table).)

### 4.3 Nested generated structs

A field whose type is another bingen-generated struct:

```
compat  : int (u32)   # always 0 — reserved, unused
version : u8          # the nested struct's own version byte
field_0 ...           # the nested struct's fields, via §3
...
```

The leading `int(0)` is a forward-compatibility placeholder (currently always
written as `0` and ignored on read). It is followed by a complete nested struct
encoding as in [§2](#2-top-level-struct).

If the struct field is a pointer (`*T`), it is also subject to the [§3](#3-field-encoding-the-nil-flag-rule)
nil-flag before any of the above.

---

## 5. Strings

A raw string is:

```
len   : u16           # byte length of the UTF-8 encoding (NOT rune count)
bytes : N × u8        # UTF-8 bytes
```

Length is a `u16`, so **strings are capped at 65535 bytes**; the Go writer
truncates longer strings to that limit.

When a **string table** is active (see [§6](#6-string-table)), string *values*
are not written inline — instead an `int` (u32) table index is written in their
place. Whether a given payload uses the table is decided at the whole-payload
level and detected on read by the `BGST` prefix.

---

## 6. String table

Streamable/large payloads may deduplicate strings into a table written **once at
the front of the payload**, with the body referencing strings by index.

Layout:

```
"BGST"  : 4 × u8      # ASCII tag, marks a string-table payload
count   : int (u32)   # number of table entries
entry_0 : string      # each via §5 (u16 length + UTF-8)
entry_1 : string
...
<payload>             # the struct body (§2), with every string replaced by
                      # an int(u32) index into the table above
```

```mermaid
flowchart LR
  A["'BGST'<br/>4 bytes"] --> B["count<br/>int(u32)"]
  B --> C["entries<br/>count × string"]
  C --> D["payload<br/>struct §2, strings as int indices"]
```

Decoding peeks the first 4 bytes: if they equal `BGST`, the table is loaded
first and subsequent string fields read an `int` index (resolved via
`table.At(index)`); otherwise strings are read inline per [§5](#5-strings). The
index space is internal — because decode is index-based, the writer's ordering
strategy (insertion order, prepass frequency order) is not observable and not
part of the contract.

---

## 7. Interfaces

Interface (polymorphic) fields carry the concrete type identity so the decoder
can construct the right implementation:

```
present  : u8         # nil-flag (interfaces are nilable)
typename : string     # fully-qualified concrete type, via §5
compat   : int (u32)  # always 0 — reserved, unused
version  : u8         # the concrete struct's version byte
field_0  ...          # the concrete struct's fields, via §3
...
```

```mermaid
flowchart LR
  A["flag<br/>u8"] --> B["typename<br/>u16 len + UTF-8"]
  B --> C["compat<br/>int(u32)=0"]
  C --> D["version<br/>u8"]
  D --> E["concrete struct<br/>fields §3"]
```

`typename` is `typeToString(v)`: an optional leading `*` (for pointer receivers)
followed by `<pkgImportPath>.<TypeName>`, e.g.
`*github.com/opencost/foo.Bar`.

> **The nil-flag depends on declaration order.** The flag is only written if the
> interface is declared before the struct that uses it: earlier in the same file,
> or in a file whose name sorts earlier. Otherwise, the generator does not yet
> know that the type is an interface when it reads the struct, and treats it as
> non-nilable. `present` is then omitted, the value starts at `typename`, and
> encoding a `nil` value fails. The same applies to the elements of a slice or map
> of the interface.
>
> Every codec generated from the same source agrees on this, in any language.
> However, moving a declaration or renaming a file can add or remove the flag,
> which makes existing payloads unreadable. This is kept as is because changing it
> would do the same to existing payloads.

On decode the Go runtime's `resolveType` strips a leading `*`, takes the segment
after the last `/`, and splits on `.` — keying its `typeMap` by the **bare type
name** (`Bar`). A non-Go backend maps that same fully-qualified string to its
own implementation via an explicit registry (`TypeRegistry` in Java); no
reflection is used off the Go side.

---

## 8. External reference types

A field whose type is **not** bingen-generated but implements binary
marshalling (Go's `encoding.BinaryMarshaler`/`Unmarshaler`) is embedded as an
opaque length-prefixed blob:

```
present : u8          # nil-flag if the field is a pointer/nilable
len     : int (u32)   # byte length of the marshalled payload
bytes   : N × u8      # the type's own MarshalBinary() output, verbatim
```

The core does not interpret the bytes; it delegates to the type. Backends that
cannot call the Go type must reproduce that type's own binary format in a
runtime class.

### `time.Time`

The canonical external type. Its blob is Go stdlib `time.Time.MarshalBinary`
output — which is **big-endian**, unlike the rest of the format:

```
version    : u8       # 1, or 2 when sub-minute offset seconds are present
seconds    : i64 BE   # seconds since year 1 (unix seconds + 62135596800)
nanos      : i32 BE
offsetMin  : i16 BE   # zone offset in minutes; -1 is the UTC sentinel
offsetSec  : i8        # only present when version == 2 (offset not whole minutes)
```

Total is 15 bytes (version 1) or 16 bytes (version 2), wrapped by the outer
`int` length prefix above. The Java backend maps `time.Time` ↔ `OffsetDateTime`
via the generated `GoTime` runtime class. One edge case does not re-encode
byte-for-byte: a genuine fixed `+00:00` zone that is not `UTC` (Go writes UTC as
the `-1` sentinel), though its instant is still exact.

---

## 9. Field versioning

Each field may carry a schema version (`@bingen:field ... version=N`). The
struct's version byte ([§2](#2-top-level-struct)) states which schema produced
the payload. On decode:

```
if fieldVersion <= payload.version:
    read the field normally (§3)
else:
    assign the field's default without reading any bytes
```

This lets a newer reader consume an older payload: fields added after the
payload's version simply aren't present in the bytes and are filled with
defaults. Defaults are:

- **nilable** types → `nil`/`null`;
- **numeric** primitives → `0` (or the annotated `default=` value), cast to the
  field type;
- **bool** → `false` (or annotated default);
- **string** → `""` (or annotated default);
- **struct/interface/reference** → zero value / `null`.

A field with version `0` (unversioned) is always read.

> **Only the reader branches on version.** The writer always emits every field
> for the version it was compiled at; version gating exists so newer code can
> read older bytes, not the reverse (an older reader rejects a newer
> `payload.version` outright — [§2](#2-top-level-struct)).

---

## 10. Aliases

A type alias (`type Miles int`, `type Names []string`) encodes **exactly as its
underlying type** — the alias is transparent on the wire. Critically, if the
alias resolves to a **nilable** underlying type, it still carries the
[§3](#3-field-encoding-the-nil-flag-rule) nil-flag: the core re-enters the
nilable check for the underlying type rather than writing it raw, so encode and
decode stay symmetric. (This symmetry was a real bug once — an alias-of-slice
that skipped its flag on decode desynchronized the whole stream.)

---

## 11. Streaming

Streaming is a different *traversal*, not a different format: the streaming and
batch codecs read and write the **same bytes**, and any reader can decode the
output of any writer.

### 11.1 Reading

Instead of materializing the whole struct, the reader yields one event per field
(and per element of a top-level slice/map field, flattened one level deep),
carrying the field info and the decoded leaf value.

Because the wire layout is identical, a streaming reader and a batch reader
fed the same payload observe the same values in the same order; the
cross-language streaming parity tests assert exactly this between the Go and
Java streamers.

### 11.2 Writing

A streaming writer encodes each field from a source rather than from an instance
of the struct. Elements of a top-level slice/map field are requested and encoded
one at a time. Two parts of the format come before the data they describe, so
the writer must be given them up front:

- **Element counts** ([§4](#4-composite-types)) precede the elements. The source
  declares the count, and the writer fails if the number of elements differs,
  since the payload would not be decodable.
- **The string table** ([§6](#6-string-table)) precedes the entire payload. It
  must already contain every string that will be encoded, and the writer fails
  on a string that it does not contain, since there is no index to write for it.

The writer emits fields in declared order and always writes the current version,
as the batch writer does. A payload is only valid once the writer finishes
without an error.

The cross-language tests assert that the Go and Java streaming writers produce
identical bytes for the same elements in the same order, including the order of
the string table.

---

## Appendix: worked example

Given:

```go
//@bingen:generate Person version=2
type Person struct {
    Name string
    Age  int      //@bingen:field version=2
    Pet  *string
}
```

`Person{Name: "Ada", Age: 36, Pet: nil}` encoded at **version 2**, without a
string table:

```
02                      # struct version = 2
03 00 41 64 61          # Name: u16 len=3, "Ada"
24 00 00 00             # Age:  int(u32) = 36   (present because 2 <= 2)
00                      # Pet:  nil-flag = 0 (absent); no value follows
```

Now consider a **version-1** payload (produced before `Age` existed):

```
01                      # struct version = 1
03 00 41 64 61          # Name: u16 len=3, "Ada"
00                      # Pet:  nil-flag = 0 (absent)
```

A version-2 codec decodes this by reading `Name`, then — because `Age`'s field
version (2) is greater than the payload version (1) — *skipping* the `Age` bytes
and substituting the default (`0`), then reading `Pet`. The forward direction is
rejected instead: a version-1 codec handed the version-2 payload errors on the
leading `02` byte, since `2 > 1` ([§2](#2-top-level-struct)). This is why a
reader must know both the schema and the version discipline; the bytes alone are
not self-describing.
