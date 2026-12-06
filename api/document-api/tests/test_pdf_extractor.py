import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import pypdfium2
import yaml
from PIL import Image, ImageDraw

from app.core.rag.extractor.documents.pdf_extractor import PdfExtractor
from app.core.rag.extractor.documents.unstructured.unstructured_pdf_extractor import (
    UnstructuredPDFExtractor,
)


class TestPDFExtractor(unittest.TestCase):
    @staticmethod
    def write_text_pdf(path: Path, text: str) -> None:
        stream = f"BT /F1 12 Tf 72 72 Td ({text}) Tj ET".encode()
        objects = [
            b"<< /Type /Catalog /Pages 2 0 R >>",
            b"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
            b"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 200 200] "
            b"/Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
            b"<< /Length %d >>\nstream\n" % len(stream) + stream + b"\nendstream",
            b"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>",
        ]
        pdf = bytearray(b"%PDF-1.4\n")
        offsets = [0]
        for number, obj in enumerate(objects, 1):
            offsets.append(len(pdf))
            pdf.extend(f"{number} 0 obj\n".encode())
            pdf.extend(obj)
            pdf.extend(b"\nendobj\n")
        xref = len(pdf)
        pdf.extend(f"xref\n0 {len(objects) + 1}\n".encode())
        pdf.extend(b"0000000000 65535 f \n")
        for offset in offsets[1:]:
            pdf.extend(f"{offset:010d} 00000 n \n".encode())
        pdf.extend(
            f"trailer\n<< /Size {len(objects) + 1} /Root 1 0 R >>\n"
            f"startxref\n{xref}\n%%EOF\n".encode()
        )
        path.write_bytes(pdf)

    def test_compatibility_extractor_does_not_require_local_ml_inference(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "document.pdf"
            self.write_text_pdf(path, "Known text")

            with patch.dict(sys.modules, {"unstructured_inference": None}):
                documents = UnstructuredPDFExtractor(str(path)).extract()

        self.assertEqual(len(documents), 1)
        self.assertEqual(documents[0].page_content, "Known text")
        self.assertEqual(documents[0].metadata["page"], 0)

    def test_rejects_image_only_pdf_without_text_layer(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "scan.pdf"
            image = Image.new("RGB", (200, 100), "white")
            ImageDraw.Draw(image).text((10, 10), "Scanned text", fill="black")
            image.save(path, "PDF")

            for extractor in (PdfExtractor, UnstructuredPDFExtractor):
                with self.subTest(extractor=extractor.__name__), self.assertRaisesRegex(
                    ValueError, "no extractable text"
                ):
                    extractor(str(path)).extract()

    def test_invalid_pdf_error_propagates(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "invalid.pdf"
            path.write_bytes(b"not a PDF")

            with self.assertRaises(pypdfium2.PdfiumError):
                PdfExtractor(str(path)).extract()

    def test_default_config_selects_non_ml_pdf_extractor(self):
        config_path = Path(__file__).parents[3] / "docker/document-api/config.yaml"
        config = yaml.safe_load(config_path.read_text())
        pdf_config = next(
            item
            for item in config["knowledge_extractor_config"]["file_extensions"]
            if item["extension"] == ".pdf"
        )

        self.assertEqual(
            pdf_config["extractor"],
            "app.core.rag.extractor.documents.pdf_extractor.PdfExtractor",
        )


if __name__ == "__main__":
    unittest.main()
