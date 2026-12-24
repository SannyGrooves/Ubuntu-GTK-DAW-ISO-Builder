import csv
import json
import os
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
import software_list  # noqa: E402

DEP5 = """Format: https://www.debian.org/doc/packaging-manuals/copyright-format/1.0/
Files: *
License: GPL-2+

Files: x
License: MIT
 the text

License: GPL-2+
 the text again
"""


class SoftwareList(unittest.TestCase):
    def setUp(self):
        self.dir = tempfile.TemporaryDirectory()
        self.root = os.path.join(self.dir.name, "root")
        self.put("usr/share/doc/ardour/copyright", DEP5)
        self.put("usr/share/doc/old/copyright", "This is free software.")
        os.symlink("ardour", os.path.join(self.root, "usr/share/doc/ardour-data"))
        os.symlink("/usr/share/doc/ardour", os.path.join(self.root, "usr/share/doc/absolute"))
        os.symlink("../../../../../../../etc", os.path.join(self.root, "usr/share/doc/outside"))
        os.symlink("loop", os.path.join(self.root, "usr/share/doc/loop"))

    def tearDown(self):
        self.dir.cleanup()

    def put(self, path, text):
        full = os.path.join(self.root, path)
        os.makedirs(os.path.dirname(full), exist_ok=True)
        with open(full, "w") as f:
            f.write(text)

    def test_table(self):
        packages, components, out = (os.path.join(self.dir.name, n) for n in ("p", "c", "o"))
        with open(packages, "w") as f:
            f.write("ardour\t8.4\tardour\thttps://ardour.org\nardour-data\t8.4\tardour\t\nabsolute\t1\t\t\nold\t1\told\t\nloop\t1\t\t\noutside\t1\t\t\ngone:i386\t2\n")
        with open(components, "w") as f:
            json.dump({"pins": [{"id": "whitesur", "url": "https://x", "tag": "v1", "licence": "MIT"}],
                       "github_bundles": [{"repo": "a/b", "commit": "c0", "licence": ""}]}, f)
        software_list.main(self.root, packages, components, out)
        with open(out, newline="") as f:
            table = {r["name"]: r for r in csv.DictReader(f)}
        self.assertEqual(table["ardour"]["licences"], "GPL-2+; MIT")
        self.assertEqual(table["ardour"]["home page"], "https://ardour.org")
        self.assertEqual(table["ardour-data"]["licences"], "GPL-2+; MIT")
        self.assertEqual(table["ardour-data"]["from"], "Ubuntu package (source ardour)")
        self.assertEqual(table["absolute"]["licences"], "GPL-2+; MIT")
        self.assertEqual(table["old"]["licences"], "see /usr/share/doc/old/copyright")
        for name in ("gone:i386", "loop", "outside", "a/b"):
            self.assertEqual(table[name]["licences"], "NOT FOUND", name)
        self.assertEqual(table["whitesur"]["version"], "v1")


if __name__ == "__main__":
    unittest.main()
