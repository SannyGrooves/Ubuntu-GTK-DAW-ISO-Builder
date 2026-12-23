"""Icon packs and loose pictures from a zip (iconzip.py)."""
import io
import os
import subprocess
import sys
import tempfile
import unittest
import zipfile
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
import iconzip  # noqa: E402

SVG = b'<svg xmlns="http://www.w3.org/2000/svg"/>'
PNG = iconzip.PNG + b"\0\0\0\rIHDR" + (64).to_bytes(4, "big") * 2 + b"\0" * 20
THEME = b"[Icon Theme]\nName=Pack\nInherits=Papirus,hicolor\nDirectories=48/apps\n\n[48/apps]\nSize=48\n"


def packed(files, links=()):
    out = io.BytesIO()
    with zipfile.ZipFile(out, "w") as archive:
        for name, data in files.items():
            archive.writestr(name, data)
        for name, target in dict(links).items():
            entry = zipfile.ZipInfo(name)
            entry.create_system, entry.external_attr = 3, 0o120777 << 16
            archive.writestr(entry, target)
    out.seek(0)
    return out


class Icons(unittest.TestCase):
    def tidy(self, files, links=(), *rest):
        out, names, facts = iconzip.tidy(packed(files, links), *rest)
        return {path: "-> " + data if kind == "link" else data for path, (kind, data) in out.items()}, names, facts

    def test_an_icon_pack_keeps_its_folders_and_good_links(self):
        found, names, facts = self.tidy(
            {"My Pack/Pack dark/index.theme": THEME, "My Pack/Pack dark/48/apps/a.svg": SVG, "My Pack/Pack dark/48/apps/b.png": PNG,
             "My Pack/Pack dark/48/apps/virus.exe": b"MZ", "My Pack/README.md": b"x", "My Pack/Pack dark/48/apps/fake.svg": b"no picture" * 50},
            {"My Pack/Pack dark/48/apps/c.svg": "a.svg", "My Pack/Pack dark/48/apps/out.svg": "../../../../../etc/passwd", "My Pack/Pack dark/48@2x": "48"},
            "", ["WhiteSur-dark", "Adwaita"])
        self.assertEqual(names, ["Pack-dark"])
        self.assertEqual(set(found), {"Pack-dark/index.theme", "Pack-dark/48/apps/a.svg", "Pack-dark/48/apps/b.png", "Pack-dark/48/apps/c.svg", "Pack-dark/48@2x"})
        self.assertEqual((found["Pack-dark/48/apps/c.svg"], found["Pack-dark/48@2x"]), ("-> a.svg", "-> 48"))
        self.assertIn(b"Inherits=Papirus,WhiteSur-dark,Adwaita,hicolor", found["Pack-dark/index.theme"])
        self.assertEqual(facts, {"pictures": 4, "skipped": 2})

    def test_just_pictures_become_a_theme(self):
        found, names, _ = self.tidy({"folder.svg": SVG, "in here/My App.png": PNG, "x/.DS_Store": b"x"}, (), "Neon set!", ["WhiteSur-light"])
        self.assertEqual(names, ["Neon-set"])
        self.assertEqual(set(found), {"Neon-set/index.theme", "Neon-set/scalable/folder.svg", "Neon-set/64/My-App.png"})
        self.assertIn(b"Directories=scalable,64", found["Neon-set/index.theme"])
        self.assertIn(b"Inherits=WhiteSur-light,hicolor", found["Neon-set/index.theme"])

    def test_nothing_gets_outside_its_folder(self):
        found, _, _ = self.tidy({"../../evil.svg": SVG, "/abs.svg": SVG, "..\\..\\win.svg": SVG, "good.svg": SVG})
        self.assertEqual(set(found), {"My-Icons/index.theme", "My-Icons/scalable/good.svg"})

    def test_the_same_picture_is_kept_once(self):
        found, _, _ = self.tidy({"a.svg": SVG, "b.svg": SVG})
        self.assertEqual(found["My-Icons/scalable/b.svg"], "-> a.svg")

    def test_wrong_files_are_refused(self):
        for source in (io.BytesIO(b"no zip"), packed({"a.txt": b"x"}), packed({"t/index.theme": THEME})):
            with self.assertRaises(iconzip.Refused):
                iconzip.tidy(source)

    def test_gnome_programs_get_the_general_icon(self):
        found, _, _ = self.tidy({"utilities-terminal.svg": SVG, "org.gnome.Settings.svg": SVG + b" ", "preferences-system.svg": SVG + b"  "})
        self.assertEqual(found["My-Icons/scalable/org.gnome.Ptyxis.svg"], "-> utilities-terminal.svg")
        self.assertEqual(found["My-Icons/scalable/org.gnome.Settings.svg"], SVG + b" ")

    def test_install_links_the_theme_for_the_colour_and_can_run_twice(self):
        light = THEME.replace(b"Name=Pack", b"Name=Pack light")
        with tempfile.TemporaryDirectory() as folder:
            source = os.path.join(folder, "p.zip")
            Path(source).write_bytes(packed({"Pack/index.theme": light, "Pack/48/apps/a.svg": SVG,
                                             "Pack-dark/index.theme": THEME, "Pack-dark/48/apps/a.svg": SVG}).getvalue())
            icons = os.path.join(folder, "icons")
            for colour, want in (("dark", "Pack-dark"), ("light", "Pack")):
                subprocess.run([sys.executable, "-I", iconzip.__file__, source, icons, "studio-icons", "WhiteSur,Adwaita", colour], check=True, stdout=subprocess.DEVNULL)
                self.assertEqual(os.readlink(os.path.join(icons, "studio-icons")), want)
                self.assertTrue(os.path.isfile(os.path.join(icons, "studio-icons/48/apps/a.svg")))
            os.remove(os.path.join(icons, "Pack/.isobuilder"))
            done = subprocess.run([sys.executable, "-I", iconzip.__file__, source, icons, "studio-icons", "Adwaita", "dark"], capture_output=True, text=True)
            self.assertIn("already has an icon theme named Pack", done.stderr)


if __name__ == "__main__":
    unittest.main()
