package subtext

import (
	"strings"
	"testing"
	"time"
)

func TestRenderVTTTreatsControlBytesAsText(t *testing.T) {
	got := RenderVTT([]Cue{{End: time.Second, Text: "<i>A & B</i> --\x02 \x01c.red\x02C\x01/c\x02"}})
	lines := strings.Split(got, "\n")
	if want := "<i>A &amp; B</i> -- c.redC/c"; len(lines) < 4 || lines[3] != want {
		t.Fatalf("VTT = %q, want payload %q", got, want)
	}
}

func TestRenderASSStripsEncodedOverrideBlocks(t *testing.T) {
	got := RenderASS([]Cue{{End: time.Second, Text: "&#123;&#92;fs300\\pos(0,0)&#125;<i>A &amp; B</i>&#10;&lt;sighs&gt; x &lt;y and z&gt; &lt;i&gt;foo&lt;/i&gt; &lt;br&gt;"}})
	if want := `,,{\i1}A & B{\i0}\N<sighs> x <y and z> <i>foo</i> <br>` + "\n"; !strings.HasSuffix(got, want) {
		t.Fatalf("ASS = %q, want dialogue ending in %q", got, want)
	}
}
