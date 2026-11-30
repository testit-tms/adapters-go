package syncstorage

import "testing"

func TestSelectLatestNumericChannel(t *testing.T) {
	floor, err := parseVersionConstraint("v0.4.3")
	if err != nil {
		t.Fatal(err)
	}
	tags := []string{
		"v0.4.3-tms-6.0",
		"v0.4.3",
		"v0.4.4",
		"v0.4.2",
		"v0.5.0",
		"v0.4.4-tms-6.0",
	}
	got := selectLatest(floor, tags)
	if got != "v0.4.4" {
		t.Fatalf("got %q want v0.4.4", got)
	}
}

func TestSelectLatestTmsChannel(t *testing.T) {
	floor, err := parseVersionConstraint("v0.4.3-tms-6.0")
	if err != nil {
		t.Fatal(err)
	}
	tags := []string{
		"v0.4.3",
		"v0.4.4",
		"v0.4.3-tms-6.0",
		"v0.4.5-tms-6.0",
		"v0.4.4-tms-5.8",
	}
	got := selectLatest(floor, tags)
	if got != "v0.4.5-tms-6.0" {
		t.Fatalf("got %q want v0.4.5-tms-6.0", got)
	}
}

func TestSelectLatestRespectsFloor(t *testing.T) {
	floor, err := parseVersionConstraint("v0.4.4")
	if err != nil {
		t.Fatal(err)
	}
	got := selectLatest(floor, []string{"v0.4.3", "v0.4.2"})
	if got != "" {
		t.Fatalf("expected empty, got %q", got)
	}
}
