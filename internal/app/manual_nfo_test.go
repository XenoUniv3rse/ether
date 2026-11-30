package app

import (
	"strings"
	"testing"
)

func TestManualNFORejectsExternalEntities(t *testing.T) {
	for _, input := range []string{
		`<!DOCTYPE movie SYSTEM "file:///unavailable"><movie><title>Film</title></movie>`,
		`<!DOCTYPE movie [<!ENTITY external SYSTEM "file:///unavailable">]><movie><title>&external;</title></movie>`,
	} {
		if _, err := parseManualNFO(strings.NewReader(input)); err == nil {
			t.Fatal("accepted external entity declaration")
		}
	}
	got, err := parseManualNFO(strings.NewReader(`<?xml version="1.0"?><movie><title>Tea &amp; biscuits</title></movie>`))
	if err != nil || got.Title != "Tea & biscuits" {
		t.Fatalf("ordinary XML: %+v, %v", got, err)
	}
}
