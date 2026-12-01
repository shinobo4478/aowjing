package studio

import "testing"

// Every registered model must be usable: named, with an image endpoint, lengths
// that include its default, and reachable through its own key.
func TestModelRegistryIsComplete(t *testing.T) {
	seen := map[ModelKey]bool{}
	for _, m := range Models() {
		if m.Key == "" || m.Label == "" || m.Wire == "" || m.ImageModel == "" {
			t.Errorf("model %+v has an empty required field", m)
		}
		if seen[m.Key] {
			t.Errorf("model %q is registered twice", m.Key)
		}
		seen[m.Key] = true
		if !ValidModel(string(m.Key)) {
			t.Errorf("model %q is registered but not Valid", m.Key)
		}
		if len(m.Seconds) == 0 || !m.ValidSeconds(m.DefaultSeconds) {
			t.Errorf("model %q: default %d s is not among its lengths %v", m.Key, m.DefaultSeconds, m.Seconds)
		}
		for _, n := range m.Seconds {
			if !ValidClipSeconds(n) {
				t.Errorf("model %q accepts %d s, outside the stored range", m.Key, n)
			}
		}
		// A model with a separate first-last endpoint must say it takes an end picture.
		if m.FirstLastModel != "" && !m.EndPicture {
			t.Errorf("model %q has a first-last endpoint but EndPicture is false", m.Key)
		}
	}
	if !ValidModel(string(DefaultModel)) {
		t.Errorf("DefaultModel %q is not registered", DefaultModel)
	}
	if ModelFor("no-such-model").Key != DefaultModel {
		t.Error("an unknown key should fall back to the default model")
	}
}

func TestVideoModelSeconds(t *testing.T) {
	kling, veo := ModelFor("kling-v3"), ModelFor("veo-3.1")
	for n, want := range map[int]bool{2: false, 3: true, 5: true, 15: true, 16: false} {
		if got := kling.ValidSeconds(n); got != want {
			t.Errorf("kling.ValidSeconds(%d) = %v, want %v", n, got, want)
		}
	}
	// Veo takes only 4, 6 or 8: the old default of 5 is not one of them.
	for n, want := range map[int]bool{3: false, 4: true, 5: false, 6: true, 8: true, 10: false} {
		if got := veo.ValidSeconds(n); got != want {
			t.Errorf("veo.ValidSeconds(%d) = %v, want %v", n, got, want)
		}
	}
	if got := veo.SecondsList(); got != "4, 6 or 8" {
		t.Errorf("SecondsList = %q", got)
	}
}

func TestClipUSD(t *testing.T) {
	kling := ModelFor("kling-v3")
	// 5 s at $0.084/s is $0.42 (the first real clip); float rounding must not leak.
	if got := kling.ClipUSD(5, false); got != 0.42 {
		t.Errorf("kling 5 s silent = %v, want 0.42", got)
	}
	if got := kling.ClipUSD(10, false); got != 0.84 {
		t.Errorf("kling 10 s silent = %v, want 0.84", got)
	}
	// A real 6 s Veo clip with sound was billed $2.40: that is $0.40/s.
	if got := ModelFor("veo-3.1").ClipUSD(6, true); got != 2.4 {
		t.Errorf("veo 6 s with sound = %v, want 2.4", got)
	}
	if got := ModelFor("veo-3.1").ClipUSD(8, false); got != 1.6 {
		t.Errorf("veo 8 s silent = %v, want 1.6", got)
	}
}

func TestFastModelOffersOnlyWhatWasRead(t *testing.T) {
	fast := ModelFor("veo-3.1-fast")
	if fast.SupportsText() || fast.EndPicture {
		t.Errorf("Veo Fast should not offer text-only clips or an end picture until those endpoints are read: %+v", fast)
	}
}

func TestResolveModel(t *testing.T) {
	yes, no := true, false
	tests := []struct {
		name      string
		requested string
		audio     *bool
		pModel    string
		pAudio    bool
		wantKey   ModelKey
		wantAudio bool
		wantErr   bool
	}{
		{"nothing asked: the profile's own", "", nil, "veo-3.1", true, ModelVeo31, true, false},
		{"model asked, sound from profile", "kling-v3", nil, "veo-3.1", true, ModelKlingV3, true, false},
		{"both asked", "veo-3.1-fast", &no, "kling-v3", true, ModelVeo31Fast, false, false},
		{"sound asked on", "", &yes, "kling-v3", false, ModelKlingV3, true, false},
		{"unknown asked: an error, not another model", "no-such", nil, "kling-v3", false, "", false, true},
		{"unknown on the profile: the default", "", nil, "gone", false, DefaultModel, false, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			key, audio, err := ResolveModel(tt.requested, tt.audio, tt.pModel, tt.pAudio)
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if err == nil && (key != tt.wantKey || audio != tt.wantAudio) {
				t.Errorf("got %q audio=%v, want %q audio=%v", key, audio, tt.wantKey, tt.wantAudio)
			}
		})
	}
}

