#!/usr/bin/env bash
# Build the Rust Precono core C ABI static libraries shipped in native/lib/.
#
# Usage:
#   scripts/build-native.sh [goos_goarch ...]
#
# Without arguments builds the five supported platforms:
#   darwin_amd64 darwin_arm64 linux_amd64 linux_arm64 windows_amd64
#
# Requires a Rust toolchain with the target installed, plus LLVM's llvm-ar and
# llvm-objcopy (used to strip debug/bitcode sections from archive members).
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cargo="${CARGO:-cargo}"
manifest="$repo_root/native/rust/Cargo.toml"

declare -A targets=(
  [darwin_amd64]=x86_64-apple-darwin
  [darwin_arm64]=aarch64-apple-darwin
  [linux_amd64]=x86_64-unknown-linux-gnu
  [linux_arm64]=aarch64-unknown-linux-gnu
  [windows_amd64]=x86_64-pc-windows-gnu
)
declare -A archive_formats=(
  [darwin_amd64]=darwin
  [darwin_arm64]=darwin
  [linux_amd64]=gnu
  [linux_arm64]=gnu
  [windows_amd64]=gnu
)

if [[ $# -eq 0 ]]; then
  platforms=(darwin_amd64 darwin_arm64 linux_amd64 linux_arm64 windows_amd64)
else
  platforms=("$@")
fi

if [[ ! -f "$manifest" ]]; then
  echo "native Rust crate not found at $manifest" >&2
  exit 1
fi

find_tool() {
  local name="$1"
  if command -v "$name" >/dev/null 2>&1; then
    command -v "$name"
    return
  fi
  for candidate in "/opt/homebrew/opt/llvm/bin/$name" "/usr/lib/llvm/bin/$name"; do
    if [[ -x "$candidate" ]]; then
      echo "$candidate"
      return
    fi
  done
  echo "required tool not found: $name (install LLVM)" >&2
  exit 1
}

llvm_ar="${LLVM_AR:-$(find_tool llvm-ar)}"
llvm_objcopy="${LLVM_OBJCOPY:-$(find_tool llvm-objcopy)}"

for platform in "${platforms[@]}"; do
  rust_target="${targets[$platform]:-}"
  if [[ -z "$rust_target" ]]; then
    echo "unknown platform: $platform" >&2
    exit 1
  fi
  echo "building precono-ffi for $platform ($rust_target)"
  CARGO_PROFILE_RELEASE_LTO=false \
  CARGO_PROFILE_RELEASE_OPT_LEVEL=s \
  CARGO_PROFILE_RELEASE_PANIC=abort \
  CARGO_PROFILE_RELEASE_CODEGEN_UNITS=16 \
  CARGO_PROFILE_RELEASE_STRIP=symbols \
    "$cargo" build --release --locked --manifest-path "$manifest" --target "$rust_target"

  tmp="$(mktemp -d)"
  mkdir -p "$tmp/raw" "$tmp/stripped"
  (cd "$tmp/raw" && "$llvm_ar" x "$repo_root/native/rust/target/$rust_target/release/libprecono_ffi.a")
  while IFS= read -r -d '' obj; do
    name="$(basename "$obj")"
    stripped="$tmp/stripped/$name"
    if ! "$llvm_objcopy" --strip-debug \
      --remove-section='__LLVM,__bitcode' \
      --remove-section='__LLVM,__cmdline' \
      --remove-section=.llvmbc \
      --remove-section=.llvmcmd \
      --remove-section=.drectve \
      "$obj" "$stripped" 2>/dev/null; then
      cp "$obj" "$stripped"
    fi
  done < <(find "$tmp/raw" -maxdepth 1 -type f \( -name '*.o' -o -name '*.obj' \) -print0 | sort -z)

  mkdir -p "$repo_root/native/lib/$platform"
  out="$repo_root/native/lib/$platform/libprecono_ffi.a"
  rm -f "$out"
  (cd "$tmp/stripped" && "$llvm_ar" --format="${archive_formats[$platform]}" rcs "$out" *)
  rm -rf "$tmp"
  ls -lh "$out"
done

(cd "$repo_root/native/lib" && find . -name libprecono_ffi.a -print0 | sort -z | xargs -0 sha256sum > SHA256SUMS)
cat "$repo_root/native/lib/SHA256SUMS"
