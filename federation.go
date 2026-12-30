package precono

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var semverRe = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)$`)

type minorPair struct {
	major int
	minor int
}

func minorPairs(versions []string) []minorPair {
	seen := map[minorPair]bool{}
	pairs := []minorPair{}
	for _, version := range versions {
		match := semverRe.FindStringSubmatch(version)
		if match == nil {
			continue
		}
		major, err1 := strconv.Atoi(match[1])
		minor, err2 := strconv.Atoi(match[2])
		if err1 != nil || err2 != nil {
			continue
		}
		pair := minorPair{major: major, minor: minor}
		if !seen[pair] {
			seen[pair] = true
			pairs = append(pairs, pair)
		}
	}
	return pairs
}

// NegotiateSchema returns the highest common <major>.<minor> between the
// offered and supported schema-version arrays, compared numerically. Malformed
// entries are ignored. The boolean result is false when no version overlaps.
func NegotiateSchema(offered, supported []string) (string, bool) {
	offeredPairs := minorPairs(offered)
	if len(offeredPairs) == 0 {
		return "", false
	}
	offeredSet := map[minorPair]bool{}
	for _, pair := range offeredPairs {
		offeredSet[pair] = true
	}
	var best *minorPair
	for _, pair := range minorPairs(supported) {
		if !offeredSet[pair] {
			continue
		}
		if best == nil || pair.major > best.major || (pair.major == best.major && pair.minor > best.minor) {
			copied := pair
			best = &copied
		}
	}
	if best == nil {
		return "", false
	}
	return fmt.Sprintf("%d.%d", best.major, best.minor), true
}

// ProfileTrust reports the trust status of a profile fragment against pinned
// digests and a revoked key list. The precedence is exactly: unsigned,
// revoked, unknown_key, digest_mismatch, trusted.
func ProfileTrust(profile map[string]any, trustedKeys map[string]string, revokedKeyids []string) (string, error) {
	signature, ok := profile["signature"].(map[string]any)
	if !ok {
		return "unsigned", nil
	}
	keyid, _ := mapString(signature, "keyid")
	for _, revoked := range revokedKeyids {
		if revoked == keyid {
			return "revoked", nil
		}
	}
	expected, trusted := trustedKeys[keyid]
	if !trusted {
		return "unknown_key", nil
	}
	digest, err := ProfileDigest(profile)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(expected, digest) {
		return "trusted", nil
	}
	return "digest_mismatch", nil
}
