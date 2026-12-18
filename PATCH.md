# github.com/klauspost/compress with zstd decode tables kept on the decoder

This repository (`github.com/fulminate-io/compress`) is a patched fork of
`github.com/klauspost/compress` at `v1.20.2` with `PATCH.diff` applied. Its
`go.mod` keeps `module github.com/klauspost/compress` so consumers can pull it
via a `replace` directive:

```go
replace github.com/klauspost/compress => github.com/fulminate-io/compress v1.20.2-fulminate.1
```

`PATCH.diff`, made with `git diff` against the pristine `v1.20.2` module,
changes package `zstd` only:

- `history.go`: `history` gains `spareHuff` and `spareFSE`. `history.reset`,
  which runs at the start of every frame, moves the frame's sequence tables
  (`fseDecoder`, predefined ones excepted) to `spareFSE`, and
  `freeHuffDecoder` moves the literal table (`huff0.Scratch`) to `spareHuff`;
  a dictionary's literal table stays where upstream leaves it. `takeFSE`
  returns a spare sequence table, or a new one when there is none.
- `blockdec.go`: `decodeLiterals` takes `spareHuff`, or makes a new table when
  there is none; `prepareSequences` takes its tables with `takeFSE`, and a
  table a predefined mode replaces goes to `spareFSE`. `huffDecoderPool` and
  `fseDecoderPool` are removed: nothing puts a table into them any more.
- `seqdec.go`: `sequenceDecs.freeDecoders`, which put the sequence tables into
  `fseDecoderPool` and which `history.reset` called, is removed.
- `decoder.go`: the concurrent stream decoder (`startStreamDecoder`) decodes
  literals and sequences with two histories kept on the `Decoder`
  (`streamHist`, made by its first stream) instead of two goroutine-local
  ones, so the tables they keep serve the next stream; the sequence
  goroutine resets its history before it closes its output channel.
- `decoder_test.go`: the comment of `TestDecoderHuffWeightsTableLog` names the
  spare literal table where it named `huffDecoderPool`.
- `frame_tables_isolation_test.go` (new): a frame whose first block reuses a
  Huffman table (treeless literals) or sequence tables (repeat mode) fails to
  decode right after a frame that built those tables, through `DecodeAll`
  and a stream at concurrency 1 and 4.

Why: upstream resets a decoder's history at every frame, handing the frame's
tables to two package-level `sync.Pool`s, and takes them back from the pools in
the same decode. A garbage collection empties a pool's per-processor array, so
the first `Put` or `Get` after each collection allocates it again, and a second
collection frees the tables a pool held. With `PATCH.diff`, each history keeps
its own tables, at most one literal table and three sequence tables, so decodes
after a collection allocate what they allocate warm.

To take a newer upstream version: replace every file here except `.github/`,
`PATCH.diff`, and `PATCH.md` with that upstream version's files, apply
`PATCH.diff` (`patch -p1`), run `go test ./zstd`, and tag a new
`v<upstream>-fulminate.<n>` release.

External pull requests and issues are not accepted on this repository.
