// Package sound owns the embedded notification sound and its decoder.
package sound

import (
	"fmt"

	"github.com/egoist/mygo/audio"

	"feedwatch/internal/assets"
)

// Notification is a decoded sound that can be played repeatedly.
type Notification struct {
	sound *audio.Sound
}

// NewNotification decodes the embedded WAV once. The audio output opens
// lazily on first playback, so decoding does not need a ready GUI.
func NewNotification() (*Notification, error) {
	s, err := audio.DecodeSound(assets.NotificationWAV())
	if err != nil {
		return nil, fmt.Errorf("sound: decode notification: %w", err)
	}
	return &Notification{sound: s}, nil
}

// Play starts the sound from its beginning; players may overlap.
func (n *Notification) Play() {
	n.sound.Play()
}
