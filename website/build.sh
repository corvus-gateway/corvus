#!/bin/sh
# Builds the whole site into site/:
#   /          product homepage (landing/), Korean at /ko/
#   /docs/     English docs (mkdocs.yml), Korean at /ko/docs/, Simplified Chinese at /zh/docs/
# plus redirect stubs at the docs' former addresses (/getting-started/install/ → /docs/…).
set -e
cd "$(dirname "$0")"
python tools/check_pages.py
rm -rf ../site
mkdocs build --strict -f mkdocs.yml
mkdocs build --strict -f mkdocs.ko.yml
mkdocs build --strict -f mkdocs.zh.yml
python landing/build.py
python tools/redirects.py
