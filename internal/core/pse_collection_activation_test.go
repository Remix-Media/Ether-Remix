package core

import (
	"encoding/json"
	"testing"
)

func TestRemixCollectionActivationCompatibility(t *testing.T) {
	for _, tc := range []struct {
		raw      string
		disabled bool
	}{
		{`{"name":"new upstream"}`, false},
		{`{"name":"old active","enabled":true}`, false},
		{`{"name":"old inactive","enabled":false,"users":[7]}`, true},
	} {
		var spec CollectionSpec
		if err := json.Unmarshal([]byte(tc.raw), &spec); err != nil {
			t.Fatal(err)
		}
		if bool(spec.Disabled) != tc.disabled {
			t.Fatalf("activation changed for %s", tc.raw)
		}
		raw, err := json.Marshal(spec)
		if err != nil {
			t.Fatal(err)
		}
		var roundTrip CollectionSpec
		if err := json.Unmarshal(raw, &roundTrip); err != nil {
			t.Fatal(err)
		}
		if bool(roundTrip.Disabled) != tc.disabled || roundTrip.Name != spec.Name {
			t.Fatalf("round trip changed collection: %s", raw)
		}
		if spec.Users != nil && (roundTrip.Users == nil || !roundTrip.Users.Includes(&User{ID: 7}) || roundTrip.Users.Includes(&User{ID: 8})) {
			t.Fatalf("audience changed: %s", raw)
		}
	}
}
