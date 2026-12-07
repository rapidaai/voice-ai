"""
Copyright (c) 2023-2025 RapidaAI
Author: Prashant Srivastav <prashant@rapida.ai>

Licensed under GPL-2.0 with Rapida Additional Terms.
See LICENSE.md for details or contact sales@rapida.ai for commercial use.
"""
from __future__ import annotations

from threading import Lock
from typing import TYPE_CHECKING

import spacy

if TYPE_CHECKING:
    from spacy.language import Language

_model_load_lock = Lock()
_en_core_web_sm: Language | None = None


def get_en_core_web_sm() -> Language:
    """Load the small English pipeline when a caller first needs it."""
    global _en_core_web_sm
    if _en_core_web_sm is None:
        with _model_load_lock:
            if _en_core_web_sm is None:
                _en_core_web_sm = spacy.load("en_core_web_sm")
    return _en_core_web_sm
