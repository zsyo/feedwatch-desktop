package sound

import "testing"

func TestNewNotificationDecodesEmbeddedWAV(t *testing.T) {
	n, err := NewNotification()
	if err != nil {
		t.Fatalf("NewNotification: %v", err)
	}
	if n == nil || n.sound == nil {
		t.Fatal("NewNotification returned no sound")
	}
	if d := n.sound.Duration(); d <= 0 {
		t.Fatalf("duration = %v, want positive", d)
	}
}
