"""What made a Windows installer, and how it installs without questions.

Used in the image by plugins.py. internal/windows/kind.go applies the same marks in the ISO builder.
Taken from Nix-DAW-OS (github.com/SannyGrooves/Nix-DAW-OS, commit 77c993d) and adapted to Ubuntu."""
import mmap

# Older and stranger installers have other switches; those can be typed in the ISO builder.
SILENT = {
    "msi": ["/qn", "/norestart"],
    "inno": ["/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/SP-"],
    "nsis": ["/S"],
    "burn": ["/quiet", "/norestart"],
    "advanced": ["/exenoui", "/qn", "/norestart"],
    "installshield": ["/s", "/v/qn /norestart"],
}
WORDS = {
    "msi": "Windows Installer", "inno": "Inno Setup", "nsis": "NSIS", "burn": "WiX", "advanced": "Advanced Installer",
    "installshield": "InstallShield", "other": "unknown kind",
}
# The marks are in the program part, before the packed files.
SEARCH = 24 << 20


def wide(text):
    return text.encode("utf-16-le")


MARKS = [
    ("nsis", [b"\xef\xbe\xad\xdeNullsoftInst"]),
    ("inno", [b"Inno Setup Setup Data", b"JR.Inno.Setup"]),
    ("burn", [b".wixburn"]),
    ("advanced", [b"Advanced Installer", wide("Advanced Installer")]),
    ("installshield", [b"InstallShield", wide("InstallShield")]),
]


def kind(path):
    """One of WORDS, or None when the file is not a Windows program at all."""
    with open(path, "rb") as file:
        start = file.read(8)
        if start == b"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1":
            return "msi"
        if start[:2] != b"MZ":
            return None
        with mmap.mmap(file.fileno(), 0, access=mmap.ACCESS_READ) as data:
            for name, marks in MARKS:
                if any(data.find(mark, 0, SEARCH) >= 0 for mark in marks):
                    return name
    return "other"


def split(switches):
    """Typed switches as a list. Double quotes keep spaces together, as in Windows."""
    found, word, quoted, some = [], "", False, False
    for sign in switches:
        if sign == '"':
            quoted, some = not quoted, True
        elif sign == " " and not quoted:
            if word or some:
                found.append(word)
            word, some = "", False
        else:
            word += sign
    return found + [word] if word or some else found


def silent(sort, switches=""):
    """The switches for an installation without questions, or None when nobody knows them."""
    return split(switches) if switches else SILENT.get(sort)
