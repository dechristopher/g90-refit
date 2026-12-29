#!/usr/bin/env python3
# /// script
# requires-python = ">=3.11"
# dependencies = ["cryptography"]
# ///
"""G90 Refit, an open-source patch set for the Xiegu G90. This tool builds it, and makes and applies its releases.

  uv run g90fw.py apply   REFIT.json STOCK.xgf...             makes the files to flash out of a release and Xiegu's own V1.81. Needs no key

  uv run g90fw.py info    FILE.xgf...                         the unit, and for one of ours the version and the commit
  uv run g90fw.py decrypt IN.xgf OUT.bin
  uv run g90fw.py encrypt IN.bin OUT.xgf
  uv run g90fw.py build   main | head | patches/NAME...       to try it: build/G90_MainUnit_v1.83.xgf. The Version page then says "local"
                          [-o OUT.xgf] [--id 3FA9C1]          and six random digits, or these
  uv run g90fw.py release                                     both units from the last commit, with its hash in them (docs/releasing.md)
  uv run g90fw.py pack    MAIN.xgf HEAD.xgf OUT.json          what they have that stock V1.81 has not, as a release has it
  uv run g90fw.py check   FILE.xgf...                         builds the commit that a release says it is from, and compares
  uv run g90fw.py sizes                                       of the versions in build/, and the room that is left (docs/sizes.md)

All but apply need the AES key, from $G90_KEY or ./.g90key (64 hex digits). This tool never talks to the radio.
"""
import argparse, base64, hashlib, io, json, os, re, secrets, struct, subprocess, sys, tarfile, tempfile, tomllib
from pathlib import Path
from cryptography.hazmat.primitives.ciphers import Cipher, algorithms, modes

ROOT = Path(__file__).resolve().parent
STOCK = ROOT / "firmware" / "stock"
BASE = 0x08004000                       # both units: the application follows a 16 KB bootloader
UNITS = {0x2000C000: "head", 0x20030000: "main"}          # initial stack pointer, V1.77b and later
LIMIT = {"head": 0x0803C800, "main": 0x08080000}          # then come the settings and CW messages, or the voice messages
FILES = {"head": "G90_DispUnit", "main": "G90_MainUnit"}  # what their names start with


def die(msg):
    raise SystemExit(f"error: {msg}")


def cipher():
    text = os.environ.get("G90_KEY") or ((ROOT / ".g90key").read_text() if (ROOT / ".g90key").exists() else "")
    try:
        key = bytes.fromhex(text.strip())
    except ValueError:
        key = b""
    if len(key) != 32:
        die("no AES key: put 64 hex digits in .g90key or $G90_KEY")
    return Cipher(algorithms.AES(key), modes.ECB())


def decrypt(xgf):
    if not xgf or len(xgf) % 16:
        die(f"{len(xgf)} bytes is not a whole number of AES blocks")
    return cipher().decryptor().update(xgf)


def encrypt(image):
    return cipher().encryptor().update(image + bytes(-len(image) % 16))


def unit_of(image):
    sp, reset = struct.unpack_from("<II", image)
    if sp not in UNITS or not (reset & 1 and BASE < reset < BASE + len(image)):
        die("not a G90 V1.77b+ application image (bad vector table: wrong key or wrong file)")
    return UNITS[sp]


CC = {"head": ["--target=thumbv7m-none-eabi", "-mcpu=cortex-m3", "-mfloat-abi=soft"],
      "main": ["--target=thumbv7em-none-eabihf", "-mcpu=cortex-m4", "-mfpu=fpv4-sp-d16", "-mfloat-abi=hard"]}
OPTIMIZE = {"head": "-Oz", "main": "-O2"}                 # small in the head: it is as fast (docs/sizes.md), and room is short there
LIBRARY = {"head": {"__aeabi_memcpy": 0x0801BC25}, "main": {}}                # what the compiler may ask for by itself: stock's memmove
CFLAGS = ["-std=c11", "-fno-strict-aliasing", "-fno-unroll-loops", "-fno-vectorize", "-ffreestanding", "-fno-unwind-tables",
          "-fno-jump-tables", "-Wall", "-Wextra", "-Werror"]
