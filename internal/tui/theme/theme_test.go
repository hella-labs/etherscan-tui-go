package theme

import "testing"

func TestDefaultTheme(t *testing.T) {
	theme := DefaultTheme()
	if theme == nil {
		t.Fatal("DefaultTheme() returned nil")
	}
	if theme.Title.GetBold() != true {
		t.Error("title style should be bold")
	}
	if theme.Separator.GetForeground() == nil {
		t.Error("separator style should have a foreground")
	}
	if theme.Success.GetForeground() == nil {
		t.Error("success style should have a foreground")
	}
}