// Rules the new models rely on: a model that always makes sound costs the same with or without it
// (the screen cannot offer a cheaper silent option), a model told the frame shape lists 9:16 first (the
// default), and each family's lengths are what fal documents.
func TestNewVideoModels(t *testing.T) {
	for _, m := range Models() {
		if m.SoundFixedOn && m.USDPerSecond != m.USDPerSecondAudio {
			t.Errorf("%s always makes sound: its price must be the same with and without (%v vs %v)", m.Key, m.USDPerSecond, m.USDPerSecondAudio)
		}
		if m.Wire == WireSeedance && (len(m.AspectRatios) == 0 || m.AspectRatios[0] != "9:16") {
			t.Errorf("%s must list 9:16 first, got %v", m.Key, m.AspectRatios)
		}
		if m.Resolution == "" && (m.Wire == WireKling4 || m.Wire == WireSeedance) {
			t.Errorf("%s needs a resolution", m.Key)
		}
	}
	k4 := ModelFor("kling-4")
	if !k4.ValidSeconds(30) || !k4.ValidSeconds(3) || k4.ValidSeconds(31) || !k4.SoundFixedOn || k4.Wire != WireKling4 {
		t.Errorf("kling-4 wrong: %+v", k4)
	}
	for _, key := range []string{"seedance-2", "seedance-2-fast"} {
		m := ModelFor(key)
		if m.Key != ModelKey(key) || m.ValidSeconds(3) || !m.ValidSeconds(4) || !m.ValidSeconds(15) || m.ValidSeconds(16) {
			t.Errorf("%s lengths must be 4 to 15: %v", key, m.Seconds)
		}
	}
	// Kling v3 must stay at 3 to 15 although the outer bound is 30.
	if kv3 := ModelFor("kling-v3"); kv3.ValidSeconds(16) || !kv3.ValidSeconds(15) {
		t.Errorf("kling-v3 must stay 3 to 15, got %v", kv3.Seconds)
	}
	// An unknown key is still the default, never one of the new models.
	if ModelFor("seedance-9").Key != DefaultModel {
		t.Error("an unknown key must fall back to the default")
	}
}

// TestFalModelsAreFrozen: the models the fal generator offers are exactly these, in this order. Moving to a
// per-generator model list must not change what fal profiles can choose; add to this list on purpose only.
func TestFalModelsAreFrozen(t *testing.T) {
	want := []ModelKey{ModelKlingV3, ModelVeo31, ModelVeo31Fast, ModelKling4, ModelSeedance2, ModelSeedance2Fast}
	got := ModelsFor(ProviderFal)
	if len(got) != len(want) {
		t.Fatalf("fal models: %d, want %d", len(got), len(want))
	}
	for i, m := range got {
		if m.Key != want[i] {
			t.Errorf("fal model %d = %s, want %s", i, m.Key, want[i])
		}
	}
	if k, ok := FirstModelFor(ProviderFal); !ok || k != DefaultModel {
		t.Errorf("a fal profile starts with %s (%v)", k, ok)
	}
}

func TestGoogleMakesOnlyOmniAndEveryModelHasAGenerator(t *testing.T) {
	g := ModelsFor(ProviderGoogle)
	if len(g) != 1 || g[0].Key != ModelGeminiOmni {
		t.Fatalf("google models: %+v", g)
	}
	if k, ok := FirstModelFor(ProviderGoogle); !ok || k != ModelGeminiOmni {
		t.Fatalf("google starts with %s", k)
	}
	if _, ok := FirstModelFor("text"); ok {
		t.Error("text makes no video")
	}
	if n := len(ModelsFor(ProviderFal)) + len(g); n != len(Models()) {
		t.Errorf("%d models belong to a generator, the registry has %d", n, len(Models()))
	}
}

func TestModelProviderProblem(t *testing.T) {
	cases := []struct {
		key      ModelKey
		provider string
		bad      bool
	}{
		{ModelKlingV3, "fal", false},
		{ModelGeminiOmni, "google", false},
		{ModelGeminiOmni, "fal", true},
		{ModelKlingV3, "google", true},
		{ModelKlingV3, "text", false}, // text only stores a model
		{ModelGeminiOmni, "text", false},
	}
	for _, c := range cases {
		if got := ModelProviderProblem(c.key, c.provider) != ""; got != c.bad {
			t.Errorf("%s on %s: problem=%v, want %v", c.key, c.provider, got, c.bad)
		}
	}
}
