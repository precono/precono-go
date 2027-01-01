# Native Rust core for Go

`native/rust/` is a small `staticlib`-only crate (`precono-ffi`) that exposes the
Rust `precono` core (published crate `0.1.8`, with `serde_json`'s
`float_roundtrip` feature) through the C ABI declared in
`native/include/precono.h`. It implements the same JSON-envelope functions used
by the GitHub `precono-rs` `ffi` crate: `precono_validate`,
`precono_validate_profile`, `precono_validate_with_registry`,
`precono_canonical_json`, schema inspection helpers and `precono_string_free`.

`native/lib/<goos>_<goarch>/libprecono_ffi.a` are prebuilt static archives for
the platforms wired in `native.go`:

| Platform | Rust target |
|---|---|
| `darwin_amd64` | `x86_64-apple-darwin` |
| `darwin_arm64` | `aarch64-apple-darwin` |
| `linux_amd64` | `x86_64-unknown-linux-gnu` |
| `linux_arm64` | `aarch64-unknown-linux-gnu` |
| `windows_amd64` | `x86_64-pc-windows-gnu` |

Rebuild them on a machine with the Rust targets, `llvm-ar` and `llvm-objcopy`:

```sh
scripts/build-native.sh
```

The script builds the crate with `opt-level=s`, `panic=abort`, and
`codegen-units=16`, strips debug, LLVM bitcode and MinGW `.drectve` sections from the
archive members with `llvm-objcopy`, and repacks them with `llvm-ar` (darwin or gnu
format per platform). `native/lib/SHA256SUMS` records the checksums of the
bundled archives.
