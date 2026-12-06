import sys
import tempfile
import unittest
from pathlib import Path
from unittest.mock import patch

import yaml
from pypdf import PdfWriter

from app.core.rag.extractor.documents.unstructured.unstructured_pdf_extractor import (
    UnstructuredPDFExtractor,
)


class TestPDFExtractor(unittest.TestCase):
    def test_compatibility_extractor_does_not_require_local_ml_inference(self):
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "document.pdf"
            writer = PdfWriter()
            writer.add_blank_page(width=72, height=72)
            with path.open("wb") as output:
                writer.write(output)

            with patch.dict(sys.modules, {"unstructured_inference": None}):
                documents = UnstructuredPDFExtractor(str(path)).extract()

        self.assertEqual(len(documents), 1)
        self.assertEqual(documents[0].metadata["page"], 0)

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
