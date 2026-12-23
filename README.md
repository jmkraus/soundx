# soundx

A standard-library-only Go converter from SampleOne `.soundx` packages to Impact packages.

This tool was originally created to bring Battery 3 kits into Impact XT using the following workflow:

1. Convert Battery 3 kit files (`.kt3`) to Multisample format with [ConvertWithMoss](https://github.com/git-moss/ConvertWithMoss).
2. Import the Multisample files into SampleOne and save them as `.soundx` packages.
3. Use `soundx` to convert the SampleOne packages to Impact XT packages.

SampleOne serves as an intermediate format because its `.soundx` structure is similar to Impact XT's.

## Build and use

The module declares Go `1.27.5`.

```sh
go build -o soundx .
./soundx -in "My Kit.soundx"
# Creates My Kit_Impact.soundx

# Or run directly, with an explicit output path:
go run . -in "My Kit.soundx" -out "My Impact Kit.soundx"
```

Input can be a ZIP `.soundx` package or an unpacked directory. A `.soundx` output suffix selects ZIP output; other output names select directories. Omit `-out` to insert `_Impact` before the input file's suffix, or append it to an input directory's name. Output must not already exist, and its parent directory must exist.

Use `go run . -h` for flags. `-ignore-zone-gain` is retained as a deprecated no-op; gains are always preserved.

## Conversion policy

- Copies referenced sample bytes unchanged; generates a fresh package ID.
- Supports single-key zones and key ranges. Ranges collapse to one trigger key at `ceil((lowKey + highKey) / 2)`; multiple velocity layers per pad are supported.
- Calculates Layer `wave/transpose` as `triggerKey - rootNote` semitones, preserving existing parameter offsets and keeping Zone `fixPitch="0"`. Each pitch adjustment or range collapse is reported as a `Hint:`.
- Rejects reversed key ranges and pads whose zones require different transpose offsets, including a mix of zero and nonzero offsets. A pad can have only one shared Layer transpose.
- Preserves exact tuning, loop-point and gain text after validation.
- Repairs ordinary overlapping velocity ranges at their midpoint, with warnings.
- Places common explicit gain on the pad Layer; retains mixed/partial gains on individual Zones, with a playback-verification warning.
- Applies explicit Impact defaults, not SampleOne effects/envelopes or global parameters.

**Studio One/Impact playback is not certified.** In particular, root-note pitch mapping, mixed zone gains, looping, tuning and choke-group behavior still need in-DAW checks.

## Layout

```text
main.go                 Thin process entry point
internal/cli/           Flags, output naming and messages
internal/soundx/        Generic XML and archive/directory I/O
internal/converter/     SampleOne validation, Impact defaults and conversion
```

The dependency direction is CLI → converter/soundx, converter → soundx. Conversion produces documents and validated sample paths; archive writing handles storage and streams samples separately.

## Tests and reference data

```sh
go test ./...
go test -race -cover ./...
go vet ./...
```

The package-local `testdata/` folders contain small, independent XML regression references. Sample payloads and ZIP fixtures are generated during tests; real recordings are not required. Production defaults live in `internal/converter/defaults.go` and do not depend on testdata.
