package profiles

import "testing"

func TestVideoStyleValidation(t *testing.T) {
	tests := []struct {
		name      string
		style     string
		wantStyle string // after normalizing
		wantErr   bool
	}{
		{"empty becomes the default", "", "3d", false},
		{"blank becomes the default", "   ", "3d", false},
		{"3d", "3d", "3d", false},
		{"trims", " 3d ", "3d", false},
		{"unknown", "claymation", "claymation", true},
		{"case matters", "3D", "3D", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := profileInput{Name: "Retro", Niche: "retro games", VideoStyle: tt.style}
			errs := in.normalizeAndValidate()
			if _, bad := errs["videoStyle"]; bad != tt.wantErr {
				t.Errorf("videoStyle error = %v, want %v (errs: %v)", bad, tt.wantErr, errs)
			}
			if in.VideoStyle != tt.wantStyle {
				t.Errorf("VideoStyle = %q, want %q", in.VideoStyle, tt.wantStyle)
			}
			if !tt.wantErr && len(errs) != 0 {
				t.Errorf("unexpected errors: %v", errs)
			}
		})
	}
}

func TestDefaultFormatValidation(t *testing.T) {
	tests := []struct {
		name    string
		format  string
		want    string // after normalizing
		wantErr bool
	}{
		{"empty becomes general", "", "general", false},
		{"blank becomes general", "  ", "general", false},
		{"film", "film", "film", false},
		{"product", "product", "product", false},
		{"explainer", "explainer", "explainer", false},
		{"trims", " film ", "film", false},
		{"unknown", "vlog", "vlog", true},
		{"case matters", "Film", "Film", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := profileInput{Name: "Retro", Niche: "retro games", DefaultFormat: tt.format}
			errs := in.normalizeAndValidate()
			if _, bad := errs["defaultFormat"]; bad != tt.wantErr {
				t.Errorf("defaultFormat error = %v, want %v (errs: %v)", bad, tt.wantErr, errs)
			}
			if in.DefaultFormat != tt.want {
				t.Errorf("DefaultFormat = %q, want %q", in.DefaultFormat, tt.want)
			}
		})
	}
}

func TestDefaultCameraValidation(t *testing.T) {
	tests := []struct {
		name    string
		camera  string
		want    string // after normalizing
		wantErr bool
	}{
		{"empty becomes gentle", "", "gentle", false},
		{"blank becomes gentle", "  ", "gentle", false},
		{"gentle", "gentle", "gentle", false},
		{"static", "static", "static", false},
		{"trims", " static ", "static", false},
		{"unknown", "dynamic", "dynamic", true},
		{"case matters", "Gentle", "Gentle", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := profileInput{Name: "Retro", Niche: "retro games", DefaultCamera: tt.camera}
			errs := in.normalizeAndValidate()
			if _, bad := errs["defaultCamera"]; bad != tt.wantErr {
				t.Errorf("defaultCamera error = %v, want %v (errs: %v)", bad, tt.wantErr, errs)
			}
			if in.DefaultCamera != tt.want {
				t.Errorf("DefaultCamera = %q, want %q", in.DefaultCamera, tt.want)
			}
		})
	}
}
