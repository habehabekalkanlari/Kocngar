package decoy

import "testing"

func TestLiveMarkerExpiry(t *testing.T) {
	v := view("/.env", 1)
	v.Epoch = 100
	body := Render(testKey, v).Body
	for _, epoch := range []int64{99, 100, 101, 102} {
		if (sourceAt(testKey, body, epoch, false) != "") != (epoch == 100 || epoch == 101) {
			t.Fatal(epoch)
		}
	}
	v.Epoch = 0
	if LiveSource(testKey, Render(testKey, v).Body) != "" {
		t.Fatal("legacy marker accepted in live traffic")
	}
}
