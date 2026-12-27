package subscription

import "testing"

func TestDetail(t *testing.T) {
	d := ParseDetail("remote", "UPLOAD = 0; download=12; total=90; expire=2000000000; unknown=1")
	if d.Source != "remote" || d.Upload == nil || *d.Upload != 0 || d.Download == nil || *d.Download != 12 || d.Total == nil || *d.Total != 90 || d.Expire == nil || *d.Expire != 2000000000 {
		t.Fatalf("%+v", d)
	}
	d = ParseDetail("remote", "upload=-1;total=0;expire=999999999999;download=bad")
	if d.Upload != nil || d.Total != nil || d.Expire != nil || d.Download != nil {
		t.Fatal("invalid counters accepted")
	}
}