SOURCE = re.compile(rb"([0-9a-f]{7,12}|local [0-9a-f]{6}|local), from V1\.81\0")               # menu-head and version-main have it


def link(path, unit, start, known, source):
    """Compile one C or assembly file and place it at flash address start. Returns (code, {symbol: address}), odd for a function (Thumb).
    known has the symbols of the patches before this one, which it can use.

    Hooks get flash only: writable data is refused, so any RAM a hook uses is an explicit address in its source."""
    with tempfile.TemporaryDirectory() as tmp:
        obj = Path(tmp) / "hook.o"
        flags = [*CC[unit], *([OPTIMIZE[unit], *CFLAGS] if path.suffix == ".c" else []), f'-DBUILT_FROM="{source}"']
        if subprocess.run(["clang", *flags, "-c", str(path), "-o", str(obj)]).returncode:
            die(f"{path} does not compile")
        elf = obj.read_bytes()
    shoff, (shnum, shstr) = struct.unpack_from("<I", elf, 32)[0], struct.unpack_from("<HH", elf, 48)
    heads = [struct.unpack_from("<10I", elf, shoff + 40 * i) for i in range(shnum)]
    cstr = lambda sec, off: elf[heads[sec][4] + off:elf.index(b"\0", heads[sec][4] + off)].decode()
    code, where = bytearray(), {}
    for i, (_, kind, flags, _, off, size, _, _, align, _) in enumerate(heads):
        if flags & 2 and size and kind != 0x70000001:                   # allocated, and not an unwind index
            if flags & 1 or kind != 1:
                die(f"{path}: writable data in {cstr(shstr, heads[i][0])}; use an explicit RAM address instead")
            code += b"\xff" * (-len(code) % max(align, 1))
            where[i] = start + len(code)
            code += elf[off:off + size]
    table = next(h for h in heads if h[1] == 2)
    syms, names = [], {}
    for off in range(table[4], table[4] + table[5], 16):
        name, value, _, info, _, shndx = struct.unpack_from("<IIIBBH", elf, off)
        name = cstr(table[6], name)
        syms.append((name, where[shndx] + value if shndx in where else known.get(name)))
        if info >> 4 in (1, 2) and shndx in where:            # global, or weak: a function for a later patch to branch away from
            names[name] = where[shndx] + value
    for h in heads:
        if h[1] == 4:
            die(f"{path}: unexpected RELA relocations")
        if h[1] != 9 or h[7] not in where:
            continue
        for off in range(h[4], h[4] + h[5], 8):
            place, info = struct.unpack_from("<II", elf, off)
            (name, target), kind, place = syms[info >> 8], info & 255, where[h[7]] + place
            if target is None:
                die(f"{path}: undefined symbol {name}; is it in a patch that has to come before this one?")
            at = place - start
            if kind == 2:                                               # R_ARM_ABS32
                struct.pack_into("<I", code, at, target + struct.unpack_from("<I", code, at)[0] & 0xFFFFFFFF)
            elif kind in (10, 30):                                      # R_ARM_THM_CALL, R_ARM_THM_JUMP24
                if code[at:at + 4] != branch(0, 0, kind == 10):         # clang encodes the usual -4 addend
                    die(f"{path}: unexpected branch addend at {place:#x}")
                code[at:at + 4] = branch(place, target, kind == 10)
            elif kind in (47, 48):                                      # R_ARM_THM_MOVW_ABS_NC, R_ARM_THM_MOVT_ABS
                hi, lo = struct.unpack_from("<HH", code, at)
                if hi & 0x40F or lo & 0x70FF:
                    die(f"{path}: unexpected movw/movt addend at {place:#x}")
                v = target >> (16 if kind == 48 else 0) & 0xFFFF
                struct.pack_into("<HH", code, at, hi | v >> 12 | (v >> 11 & 1) << 10, lo | (v >> 8 & 7) << 12 | v & 255)
            else:
                die(f"{path}: relocation type {kind} is not supported")
    return bytes(code), names


