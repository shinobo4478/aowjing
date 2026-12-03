package scriptwriter

import (
	"context"
	"strings"
	"testing"
)

func TestHasThaiOutsideQuotes(t *testing.T) {
	for s, want := range map[string]bool{
		`The Earth with the text "โลก" above it.`:   false,
		`A clock with the text “๒๔ ชั่วโมง” on it.`: false,
		`A clock beside โลก.`:                       true,
		`The text "โลก" and then ดาว.`:              true,
		`Plain English.`: false,
	} {
		if got := hasThaiOutsideQuotes(s); got != want {
			t.Errorf("hasThaiOutsideQuotes(%q) = %v, want %v", s, got, want)
		}
	}
}

// TestPictureTextRulesOnlyWhenAllowed: the writer is told it may put quoted text in pictures only for a channel
// that allows it.
func TestPictureTextRulesOnlyWhenAllowed(t *testing.T) {
	if !strings.Contains(systemFor(Brief{PictureText: true, VideoStyle: "2d", Mode: ModeExplainer}), "TEXT IN PICTURES") {
		t.Error("a channel that allows text must get the text rules")
	}
	if strings.Contains(systemFor(Brief{VideoStyle: "2d", Mode: ModeExplainer}), "TEXT IN PICTURES") {
		t.Error("a channel without text must not get the text rules")
	}
}

// TestTranslateKeepsQuotedThaiInAPicture: a picture prompt's translation may keep Thai words in quotes (the text to
// draw); a motion prompt's may not.
func TestTranslateKeepsQuotedThaiInAPicture(t *testing.T) {
	answer := `The Earth with the text "โลก" above it.`
	llm := &scripted{replies: []string{answer}}
	got, err := translateFrom(context.Background(), llm, "m", TranslateRequest{Kind: KindPicture, Direction: ToEnglish, Text: `โลกมีคำว่า "โลก" อยู่ด้านบน`})
	if err != nil || got.Text != answer {
		t.Fatalf("picture: %q %v", got.Text, err)
	}
	llm = &scripted{replies: []string{answer, answer}}
	if _, err := translateFrom(context.Background(), llm, "m", TranslateRequest{Kind: KindMotion, Direction: ToEnglish, Text: "โลกหมุน"}); err == nil {
		t.Error("a motion prompt with Thai letters must be refused")
	}
}

// TestTranslatePictureTrimsAWrappingQuote: a picture answer wrapped whole in quotes is unwrapped; one that only
// quotes the words to draw keeps them.
func TestTranslatePictureTrimsAWrappingQuote(t *testing.T) {
	s := &scripted{replies: []string{`"A cat on a rug."`}}
	got, err := translateFrom(context.Background(), s, "m", TranslateRequest{Kind: KindPicture, Direction: ToEnglish, Text: "แมวบนพรม"})
	if err != nil || got.Text != "A cat on a rug." {
		t.Fatalf("got %q %v", got.Text, err)
	}
}
