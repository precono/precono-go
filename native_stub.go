//go:build !cgo || (darwin && !amd64 && !arm64) || (linux && !amd64 && !arm64) || (windows && !amd64) || (!darwin && !linux && !windows)

package precono

const nativeCoreSupported = false

func nativeCoreSchemaVersion() (string, bool)                 { return "", false }
func nativeValidate(string, string) ([]ValidationError, bool) { return nil, false }
func nativeValidateProfile(string) ([]ValidationError, bool)  { return nil, false }
func nativeValidateWithRegistry(string, string, string, bool) ([]ValidationError, bool) {
	return nil, false
}
func nativeCanonicalJSON(string) (string, bool) { return "", false }
func nativeCanonicalValue(any) (string, bool)   { return "", false }