def branch(src, dst, link):
    off = (dst & ~1) - (src + 4)
    if not -(1 << 24) <= off < 1 << 24:
        die(f"branch from {src:#x} to {dst:#x} is out of range")
    s, i1, i2 = off >> 24 & 1, off >> 23 & 1, off >> 22 & 1
    return struct.pack("<HH", 0xF000 | s << 10 | off >> 12 & 0x3FF,
                       (0xD000 if link else 0x9000) | (~(i1 ^ s) & 1) << 13 | (~(i2 ^ s) & 1) << 11 | off >> 1 & 0x7FF)


def combine(image, patch_dirs, source="local"):
    """Apply patches to a stock image. Every site states the bytes it expects, and overlapping sites are refused. Returns the new image
    and {symbol: address} of the added code. source: for the Version page, the commit or "local" and some digits."""
    out, taken, known = bytearray(image), {}, dict(LIBRARY[unit_of(image)])
    for d in map(Path, patch_dirs):
        spec, syms = tomllib.loads((d / "patch.toml").read_text()), {}
        if "src" in spec:
            out += b"\xff" * (-len(out) % 16)
            code, syms = link(d / spec["src"], spec["unit"], BASE + len(out), known, source)
            out += code
            known |= syms
        for site in spec.get("site", []):
            addr, old, now = site["addr"], bytes.fromhex(site["old"]), image
            if isinstance(addr, str):                                          # a function of a patch before this one
                addr, now = known[addr] & ~1, out
            if "new" in site:
                new = bytes.fromhex(site["new"])
            elif "word" in site:
                new = struct.pack("<I", syms[site["word"]])
            else:
                new = branch(addr, syms[site.get("bl") or site["b"]], "bl" in site)
            new += bytes.fromhex("00bf") * ((len(old) - len(new)) // 2)       # pad with nops
            at = addr - BASE
            if len(new) != len(old) or now[at:at + len(old)] != old:
                die(f"{spec['name']}: {addr:#x} holds {now[at:at + len(old)].hex()}, expected {old.hex()}")
            for b in range(at, at + len(old)):
                if taken.setdefault(b, spec["name"]) != spec["name"]:
                    die(f"{spec['name']} and {taken[b]} both change {BASE + b:#x}")
            out[at:at + len(new)] = new
    out += bytes(-len(out) % 16)
    if BASE + len(out) > LIMIT[unit_of(out)]:
        die("patched image runs into reserved flash")
    return bytes(out), known


def apply(image, patch_dirs, source="local"):
    return combine(image, patch_dirs, source)[0]


def all_patches(unit):
    """In the order in which they are applied: a patch can use the functions of those before it."""
    return [ROOT / "patches" / name for name in tomllib.loads((ROOT / "patches/order.toml").read_text())[unit]]


def stock_for(patch_dirs):
    specs = [tomllib.loads((Path(d) / "patch.toml").read_text()) for d in patch_dirs]
    if len({s["base"] for s in specs}) != 1:
        die("these patches are for different units or versions; build each unit separately")
    for f in sorted(STOCK.glob("*.xgf")):
        xgf = f.read_bytes()
        if hashlib.sha256(xgf).hexdigest() == specs[0]["base"]:
            image = decrypt(xgf)
            if encrypt(image) != xgf or unit_of(image) != specs[0]["unit"]:
                die(f"{f.name}: round trip or unit check failed")
            return f, image
    die(f"no stock image with sha256 {specs[0]['base']} in {STOCK}")


def number(version):
    """0x199 is 1.99, and 0x1100 is 1.100."""
    digits = 12 if version > 0xFFF else 8
    return f"{version >> digits:X}.{version & (1 << digits) - 1:X}"


def version_here():
    return number(int(re.search(r"#define VERSION (\w+)", (ROOT / "patches/version.h").read_text())[1], 0))


def file_name(stock, patch_dirs):
    """With all patches of a unit it is named after the version that it shows. Anything less is named after the stock file and its patches."""
    names = [Path(d).resolve().name for d in patch_dirs]
    unit = {p.parent.name: tomllib.loads(p.read_text())["unit"] for p in (ROOT / "patches").glob("*/patch.toml")}
    if set(names) != {name for name in unit if unit[name] == unit.get(names[0])}:
        return f"{stock.stem}_{'+'.join(names)}.xgf"
    return f"{stock.stem.split('_Fw_')[0]}_v{version_here()}.xgf"


def versions(unit):
    """[(version, size)] of a unit in build/, oldest first."""
    found = ((re.fullmatch(r"(\d+)\.(\d+)", f.stem.rpartition("_v")[2]), f) for f in (ROOT / "build").glob(FILES[unit] + "_v*.xgf"))
    return sorted(((int(m[1]), int(m[2])), f.stat().st_size) for m, f in found if m)


def room(unit, size):
    left, of = LIMIT[unit] - BASE - size, LIMIT[unit] - BASE
    return f"{left:,} ({100 * left / of:.0f} %)"


def sizes():
    """All releases as Markdown."""
    text = ["# Firmware sizes", "", "In bytes, made by `uv run g90fw.py sizes`. An image is filled up to a multiple of 16. Free is what is left of the",
            "flash that an image may use, from `0x08004000` on. After that come the settings and the CW messages in the head, and the",
            "voice messages in the main unit. Since V1.144 the head's patches are compiled for size (`-Oz`) instead of for speed (`-O2`)."]
    for unit, name in (("head", "Head unit"), ("main", "Main unit")):
        stock = before = next(STOCK.glob(FILES[unit] + "_Fw_V1.81.xgf")).stat().st_size
        text += ["", f"## {name}: {LIMIT[unit] - BASE:,} bytes, up to `{LIMIT[unit]:#010x}`", "",
                 "| Version | Size | Change | More than stock | Free |", "|---|---:|---:|---:|---:|",
                 f"| Stock V1.81 | {stock:,} | | | {room(unit, stock)} |"]
        for (major, minor), size in versions(unit):
            text.append(f"| V{major}.{minor} | {size:,} | {size - before:+,} | {size - stock:+,} | {room(unit, size)} |")
            before = size
    return "\n".join(text)


def write_new(path, data):
    try:
        with open(path, "xb") as f:
            f.write(data)
    except FileExistsError:
        die(f"{path} already exists")
    print(f"{path}\n  {len(data)} bytes, sha256 {hashlib.sha256(data).hexdigest()}")


# ---- what a release is ----

# A release has nothing of Xiegu's firmware in it. The files are encrypted 16 bytes at a time, each block for itself, so a block that we have not
# changed is the same in the stock file and in ours. A release has the others, and whoever has stock V1.81 can put the two together. The web
# flasher does the same (web/js/refit.js).

BLOCK = 16


def changes(old, new):
    """[[where, bytes in base64]]: the runs of blocks in which new is another file than old, and what comes after its end."""
    runs = []
    for at in range(0, len(new), BLOCK):
        if new[at:at + BLOCK] != old[at:at + BLOCK]:
            if runs and runs[-1][0] + len(runs[-1][1]) == at:
                runs[-1][1] += new[at:at + BLOCK]
            else:
                runs.append([at, bytearray(new[at:at + BLOCK])])
    return [[at, base64.b64encode(data).decode()] for at, data in runs]


def about_file(name, data):
    return {"name": name, "size": len(data), "sha256": hashlib.sha256(data).hexdigest()}


def pack(files, version, source):
    """A release as text. files: {unit: (name, xgf)}."""
    units = {}
    for unit, (name, new) in files.items():
        stock = stock_for(all_patches(unit))[0]
        old = stock.read_bytes()
        units[unit] = {"stock": about_file(stock.name, old), "refit": about_file(name, new), "changes": changes(old, new)}
    return json.dumps({"format": 1, "name": "G90 Refit", "version": version, "stock": "1.81", "source": source, "units": units}, indent=1) + "\n"


def put_together(release, old):
    """(unit, name, the file to flash) out of a release and one of the stock files that it is for."""
    for unit, about in release["units"].items():
        if hashlib.sha256(old).hexdigest() == about["stock"]["sha256"]:
            new = bytearray(old).ljust(about["refit"]["size"], b"\0")
            for at, data in about["changes"]:
                data = base64.b64decode(data)
                new[at:at + len(data)] = data
            if hashlib.sha256(new).hexdigest() != about["refit"]["sha256"]:
                die("the result is not what it should be; is the release damaged?")
            return unit, about["refit"]["name"], bytes(new)
    die("this is not stock V1.81. The release needs " + " or ".join(about["stock"]["name"] for about in release["units"].values()))


# ---- releases ----

def git(*args, **kw):
    run = subprocess.run(["git", "-C", str(ROOT), *args], capture_output=True, **kw)
    if run.returncode:
        die(f"git {' '.join(args)}: {run.stderr.decode(errors='replace').strip()}")
    return run.stdout


def build_commit(commit, unit):
    """(name, file) of a unit, from the files of this commit and with its own copy of this tool, whatever the folder here looks like."""
    with tempfile.TemporaryDirectory() as tmp:
        tree, out = Path(tmp) / "tree", Path(tmp) / "out"
        with tarfile.open(fileobj=io.BytesIO(git("archive", commit, "patches", "g90fw.py"))) as files:
            files.extractall(tree, filter="data")
        (tree / "firmware").symlink_to(ROOT / "firmware")
        key = os.environ.get("G90_KEY") or (ROOT / ".g90key").read_text()
        run = subprocess.run([sys.executable, "g90fw.py", "build", unit, "--commit", commit, "--into", str(out)], cwd=tree,
                             env=os.environ | {"G90_KEY": key}, capture_output=True, text=True)
        if run.returncode:
            die(f"commit {commit} does not build:\n{run.stderr or run.stdout}")
        made, = out.iterdir()
        return made.name, made.read_bytes()


def source_of(image):
    """What the Version page of this image says: a commit, "local" and some digits, or None for stock and for ours up to V1.131."""
    found = SOURCE.search(image)
    return found[1].decode() if found else None


def release():
    changed = git("status", "--porcelain", "--", "patches", "g90fw.py").decode().strip()
    if changed:
        die(f"a release is built from a commit, and these are not in one yet:\n{changed}")
    commit = git("rev-parse", "--short=7", "HEAD").decode().strip()
    folder = ROOT / "build" / f"release-v{version_here()}-{commit}"
    if folder.exists():
        die(f"{folder} already exists")
    made = [build_commit(commit, unit) for unit in ("main", "head")]
    if made != [build_commit(commit, unit) for unit in ("main", "head")]:
        die("two builds of the same commit are different")
    stock = [stock_for(all_patches(unit))[0] for unit in ("main", "head")]
    clang = subprocess.run(["clang", "--version"], capture_output=True, text=True).stdout.splitlines()[0]
    refit = f"G90_Refit_v{version_here()}.json"
    text = pack(dict(zip(("main", "head"), made)), version_here(), commit).encode()
    sums = "".join(f"{hashlib.sha256(data).hexdigest()}  {name}\n" for name, data in [(refit, text), *((f"xgf/{name}", data) for name, data in made)])
    about = [f"G90 Refit {version_here()}, commit {git('rev-parse', 'HEAD').decode().strip()}", f"Compiler: {clang}", "Stock files:",
             *(f"  {f.name}, sha256 {hashlib.sha256(f.read_bytes()).hexdigest()}" for f in stock),
             "Check it with: uv run g90fw.py check FILE.xgf", ""]
    (folder / "xgf").mkdir(parents=True)
    write_new(folder / refit, text)
    for name, data in made:                                   # these are for our own radio: most of what is in them is Xiegu's
        write_new(folder / "xgf" / name, data)
    (folder / "SHA256SUMS").write_text(sums), (folder / "RELEASE.txt").write_text("\n".join(about))
    print(f"commit {commit}: {git('log', '-1', '--format=%s', commit).decode().strip()}")


def check(path):
    """True if building the commit again gives the same file."""
    xgf = path.read_bytes()
    image = decrypt(xgf)
    source = source_of(image)
    if not source or source.startswith("local"):
        print(f"{path.name}: no release. Its source is {source or 'not known'}")
        return False
    same = build_commit(source, unit_of(image))[1] == xgf
    hint = "" if same else " (or by another compiler? See RELEASE.txt)"
    print(f"{path.name}: {'the same as' if same else 'NOT what comes out of'} commit {source}{hint}")
    return same


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    sub.add_parser("info").add_argument("files", nargs="+", type=Path)
    for c in ("decrypt", "encrypt"):
        p = sub.add_parser(c)
        p.add_argument("src", type=Path)
        p.add_argument("dst", type=Path)
    p = sub.add_parser("build")
    p.add_argument("patches", nargs="+", type=Path)
    p.add_argument("-o", "--out", type=Path)
    p.add_argument("--id", type=lambda s: s if re.fullmatch("[0-9a-f]{6}", s) else ap.error("--id has six hex digits"))
    p.add_argument("--commit", help=argparse.SUPPRESS)        # only for release and check, which know that it is true
    p.add_argument("--into", type=Path, help=argparse.SUPPRESS)
    sub.add_parser("release")
    sub.add_parser("check").add_argument("files", nargs="+", type=Path)
    sub.add_parser("sizes")
    p = sub.add_parser("pack")
    p.add_argument("main", type=Path)
    p.add_argument("head", type=Path)
    p.add_argument("out", type=Path)
    p = sub.add_parser("apply")
    p.add_argument("release", type=Path)
    p.add_argument("stock", nargs="+", type=Path)
    p.add_argument("--into", type=Path, default=Path("."), help="the folder for the new files")
    a = ap.parse_args()
    if a.cmd == "info":
        for f in a.files:
            xgf = f.read_bytes()
            image = decrypt(xgf)
            print(f"{f.name}\n  {unit_of(image)} unit, {len(xgf)} bytes, ends at {BASE + len(image):#x}, source {source_of(image) or 'not in it'}, "
                  f"round trip {'ok' if encrypt(image) == xgf else 'FAILED'}\n  sha256 {hashlib.sha256(xgf).hexdigest()}")
    elif a.cmd == "decrypt":
        image = decrypt(a.src.read_bytes())
        unit_of(image)
        write_new(a.dst, image)
    elif a.cmd == "encrypt":
        image = a.src.read_bytes()
        unit_of(image)
        write_new(a.dst, encrypt(image))
    elif a.cmd == "pack":
        files = {unit: (path.name, path.read_bytes()) for unit, path in (("main", a.main), ("head", a.head))}
        for unit, (name, data) in files.items():
            if unit_of(decrypt(data)) != unit:
                die(f"{name} is not for the {unit} unit")
        sources = {source_of(decrypt(data)) for _, data in files.values()}
        write_new(a.out, pack(files, version_here(), "/".join(sorted(map(str, sources)))).encode())
    elif a.cmd == "apply":
        release_ = json.loads(a.release.read_text())
        for unit, name, data in [put_together(release_, path.read_bytes()) for path in a.stock]:
            write_new(a.into / name, data)
            print(f"  for the {unit} unit")
    elif a.cmd == "sizes":
        print(sizes())
    elif a.cmd == "release":
        release()
    elif a.cmd == "check":
        sys.exit(not all([check(f) for f in a.files]))
    else:
        if [str(p) for p in a.patches] in (["main"], ["head"]):
            a.patches = all_patches(str(a.patches[0]))
        source = a.commit or f"local {a.id or secrets.token_hex(3)}"
        src, image = stock_for(a.patches)
        out = apply(image, a.patches, source)
        dst = a.out or (a.into or ROOT / "build") / file_name(src, a.patches)
        dst.parent.mkdir(exist_ok=True)
        changed = sum(x != y for x, y in zip(image, out))
        print(f"base {src.name}: {changed} bytes changed in place, {len(out) - len(image)} appended")
        print("patches " + " ".join(p.resolve().name for p in a.patches))
        print(f"source {source}")
        unit = unit_of(image)
        before = [size for _, size in versions(unit)]         # without this one, which does not exist yet
        write_new(dst, encrypt(out))
        print(f"  {len(out) - before[-1]:+,} bytes from the last version, " if before else "  ", end="")
        print(f"{len(out) - len(image):+,} from stock, {room(unit, len(out))} free")


if __name__ == "__main__":
    main()
