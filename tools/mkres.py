"""Build the Ardent Opti icon and a Windows resource .syso (icon + manifest) for the Go linker.

Usage: python3 mkres.py <out.ico> <app.syso> <setup.syso>
"""
import io
import struct
import sys

from PIL import Image, ImageDraw

SIZES = [16, 24, 32, 48, 64, 128, 256]


def make_icon(path):
    S = 1024
    im = Image.new("RGBA", (S, S), (0, 0, 0, 0))
    d = ImageDraw.Draw(im)
    d.rounded_rectangle([40, 40, S - 40, S - 40], radius=210, fill=(0, 0, 0, 255), outline=(60, 60, 60, 255), width=10)
    # geometric "A": outer triangle minus counter, plus a speed bar
    d.polygon([(512, 190), (830, 800), (690, 800), (512, 440), (334, 800), (194, 800)], fill=(255, 255, 255, 255))
    d.rectangle([380, 600, 644, 680], fill=(255, 255, 255, 255))
    d.rectangle([700, 600, 860, 640], fill=(255, 255, 255, 255))
    imgs = [im.resize((s, s), Image.LANCZOS) for s in SIZES]
    imgs[-1].save(path, format="ICO", sizes=[(s, s) for s in SIZES])
    return imgs


def png(img):
    b = io.BytesIO()
    img.save(b, format="PNG")
    return b.getvalue()


MANIFEST = """<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="Ardent.{name}" version="1.0.0.0" processorArchitecture="amd64"/>
  <dependency><dependentAssembly>
    <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
  </dependentAssembly></dependency>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3"><security><requestedPrivileges>
    <requestedExecutionLevel level="{level}" uiAccess="false"/>
  </requestedPrivileges></security></trustInfo>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application>
    <supportedOS Id="{{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}}"/>
  </application></compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
    <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
    <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2</dpiAwareness>
  </windowsSettings></application>
</assembly>
"""


def _block(key, value=b"", wtype=0, children=(), value_len=None):
    k = key.encode("utf-16le") + b"\0\0"
    body = k + b"\0" * ((4 - (6 + len(k)) % 4) % 4) + value
    kids = b""
    for c in children:
        kids += c + b"\0" * ((4 - len(c) % 4) % 4)
    if kids:
        body += b"\0" * ((4 - (6 + len(body)) % 4) % 4) + kids
    vl = len(value) if value_len is None else value_len
    return struct.pack("<HHH", 6 + len(body), vl, wtype) + body


def version_info(version, description, filename):
    nums = [int(x) for x in (version.split(".") + ["0"] * 4)[:4]]
    ms, ls = nums[0] << 16 | nums[1], nums[2] << 16 | nums[3]
    fixed = struct.pack("<13I", 0xFEEF04BD, 0x00010000, ms, ls, ms, ls, 0x3F, 0, 0x40004, 1, 0, 0, 0)
    strings = {
        "CompanyName": "Ardent", "FileDescription": description, "FileVersion": version,
        "InternalName": filename.rsplit(".", 1)[0], "LegalCopyright": "© 2026 Ardent", "OriginalFilename": filename,
        "ProductName": "Ardent Opti", "ProductVersion": version,
    }
    entries = [_block(k, v.encode("utf-16le") + b"\0\0", 1, value_len=len(v) + 1) for k, v in strings.items()]
    table = _block("040C04B0", children=entries)
    sfi = _block("StringFileInfo", children=[table])
    var = _block("Translation", struct.pack("<HH", 0x040C, 0x04B0))
    vfi = _block("VarFileInfo", children=[var])
    return _block("VS_VERSION_INFO", fixed, 0, [sfi, vfi])


def build_syso(path, imgs, manifest, verinfo=None):
    """COFF object with one .rsrc section. resources: {type: {id: bytes}}"""
    icons = {i + 1: png(im) for i, im in enumerate(imgs)}
    grp = struct.pack("<HHH", 0, 1, len(imgs))
    for i, im in enumerate(imgs):
        w = im.width if im.width < 256 else 0
        grp += struct.pack("<BBBBHHIH", w, w, 0, 0, 1, 32, len(icons[i + 1]), i + 1)
    res = {3: icons, 14: {1: grp}, 24: {1: manifest.encode()}}
    if verinfo:
        res[16] = {1: verinfo}

    # layout: type dir, name dirs, lang dirs, data entries, data
    def dir_size(n):
        return 16 + 8 * n

    types = sorted(res)
    off = dir_size(len(types))
    name_off = {}
    for t in types:
        name_off[t] = off
        off += dir_size(len(res[t]))
    lang_off = {}
    for t in types:
        for n in sorted(res[t]):
            lang_off[(t, n)] = off
            off += dir_size(1)
    entry_off = {}
    for t in types:
        for n in sorted(res[t]):
            entry_off[(t, n)] = off
            off += 16
    data_off = {}
    for t in types:
        for n in sorted(res[t]):
            off = (off + 7) & ~7
            data_off[(t, n)] = off
            off += len(res[t][n])
    size = (off + 7) & ~7

    buf = bytearray(size)
    relocs = []

    def put_dir(at, entries):
        struct.pack_into("<IIHHHH", buf, at, 0, 0, 0, 0, 0, len(entries))
        for i, (ident, target, is_dir) in enumerate(entries):
            struct.pack_into("<II", buf, at + 16 + 8 * i, ident, target | (0x80000000 if is_dir else 0))

    put_dir(0, [(t, name_off[t], True) for t in types])
    for t in types:
        put_dir(name_off[t], [(n, lang_off[(t, n)], True) for n in sorted(res[t])])
        for n in sorted(res[t]):
            put_dir(lang_off[(t, n)], [(0x409, entry_off[(t, n)], False)])
            e = entry_off[(t, n)]
            struct.pack_into("<IIII", buf, e, data_off[(t, n)], len(res[t][n]), 0, 0)
            relocs.append(e)  # OffsetToData needs the section RVA added
            buf[data_off[(t, n)]:data_off[(t, n)] + len(res[t][n])] = res[t][n]

    hdr, sec = 20, 40
    raw_ptr = hdr + sec
    rel_ptr = raw_ptr + size
    sym_ptr = rel_ptr + 10 * len(relocs)
    out = struct.pack("<HHIIIHH", 0x8664, 1, 0, sym_ptr, 1, 0, 0)
    out += struct.pack("<8sIIIIIIHHI", b".rsrc", 0, 0, size, raw_ptr, rel_ptr, 0, len(relocs), 0, 0x40000040)
    out += bytes(buf)
    for r in relocs:
        out += struct.pack("<IIH", r, 0, 3)  # IMAGE_REL_AMD64_ADDR32NB -> symbol 0 (.rsrc)
    out += struct.pack("<8sIhHBB", b".rsrc", 0, 1, 0, 3, 0)
    out += struct.pack("<I", 4)  # empty string table
    open(path, "wb").write(out)


if __name__ == "__main__":
    ico, app_syso, setup_syso = sys.argv[1:4]
    version = sys.argv[4] if len(sys.argv) > 4 else "0.7.0"
    imgs = make_icon(ico)
    build_syso(app_syso, imgs, MANIFEST.format(name="Opti", level="requireAdministrator"),
               version_info(version, "Ardent Opti", "ArdentOpti.exe"))
    build_syso(setup_syso, imgs, MANIFEST.format(name="Setup", level="asInvoker"),
               version_info(version, "Installation d'Ardent Opti", "ArdentOpti-Setup.exe"))
    print("ok", ico, app_syso, setup_syso)
