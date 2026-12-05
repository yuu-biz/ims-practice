"""Prints the licence fields (name IDs 0, 13, 14) of every face in a
TrueType collection, so the licence of a bundled font can be checked
from the file itself. Usage: python tools/font_license.py <file.ttc>"""
import struct
import sys


def names(data, offset):
    num_tables = struct.unpack('>H', data[offset + 4:offset + 6])[0]
    for i in range(num_tables):
        rec = offset + 12 + i * 16
        tag = data[rec:rec + 4]
        if tag == b'name':
            return struct.unpack('>I', data[rec + 8:rec + 12])[0]
    return None


def read_name_table(data, base):
    _, count, string_offset = struct.unpack('>HHH', data[base:base + 6])
    out = {}
    for i in range(count):
        pid, eid, lid, nid, length, off = struct.unpack('>HHHHHH', data[base + 6 + i * 12: base + 18 + i * 12])
        if nid not in (0, 1, 4, 13, 14) or pid != 3 or lid != 0x409:
            continue
        raw = data[base + string_offset + off: base + string_offset + off + length]
        out[nid] = raw.decode('utf-16-be', errors='replace')
    return out


data = open(sys.argv[1], 'rb').read()
if data[:4] == b'ttcf':
    n = struct.unpack('>I', data[8:12])[0]
    offsets = [struct.unpack('>I', data[12 + 4 * i:16 + 4 * i])[0] for i in range(n)]
else:
    offsets = [0]
for off in offsets:
    t = names(data, off)
    fields = read_name_table(data, t)
    print(fields.get(4), '|', fields.get(13, '')[:160], '|', fields.get(14, ''))
