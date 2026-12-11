"""Builds Northwind's evidence pack, evidence/northwind/policy-evidence-pack-2.pdf (AURO-158, AURO-146, AURO-185).

The figures are the seed's, which TestNorthwindWeek pins and finds in the PDF. When the
seed's rows change, change both, run `python3 -I demo/northwind/evidence-pack.py`, and put
the printed SHA-256 in seed.sql and docs/DEPLOYMENT.md. Python 3.10 or later, standard
library only, and no creation date, so the same figures always give the same file.
"""

import hashlib
import pathlib

# As /decisions lists them: allowed, blocked, sent for approval.
DECISIONS = [("Auro gateway", 24, 2, 7), ("Live hook", 5, 2, 0), ("Activity check", 3, 4, 0)]
OUT = pathlib.Path(__file__).parent / "evidence" / "northwind" / "policy-evidence-pack-2.pdf"
FOOTER = "Northwind Housing Agency. Policy evidence pack. Page {} of 2."
COLUMNS = (72, 250, 330, 410)
HEADER = ("Entry point", "Allowed", "Blocked", "Sent for approval")


def at(font: str, size: int, y: int, s: str, x: int = 72) -> str:
    """One line of text at x, y, in F1 (Helvetica) or F2 (Helvetica-Bold), escaped."""
    s = s.replace("\\", "\\\\").replace("(", "\\(").replace(")", "\\)")
    return f"/{font} {size} Tf 1 0 0 1 {x} {y} Tm ({s}) Tj"


COVER = [
    at("F2", 20, 760, "Northwind Housing Agency"),
    at("F1", 14, 731, "Policy evidence pack"),
    at("F1", 11, 688, "Period: the seeded week"),
    at("F1", 11, 668, "Prepared by: Auro, for the Northwind privacy officer"),
    at("F1", 11, 628, "Northwind Housing Agency is fictional. Its figures are the Auro demo's."),
    at("F1", 9, 40, FOOTER.format(1)),
]
FIGURES = [
    at("F2", 14, 760, "1. Decisions in the period"),
    *[at("F2", 11, 717, h, x) for x, h in zip(COLUMNS, HEADER, strict=True)],
    *[
        at("F1", 11, 697 - 20 * i, str(v), x)
        for i, row in enumerate(DECISIONS)
        for x, v in zip(COLUMNS, row, strict=True)
    ],
    at("F1", 11, 627, "Illustrative: Live hook and Activity check aren't live in this deployment."),
    at("F1", 11, 567, "Every decision names its rule and policy version. The log holds"),
    at("F1", 11, 547, "metadata only: no prompt, payload or personal information."),
    at("F2", 14, 497, "2. Approvals"),
    at("F1", 11, 454, "Approvals requested: 7. Approved: 5. Denied: 1. Pending: 1."),
    at("F1", 9, 40, FOOTER.format(2)),
]


def build() -> bytes:
    # Objects 1 to 4 are the catalog, the page tree and the two fonts. Each page then
    # takes two, its content stream and the page, and the info dictionary comes last.
    objects = [
        "<< /Type /Catalog /Pages 2 0 R >>",
        "<< /Type /Pages /Kids [6 0 R 8 0 R] /Count 2 >>",
        "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
        "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica-Bold >>",
    ]
    for i, page in enumerate([COVER, FIGURES]):
        s = "BT\n" + "\n".join(page) + "\nET\n"
        objects.append(f"<< /Length {len(s.encode('latin-1'))} >>\nstream\n{s}endstream")
        objects.append(
            f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents {5 + 2 * i} 0 R "
            "/Resources << /Font << /F1 3 0 R /F2 4 0 R >> >> >>"
        )
    objects.append(
        "<< /Title (Northwind Housing Agency: policy evidence pack) /Producer (Auro demo) >>"
    )
    out = bytearray(b"%PDF-1.4\n")
    offsets = []
    for n, body in enumerate(objects, start=1):
        offsets.append(len(out))
        out += f"{n} 0 obj\n{body}\nendobj\n".encode("latin-1")
    xref, size = len(out), len(objects) + 1
    out += f"xref\n0 {size}\n0000000000 65535 f \n".encode("latin-1")
    out += "".join(f"{o:010d} 00000 n \n" for o in offsets).encode("latin-1")
    trailer = f"trailer\n<< /Size {size} /Root 1 0 R /Info {size - 1} 0 R >>\n"
    out += f"{trailer}startxref\n{xref}\n%%EOF\n".encode("latin-1")
    return bytes(out)


if __name__ == "__main__":
    pdf = build()
    OUT.write_bytes(pdf)
    print(f"{OUT.name}: {hashlib.sha256(pdf).hexdigest()}")
