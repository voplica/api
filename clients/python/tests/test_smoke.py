"""unittest: smoke.py, which the workflow runs against the version that PyPI has, on the installed package here. It keeps a list of
files of its own, because the workflow copies it alone: a module that joins the package and not that list is found before
the version is published and not after it."""
import contextlib
import importlib.metadata
import io
import os
import unittest

import smoke
import support


class Smoke(unittest.TestCase):
    def setUp(self):
        try:
            self.version = importlib.metadata.version("voplica-api")
        except importlib.metadata.PackageNotFoundError:
            if os.environ.get("VOPLICA_API_VERSION"):  # the workflow, which tests the installed wheel
                raise
            self.skipTest("voplica-api is not installed: the suite runs on the generated tree")

    def test_the_installed_package_passes(self):
        said = io.StringIO()
        with contextlib.redirect_stdout(said):
            smoke.main(self.version, support.PROTO_DIR)
        self.assertIn(f"voplica-api {self.version}: {len(support.proto_files())} protos", said.getvalue())


if __name__ == "__main__":
    unittest.main()
