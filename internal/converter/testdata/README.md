# Reference data (tests only)

These files are independent regression expectations, not runtime templates.
Production code never reads or embeds this directory.

- `sampleone.xml` and `metainfo.xml`: original nine-zone SampleOne example,
  with whitespace compacted.
- `impact-reference.xml`: original Impact program attributes, its complete
  nine-zone populated pad, and representative empty pads for both observed
  choke-group defaults. Tests expand the empty-pad references to all 128 slots
  independently of the production constructors.
- `impact-metainfo.xml`: original Impact metadata (whitespace compacted).
- `parameters.xml`: original Impact parameters, byte-for-byte including BOM.
- `impact-gain.xml`: the Layer gain and pad attributes observed in the
  C1_Gain_negative export; unrelated sample assignments omitted.

Tests generate tiny opaque sample bytes and temporary ZIPs/directories. The
converter does not decode audio, so actual FLAC recordings are unnecessary for
copy-integrity checks. Synthetic TIMPANI-style multi-key tests preserve the
151-zone/13-key layout and shared-gain behavior; mixed-gain cases retain the
reported DANCE1 numeric values. No test depends on the user's examples folder.
