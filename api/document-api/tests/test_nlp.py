import importlib
import sys
import time
import types
import unittest
from concurrent.futures import ThreadPoolExecutor
from unittest.mock import Mock, patch

import app


class TestModelLoading(unittest.TestCase):
    def setUp(self):
        self.original_nlp = sys.modules.pop("app.nlp", None)
        self.had_parent_nlp = hasattr(app, "nlp")
        self.original_parent_nlp = getattr(app, "nlp", None)
        if self.had_parent_nlp:
            del app.nlp

    def tearDown(self):
        sys.modules.pop("app.nlp", None)
        if hasattr(app, "nlp"):
            del app.nlp
        if self.original_nlp is not None:
            sys.modules["app.nlp"] = self.original_nlp
        if self.had_parent_nlp:
            app.nlp = self.original_parent_nlp

    def test_model_loads_lazily_without_local_ml_dependencies(self):
        spacy = types.ModuleType("spacy")
        spacy.load = Mock(side_effect=lambda name: f"model:{name}")

        with patch.dict(
            sys.modules,
            {"spacy": spacy, "torch": None},
        ):
            nlp = importlib.import_module("app.nlp")

            spacy.load.assert_not_called()
            self.assertEqual(nlp.get_en_core_web_sm(), "model:en_core_web_sm")
            self.assertEqual(nlp.get_en_core_web_sm(), "model:en_core_web_sm")

        self.assertEqual(
            spacy.load.call_args_list,
            [unittest.mock.call("en_core_web_sm")],
        )

    def test_concurrent_first_use_loads_one_model(self):
        model = object()

        def load_model(_name):
            time.sleep(0.02)
            return model

        spacy = types.ModuleType("spacy")
        spacy.load = Mock(side_effect=load_model)
        with patch.dict(sys.modules, {"spacy": spacy, "torch": None}):
            nlp = importlib.import_module("app.nlp")
            with ThreadPoolExecutor(max_workers=8) as executor:
                loaded_models = list(
                    executor.map(lambda _: nlp.get_en_core_web_sm(), range(8))
                )

        self.assertEqual(spacy.load.call_count, 1)
        self.assertTrue(all(loaded is model for loaded in loaded_models))

if __name__ == "__main__":
    unittest.main()
