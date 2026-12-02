# vibepilled and slopbased

This is a patching repository for software which I vibe patches and changes on
top of. It's helpful to make updates much simpler, while retaining the ability
to not have to maintain a full fork.

## Design

Each patched project has its own directory. `vibectl apply` checks out the
pinned commit and applies files in `patches/` in filename order. It applies
`.patch` files with `git am` and runs other executable files from the checkout.
If a script leaves changes, they are committed using the script's filename
as the commit message. Other files are skipped.

Each software thus entails a structure like:

```
software-name/
  metadata.toml                 Upstream URL, branch, commit SHA, and build command
  patches/
    0001-add-PKGBUILD.patch     A git commit to apply
    0002-delete-docker.sh       A script to run & commit
  src/                          The patched source code. Gitignored.
```

See the `vibectl` script for help in how to use the repository's tooling.
