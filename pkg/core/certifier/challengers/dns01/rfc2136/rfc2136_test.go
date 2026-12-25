package rfc2136

import (
	"strings"
	"testing"
)

func TestTSIGPair(t *testing.T) {
	for _, tc := range []struct {
		alg, key, secret string
		invalid          bool
	}{
		{"", "key", "", true}, {"", "", "secret", true}, {"", "", "", false}, {"", "key", "c2VjcmV0", false}, {TSIG_ALGORITHM_GSS, "key", "", false},
	} {
		_, err := NewChallenger(&ChallengerConfig{Host: "127.0.0.1", TsigAlgorithm: tc.alg, TsigKey: tc.key, TsigSecret: tc.secret})
		rejected := err != nil && strings.Contains(err.Error(), "must be provided together")
		if rejected != tc.invalid || (err != nil && !tc.invalid && tc.alg == "") {
			t.Errorf("%+v: %v", tc, err)
		}
	}
}
