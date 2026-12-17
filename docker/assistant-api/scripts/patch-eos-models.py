"""Rewrite downloaded end-of-speech ONNX models so the bundled ONNX Runtime loads them.

LiveKit turn-detector models declare opset imports for domains their graphs never
use; those imports are dropped. The Pipecat Smart Turn model is additionally
pinned to IR version 9 so ONNX Runtime 1.16 can load it. Both edits are
idempotent, so running this script on an already-patched model is safe.
"""

import argparse

import onnx


def _drop_unused_opset_imports(model):
    used_domains = {node.domain for node in model.graph.node}
    imports = [item for item in model.opset_import if not item.domain or item.domain in used_domains]
    del model.opset_import[:]
    model.opset_import.extend(imports)


def _patch_model(path, ir_version=None):
    model = onnx.load(path)
    if ir_version is not None:
        model.ir_version = ir_version
    _drop_unused_opset_imports(model)
    onnx.save(model, path)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--livekit", action="append", default=[], help="LiveKit turn-detector model to patch")
    parser.add_argument("--pipecat", action="append", default=[], help="Pipecat Smart Turn model to patch")
    arguments = parser.parse_args()
    if not arguments.livekit and not arguments.pipecat:
        parser.error("no models given")
    for path in arguments.livekit:
        _patch_model(path)
    for path in arguments.pipecat:
        _patch_model(path, ir_version=9)


if __name__ == "__main__":
    main()
