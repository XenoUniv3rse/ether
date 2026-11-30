package frontend

import "testing"

func TestUnshuffleQueuePreservesItemsMissingFromOriginalOrder(t *testing.T) {
	playing, next := QueueItem{ID: 1}, QueueItem{ID: 2, Added: true}
	for _, original := range [][]QueueItem{nil, {next}} {
		q := PlayQueue{Items: []QueueItem{playing, next}, Original: original, Shuffled: true}
		UnshuffleQueue(&q)
		if len(q.Items) != 2 || q.Selected != 0 || q.Items[0].ID != playing.ID || q.Items[1].ID != next.ID || q.Shuffled {
			t.Fatalf("unshuffle lost the queue or its selection: %+v", q)
		}
	}
}
