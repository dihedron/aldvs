#!/usr/bin/env python3
"""Check the Word parts of .docx files (or of directories that hold the
unzipped parts) against the ECMA-376 Transitional schema, wml.xsd.

    python3 tools/xsdcheck/check.py FILE.docx|DIR...

Exit status: 0 all valid, 1 a schema error, 2 usage or lxml missing.
lxml is the one dependency (pip install lxml); this is a stop-gap until the
check is written in Go (no cgo). Only word/*.xml is checked: the schema set
has no package (OPC) schemas.
"""
import os
import sys
import zipfile

try:
    from lxml import etree
except ImportError:
    print("check.py: the Python module lxml is needed (pip install lxml)", file=sys.stderr)
    sys.exit(2)

XSD = os.path.join(os.path.dirname(os.path.abspath(__file__)), "xsd", "wml.xsd")


def parts(path):
    """Yield (name, bytes) of the word/*.xml parts of a .docx or a directory."""
    if os.path.isdir(path):
        base = os.path.join(path, "word")
        for dirpath, _, files in os.walk(base):
            for f in sorted(files):
                if f.endswith(".xml"):
                    full = os.path.join(dirpath, f)
                    with open(full, "rb") as fh:
                        yield os.path.relpath(full, path).replace(os.sep, "/"), fh.read()
    else:
        with zipfile.ZipFile(path) as z:
            for n in z.namelist():
                if n.startswith("word/") and n.endswith(".xml"):
                    yield n, z.read(n)


def main(argv):
    if not argv:
        print(__doc__, file=sys.stderr)
        return 2
    schema = etree.XMLSchema(etree.parse(XSD))
    bad = 0
    for path in argv:
        for name, data in parts(path):
            try:
                doc = etree.fromstring(data)
            except etree.XMLSyntaxError as e:
                print(f"{path}: {name}: not well-formed: {e}")
                bad += 1
                continue
            if schema.validate(doc):
                continue
            seen = set()
            for e in schema.error_log:
                # the path says where; the same message at one path is one error
                key = (e.path, e.message)
                if key in seen:
                    continue
                seen.add(key)
                print(f"{path}: {name}: {e.path}: {e.message}")
                bad += 1
    return 1 if bad else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
