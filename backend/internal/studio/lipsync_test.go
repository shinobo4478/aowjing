package studio

import "testing"

func TestLipsyncRegistry(t *testing.T) {
	for _, m := range LipsyncModels() {
		if m.Key == "" || m.Label == "" || m.Wire == "" || m.Endpoint == "" || m.Resolution == "" || m.USDPerSecond <= 0 {
			t.Errorf("lip-sync model %+v has an empty required field", m)
		}
		if got, ok := LipsyncFor(string(m.Key)); !ok || got.Key != m.Key {
			t.Errorf("LipsyncFor(%q) failed", m.Key)
		}
		// A lip-sync model must never be offered as the model of a whole video.
		if ValidModel(string(m.Key)) {
			t.Errorf("%q is both a video model and a lip-sync model", m.Key)
		}
	}
	if ValidLipsync("kling-v3") {
		t.Error("a video model is not a lip-sync model")
	}
}

func TestLipsyncSeconds(t *testing.T) {
	tests := []struct {
		ms     int
		want   int
		wantOK bool
	}{
		{1200, 3, true},   // under the 3 s a row holds
		{3000, 3, true},   // exactly 3
		{3001, 4, true},   // rounds up: billed by the second
		{8400, 9, true},
		{15000, 15, true}, // the longest
		{15001, 16, false},
	}
	for _, tt := range tests {
		got, ok := LipsyncSeconds(tt.ms)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("LipsyncSeconds(%d) = %d, %v; want %d, %v", tt.ms, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestClipUSDFor(t *testing.T) {
	if got := ClipUSDFor("omnihuman-1.5", 10, false); got != 1.6 {
		t.Errorf("omnihuman 10 s = %v, want 1.6", got)
	}
	if got := ClipUSDFor("fabric-1.0", 8, true); got != 1.28 { // sound is ignored for lip-sync
		t.Errorf("fabric 8 s = %v, want 1.28", got)
	}
	if got := ClipUSDFor("kling-v3", 5, false); got != 0.42 {
		t.Errorf("kling 5 s = %v, want 0.42", got)
	}
	if ClipLabel("omnihuman-1.5") == ClipLabel("kling-v3") || ClipLabel("kling-v3") != "Kling v3 Standard" {
		t.Errorf("labels wrong: %q, %q", ClipLabel("omnihuman-1.5"), ClipLabel("kling-v3"))
	}
}

func TestLipsyncClipMsCountsTheLeadIn(t *testing.T) {
	if got := LipsyncClipMs(5723); got != 5723+LipsyncLeadInMs {
		t.Errorf("LipsyncClipMs(5723) = %d", got)
	}
	// 5.723 s of voice + 0.4 s of lead-in is 6.123 s: billed up to 7 s as an estimate.
	if s, ok := LipsyncSeconds(LipsyncClipMs(5723)); s != 7 || !ok {
		t.Errorf("LipsyncSeconds = %d, %v; want 7, true", s, ok)
	}
	// A voice that fits only without the lead-in is refused with it.
	if _, ok := LipsyncSeconds(LipsyncClipMs(14800)); ok {
		t.Error("14.8 s of voice + the lead-in is over 15 s and must be refused")
	}
}

func TestFabricIsTheFirstLipsyncModel(t *testing.T) {
	ms := LipsyncModels()
	if len(ms) < 2 || ms[0].Key != LipsyncFabric {
		t.Errorf("the first lip-sync model must be Fabric (a shot switched to talking starts with it); got %+v", ms)
	}
}
