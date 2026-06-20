# containermenu

A tiny macOS menubar app to keep track of containers launched
with [Apple's container](https://github.com/apple/container).

The menu bar icon shows the number of running containers.
The menu lists them and allows you to stop them.

Currently it queries `container` every 5 seconds by launching
`container ls`.
