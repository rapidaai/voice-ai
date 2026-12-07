from app.core.rag.extractor.documents.pdf_extractor import PdfExtractor


class UnstructuredPDFExtractor(PdfExtractor):
    """Preserve the former extractor path without the local ML runtime."""
