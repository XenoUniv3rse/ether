package plexwatch

import (
	"reflect"
	"testing"
)

func TestPMSIDsSkipMalformedTVDBIdentifiers(t *testing.T) {
	md := pmsMetadata{GUID: "com.plexapp.agents.thetvdb://abc?lang=en"}
	for _, id := range []string{"tvdb://9223372036854775808", "tvdb://-1", "tvdb://121361"} {
		md.GUIDs = append(md.GUIDs, struct {
			ID string `json:"id"`
		}{ID: id})
	}
	if got, want := pmsIDs(md), []pmsID{{"tvdb", "121361"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("IDs = %v, want %v", got, want)
	}
}
