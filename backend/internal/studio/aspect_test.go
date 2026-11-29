package studio

import "testing"

func TestAspectRegistry(t *testing.T) {
	if !ValidAspect(DefaultAspect) {
		t.Fatal("the default shape must be one of the shapes")
	}
	seen := map[string]bool{}
	for _, a := range Aspects() {
		if a.Key == "" || a.Label == "" || a.W <= 0 || a.H <= 0 || seen[a.Key] {
			t.Errorf("bad or repeated aspect %+v", a)
		}
		seen[a.Key] = true
	}
	if ValidAspect("21:9") || ValidAspect("") {
		t.Error("only listed shapes are valid")
	}
}

func TestModelTakesAspect(t *testing.T) {
	kling, veo, seed := ModelFor("kling-v3"), ModelFor("veo-3.1"), ModelFor("seedance-2-fast")
	for _, a := range Aspects() {
		if !kling.TakesAspect(a.Key) {
			t.Errorf("Kling follows the picture, so it takes %s", a.Key)
		}
		if !seed.TakesAspect(a.Key) {
			t.Errorf("Seedance lists every shape of ours, but not %s", a.Key)
		}
	}
	if !veo.TakesAspect("9:16") || !veo.TakesAspect("16:9") || veo.TakesAspect("1:1") || veo.TakesAspect("3:4") {
		t.Error("Veo takes only 9:16 and 16:9")
	}
	if kling.AspectFor("16:9") != "" {
		t.Error("a model with no list is not told a shape")
	}
	if veo.AspectFor("16:9") != "16:9" || veo.AspectFor("1:1") != "9:16" {
		t.Errorf("Veo is told the video's shape, or its first when it cannot: %q %q", veo.AspectFor("16:9"), veo.AspectFor("1:1"))
	}
}
