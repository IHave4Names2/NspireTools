# Helping out

**The most useful thing: try it on a real calculator** and open an issue about what happened, good or bad. Say which model, which OS version and which Ndless version.

## Changing the code
1. Fork the repository and make a branch.
2. Change something. `docs/HOW-IT-WORKS.md` explains which file does what.
3. Run `gofmt -l .`, `go vet .` and `go test .` (the tests take a few minutes).
4. Open a pull request that says what changed and how you tried it.

The app has no dependencies besides Go itself. Please keep it that way.
If you change something in `runner/`, also run `python3 runner/build.py` (needs clang and lld) and include the new `.bin` files.

## Please do not add
- Games, ROMs, operating systems or keys that belong to someone else
- Ways around the protection of documents or around exam modes

## Making a release
1. Raise `version` in `update.go` and the four version numbers in `res/app.rc`, then rebuild the resource file:
   `cd res && llvm-rc /fo app.res app.rc && llvm-cvtres /machine:x64 /out:../rsrc_windows_amd64.syso app.res`
2. Add the changes to `CHANGELOG.md`.
3. On GitHub: Releases, Draft a new release, and type a new tag such as `v2.17.1`. After you publish, `NspireTools-v2.17.1.exe` and `NspireTools-v2.17.1-linux.tar.gz` are built and attached by themselves within a few minutes.
