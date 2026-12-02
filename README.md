# vibepilled and slopbased

This is a patching repository for software which I vibe patches and changes on
top of. It's helpful to make updates much simpler, while retaining the ability
to not have to maintain a full fork.

## Design

There is one directory per software patched, full of ordered patch files. The
`.patch` files are applied as Git commits on top of the pinned commit. The other
files are executed (if possible), such that they can do a change; any residual
changes are committed with the name of the file.

Each software thus entails a structure like:

```
software-name/
  metadata.toml                 Information about the repository (e.g. upstream repo, branch, current commit)
  patches/
    0001-add-PKGBUILD.patch     A git commit to apply
    0002-delete-docker.sh       A script to run & commit
  src/                          The patched source code. Gitignored.
```

There is also some tooling in `scripts/`.

## Patched software

- [sone](https://github.com/lullabyX/sone): a Linux TIDAL client.
