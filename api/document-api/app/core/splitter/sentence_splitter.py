"""
Copyright (c) 2023-2025 RapidaAI
Author: Prashant Srivastav <prashant@rapida.ai>

Licensed under GPL-2.0 with Rapida Additional Terms.
See LICENSE.md for details or contact sales@rapida.ai for commercial use.
"""

from typing import List
import regex
import nltk
from app.core.splitter.base_splitter import BaseSplitter
from app.nlp import get_en_core_web_sm


class SentenceRegexSplitter(BaseSplitter):
    """
    Enhanced regex pattern to split a given text into sentences more accurately.

    The enhanced regex pattern includes handling for:
    - Direct speech and quotations.
    - Abbreviations, initials, and acronyms.
    - Decimal numbers and dates.
    - Ellipses and other punctuation marks used in informal text.
    - Removing control characters and format characters.
    """

    regex_pattern = r"""
        # Negative lookbehind for word boundary, word char, dot, word char
        (?<!\b\w\.\w.)
        # Negative lookbehind for single uppercase initials like "A."
        (?<!\b[A-Z][a-z]\.)
        # Negative lookbehind for abbreviations like "U.S."
        (?<!\b[A-Z]\.)
        # Negative lookbehind for abbreviations with uppercase letters and dots
        (?<!\b\p{Lu}\.\p{Lu}.)
        # Negative lookbehind for numbers, to avoid splitting decimals
        (?<!\b\p{N}\.)
        # Positive lookbehind for punctuation followed by whitespace
        (?<=\.|\?|!|:|\.\.\.)\s+
        # Positive lookahead for uppercase letter or opening quote at word boundary
        (?="?(?=[A-Z])|"\b)
        # OR
        |
        # Splits after punctuation that follows closing punctuation, followed by
        # whitespace
        (?<=[\"\'\]\)\}][\.!?])\s+(?=[\"\'\(A-Z])
        # OR
        |
        # Splits after punctuation if not preceded by a period
        (?<=[^\.][\.!?])\s+(?=[A-Z])
        # OR
        |
        # Handles splitting after ellipses
        (?<=\.\.\.)\s+(?=[A-Z])
        # OR
        |
        # Matches and removes control characters and format characters
        [\p{Cc}\p{Cf}]+
    """

    def __call__(self, doc: str) -> List[str]:
        sentences = regex.split(self.regex_pattern, doc, flags=regex.VERBOSE)
        sentences = [sentence.strip() for sentence in sentences if sentence.strip()]
        return sentences


class SpacySentenceSplitter(BaseSplitter):
    def __call__(self, doc: str) -> List[str]:
        doc = get_en_core_web_sm()(doc)
        return [sent.text for sent in doc.sents]


class NLTKSetneceSplitter(BaseSplitter):
    def __call__(self, doc: str) -> List[str]:
        # Process the input document with the NLP model from NLTK
        # The `nlp` function tokenizes the text and identifies sentence boundaries
        return nltk.sent_tokenize(doc)

        # Note: Ensure that `nlp` is defined (e.g., through `nltk.data.load`) before calling this method.
