# Changelog

## v0.1.3

Fix lossless VP8L compatibility with standard WebP decoders. Older versions could
produce files rejected by libwebp or files that decoded with changed pixels.
Level 0 also affected images with small palettes.

- Preserve length and color-cache symbols above 255 in Huffman tree headers.
- Keep length-limited Huffman trees complete, including code-length trees.
- Correct spatial distance codes and predictor edge and tie behavior.
- Write cross-color multipliers in the VP8L channel order.
- Pack small-palette indices and use the correct encoded row width.
- Correct the internal test decoder and add exact pixel checks against libwebp
  at every compression level, including alpha and odd-sized palettes.
- Require external compatibility checks in CI while compiling with CGo disabled.

The public API and dependency-free pure Go implementation are unchanged.
