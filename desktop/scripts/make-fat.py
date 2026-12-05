#!/usr/bin/env python3
"""Create a 32-bit fat (Universal2) Mach-O from thin Mach-O inputs."""
import struct, sys

FAT_MAGIC = 0xCAFEBABE
ALIGN = 1 << 14

def thin_info(path):
    b = open(path, 'rb').read()
    magic = b[:4]
    if magic == b'\xcf\xfa\xed\xfe':
        endian = '<'
    elif magic == b'\xfe\xed\xfa\xcf':
        endian = '>'
    else:
        raise SystemExit(f'{path}: not a thin 64-bit Mach-O (magic {magic.hex()})')
    cputype, cpusubtype = struct.unpack(endian + 'ii', b[4:12])
    if (cputype & 0x00ffffff) == 0x0c:
        cpusubtype = 0
    elif (cputype & 0x00ffffff) == 0x07:
        cpusubtype = 3
    else:
        cpusubtype &= 0x00ffffff
    return cputype, cpusubtype, b

def make_fat(out, inputs):
    items = [thin_info(p) for p in inputs]
    items.sort(key=lambda x: (x[0] & 0x00ffffff) != 0x07)  # x86_64 first, conventional
    header_len = 8 + 20 * len(items)
    offset = (header_len + ALIGN - 1) // ALIGN * ALIGN
    chunks = []
    arches = []
    for cputype, cpusubtype, data in items:
        size = len(data)
        pad = (ALIGN - (size % ALIGN)) % ALIGN
        arches.append((cputype, cpusubtype, offset, size, 14))
        chunks.append(data + b'\x00' * pad)
        offset += size + pad
    with open(out, 'wb') as f:
        f.write(struct.pack('>II', FAT_MAGIC, len(items)))
        for a in arches:
            f.write(struct.pack('>iiIII', *a))
        f.write(b'\x00' * (offset - header_len - sum(len(c) for c in chunks)))
        for c in chunks:
            f.write(c)
    print(f'{out}: {len(items)} slices, {offset} bytes')

if __name__ == '__main__':
    if len(sys.argv) < 4:
        raise SystemExit('usage: make-fat.py output input1 input2 [...]')
    make_fat(sys.argv[1], sys.argv[2:])
