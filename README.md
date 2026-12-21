# soundx

A standard-library-only Go converter from SampleOne `.soundx` packages to Impact packages.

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
- Supports single-key zones with matching root/trigger keys and multiple velocity layers per pad.
- Preserves exact tuning, loop-point and gain text after validation.
- Repairs ordinary overlapping velocity ranges at their midpoint, with warnings.
- Places common explicit gain on the pad Layer; retains mixed/partial gains on individual Zones, with a playback-verification warning.
- Applies explicit Impact defaults, not SampleOne effects/envelopes or global parameters.

**Studio One/Impact playback is not certified.** In particular, mixed zone gains, looping, tuning and choke-group behavior still need in-DAW checks. See [findings.md](findings.md) for the evidence, limitations, decisions and verification results.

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

**The entire `examples/` directory is optional** for building, running and testing. Nothing in production reads or embeds it. Keep the package-local `testdata/` folders to run tests: they contain small, independent XML regression references. Sample payloads and ZIP fixtures are generated during tests; real recordings are not required. Production defaults live in `internal/converter/defaults.go` and do not depend on testdata.

Builds and tests have also been verified in a temporary project copy containing no examples.
