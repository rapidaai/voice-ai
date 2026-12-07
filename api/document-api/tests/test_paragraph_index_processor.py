import asyncio
import threading
import unittest
from types import SimpleNamespace
from unittest.mock import Mock, patch

from app.core.chunkers import Chunk
from app.core.rag.index_processor.processor import paragraph_index_processor
from app.core.rag.models.document import Document


class TestParagraphIndexProcessor(unittest.TestCase):
    def test_chunking_runs_off_event_loop_thread(self):
        chunk_threads = []

        def chunk(docs):
            chunk_threads.append(threading.get_ident())
            return [[Chunk(splits=[docs[0]])]]

        processor = paragraph_index_processor.ParagraphIndexProcessor.__new__(
            paragraph_index_processor.ParagraphIndexProcessor
        )
        processor.cfg = SimpleNamespace(chunking_technique=object(), transformers=[])
        knowledge_document = SimpleNamespace(
            id="document-id",
            knowledge_id="knowledge-id",
            project_id="project-id",
            organization_id="organization-id",
        )
        factory = Mock()
        factory.return_value.get.return_value = chunk

        with patch.object(paragraph_index_processor, "ChunkerFactory", factory), patch.object(
            paragraph_index_processor, "initialize_transformers", return_value=[]
        ):
            documents = asyncio.run(
                processor.transform(
                    knowledge_document,
                    [Document(page_content="Sentence one. Sentence two.")],
                )
            )

        self.assertEqual(len(documents), 1)
        self.assertNotEqual(chunk_threads, [threading.get_ident()])


if __name__ == "__main__":
    unittest.main()
