"""Wrap the original go-json v0.12.0 ARM64 assembly with native entry points."""

from pathlib import Path
import re
import sys


BYTE_ROW = re.compile(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){15}[0-9a-f]{2}) ")
PACKAGE = "github.com/goccy/go-json/internal"


def read_listing(path):
    sections = []
    relocations = []
    for line in path.read_text().splitlines():
        match = BYTE_ROW.match(line)
        if match:
            offset = int(match[1], 16)
            if offset == 0:
                sections.append(bytearray())
            if not sections or offset != len(sections[-1]):
                raise SystemExit(f"Unexpected assembly section offset in {path}")
            sections[-1].extend(bytes.fromhex(match[2]))
        elif line.lstrip().startswith("rel "):
            relocations.append(line.strip())
    return sections, relocations


def asm_bytes(data):
    return "\n".join(
        ".byte " + ", ".join(f"0x{value:02x}" for value in data[start:start + 16])
        for start in range(0, len(data), 16)
    )


work = Path(sys.argv[1])
decoder, decoder_relocations = read_listing(work / "decoder.asm.txt")
string, string_relocations = read_listing(work / "jsonstring.asm.txt")

# Both routines are leaves. The decoder has one relocation for its weights.
# Check the layout and ABI0 argument loads before using the machine code.
if (
    [len(section) for section in decoder] != [320, 16]
    or [len(section) for section in string] != [304]
    or decoder_relocations != ["rel 12+8 t=R_ADDRARM64 weights+0"]
    or string_relocations
    or decoder[0][12:20] != bytes.fromhex("02 00 00 90 42 00 00 91")
    or decoder[0][:8] != bytes.fromhex("e0 07 40 f9 e1 0b 40 f9")
    or string[0][:12] != bytes.fromhex("e0 07 40 f9 e1 0b 40 f9 e2 0f 40 f9")
    or string[0].count(bytes.fromhex("e8 13 00 f9 c0 03 5f d6")) != 2
):
    raise SystemExit("Unexpected go-json ARM64 assembly layout or relocation")

decode, weights = decoder
[scan_string] = string

# The ABI0 stack slots start at sp+8, with the string result at sp+32.
# The native ABI also requires preserving the low halves of v8-v15.
print(f"""\
.text
.p2align 2
.globl "_{PACKAGE}/decoder.scanBlockNEON"
"_{PACKAGE}/decoder.scanBlockNEON":
    sub sp, sp, #48
    str x30, [sp, #40]
    stp x0, x1, [sp, #8]
    bl Ldecoder_abi0
    ldr x30, [sp, #40]
    add sp, sp, #48
    ret
Ldecoder_abi0:
{asm_bytes(decode[:12])}
    adrp x2, Ldecoder_weights@PAGE
    add x2, x2, Ldecoder_weights@PAGEOFF
{asm_bytes(decode[20:])}

.p2align 2
.globl "_{PACKAGE}/jsonstring.scanStringNEON"
"_{PACKAGE}/jsonstring.scanStringNEON":
    sub sp, sp, #80
    str x30, [sp, #72]
    stp d8, d9, [sp, #40]
    stp d10, d15, [sp, #56]
    stp x0, x1, [sp, #8]
    str x2, [sp, #24]
    bl Lstring_abi0
    ldr x0, [sp, #32]
    ldp d10, d15, [sp, #56]
    ldp d8, d9, [sp, #40]
    ldr x30, [sp, #72]
    add sp, sp, #80
    ret
Lstring_abi0:
{asm_bytes(scan_string)}

.section __TEXT,__const
.p2align 4
Ldecoder_weights:
{asm_bytes(weights)}
""")
