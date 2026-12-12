"""Bounded EPUB spine extraction. Never extract archives or fetch external assets."""

import io
import posixpath
import zipfile
from html.parser import HTMLParser
from urllib.parse import unquote, urlsplit
from defusedxml import ElementTree as ET

MAX_UPLOAD = 25 * 1024 * 1024
MAX_TEXT = 2_000_000


class Text(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.parts, self.hidden = [], 0

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style", "svg", "head"):
            self.hidden += 1
        if tag in ("p", "div", "br", "h1", "h2", "li"):
            self.parts.append("\n")

    def handle_endtag(self, tag):
        if tag in ("script", "style", "svg", "head"):
            self.hidden = max(0, self.hidden - 1)
        if tag in ("p", "div", "h1", "h2", "li"):
            self.parts.append("\n")

    def handle_data(self, data):
        if not self.hidden:
            self.parts.append(data)

    def text(self):
        return "\n".join(
            " ".join(p.split()) for p in "".join(self.parts).splitlines() if p.strip()
        )


def safe_path(base, href):
    parsed = urlsplit(href)
    if parsed.scheme or parsed.netloc:
        raise ValueError("External EPUB resource")
    name = posixpath.normpath(posixpath.join(base, unquote(parsed.path)))
    if name.startswith(("/", "../")) or "\\" in name or name == "..":
        raise ValueError("Unsafe EPUB path")
    return name


def segments(text, size=600):
    # Offsets refer to normalized chapter text, not the original XHTML bytes.
    start = 0
    while start < len(text):
        end = min(start + size, len(text))
        if end < len(text):
            boundary = max(
                text.rfind(". ", start, end),
                text.rfind("\n", start, end),
                text.rfind(" ", start, end),
            )
            if boundary > start + size // 2:
                end = boundary + 1
        if text[start:end].strip():
            yield start, end, text[start:end]
        start = end


def parse(data):
    if len(data) > MAX_UPLOAD:
        raise ValueError("EPUB exceeds 25 MiB")
    with zipfile.ZipFile(io.BytesIO(data)) as z:
        files = z.infolist()
        if len(files) > 4000 or sum(f.file_size for f in files) > 100 * 1024 * 1024:
            raise ValueError("EPUB archive limit")
        if any(f.flag_bits & 1 or f.file_size > 8 * 1024 * 1024 for f in files):
            raise ValueError("Encrypted or oversized EPUB entry")
        if "META-INF/encryption.xml" in z.namelist():
            raise ValueError("Encrypted EPUB is not supported")
        root = ET.fromstring(z.read("META-INF/container.xml"))
        entry = root.find(".//{*}rootfile")
        if entry is None:
            raise ValueError("Missing EPUB package")
        opf_name = safe_path("", entry.attrib["full-path"])
        opf = ET.fromstring(z.read(opf_name))
        manifest = {n.attrib["id"]: n for n in opf.findall(".//{*}manifest/{*}item")}

        def meta(key):
            n = opf.find(".//{*}metadata/{*}" + key)
            return (n.text or "").strip()[:300] if n is not None else ""

        chapters, length = [], 0
        for item in opf.findall(".//{*}spine/{*}itemref"):
            if item.get("linear") == "no":
                continue
            resource = manifest[item.attrib["idref"]]
            if resource.get("media-type") not in ("application/xhtml+xml", "text/html"):
                continue
            doc = z.read(
                safe_path(posixpath.dirname(opf_name), resource.attrib["href"])
            )
            parser = Text()
            parser.feed(doc.decode("utf-8-sig", errors="replace"))
            text = parser.text()
            if not text:
                continue
            length += len(text)
            if length > MAX_TEXT or len(chapters) >= 500:
                raise ValueError("EPUB text/chapter limit")
            chapters.append({"title": text.splitlines()[0][:120], "text": text})
        if not chapters:
            raise ValueError("No readable EPUB chapters")
        return {
            "title": meta("title") or "EPUB",
            "author": meta("creator"),
            "language": meta("language"),
            "chapters": chapters,
        }
