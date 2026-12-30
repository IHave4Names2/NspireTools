#!/usr/bin/env python3
"""Draws the pictures of art.go again: one 48 x 48 PNG for each game, named after it."""
import os, re, sys
os.chdir(os.path.dirname(os.path.abspath(__file__))); sys.dont_write_bytecode = True
import a1, a2
for m in (a1, a2):
    for n, f in m.A.items():
        f().save(re.sub(r"[^A-Za-z0-9 ._-]", "", n) + ".png", optimize=True)
