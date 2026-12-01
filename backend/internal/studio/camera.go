package studio

// How the camera behaves in the clips of a video. It is chosen per video (the profile only holds the
// default a new video starts on) and decides what the script helper writes as each shot's camera
// sentence. It is wording for the writer, not a model field: the clip models are given the sentence.
const (
	// CameraStatic: every shot ends "Static camera, no zoom." (the first and safest wording; it suits a
	// product shown exactly as it is).
	CameraStatic = "static"
	// CameraGentle: most shots get one slow, small push-in toward the subject (see
	// scriptwriter.gentleCameraRules); shots that must keep one camera stay static.
	CameraGentle = "gentle"
	// CameraHandheld: a phone held by a person, a slight natural shake: the look of a creator's own footage
	// (UGC, selfie reviews). Every shot says so instead of a held or pushed-in camera.
	CameraHandheld = "handheld"
	// DefaultCamera is what a video and a profile start on (the owner, 2026-11-30: static is the
	// exception, mostly for products).
	DefaultCamera = CameraGentle
)

// ValidCamera reports whether s is a camera setting.
func ValidCamera(s string) bool { return s == CameraStatic || s == CameraGentle || s == CameraHandheld }
