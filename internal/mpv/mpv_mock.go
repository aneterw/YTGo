//go:build !libmpv
// +build !libmpv

package mpv

import (
	"errors"
	"log"
	"time"
)

type EventType int

const (
	EventNone EventType = iota
	EventShutdown
	EventLogMessage
	EventGetPropertyReply
	EventSetPropertyReply
	EventCommandReply
	EventStartFile
	EventEndFile
	EventFileLoaded
	EventIdle
	EventTick
	EventClientMessage
	EventVideoReconfig
	EventAudioReconfig
	EventSeek
	EventPlaybackRestart
	EventPropertyChange
	EventHook
)

type Event struct {
	eventType EventType
}

func (e *Event) Type() EventType {
	return e.eventType
}

func (e *Event) PropertyName() string {
	return ""
}

func (e *Event) PropertyData() interface{} {
	return nil
}

func (e *Event) ClientMessageArgs() []string {
	return nil
}

type MPV struct {
	playing bool
	paused  bool
	pos     float64
	dur     float64
	vol     float64
	url     string
}

func Create() (*MPV, error) {
	log.Println("[MockMPV] Created")
	return &MPV{vol: 100, dur: 300}, nil
}

func (m *MPV) Initialize() error {
	log.Println("[MockMPV] Initialized")
	return nil
}

func (m *MPV) SetOptionString(name, value string) error {
	log.Printf("[MockMPV] SetOptionString: %s = %s", name, value)
	return nil
}

func (m *MPV) SetOptionInt(name string, value int64) error {
	log.Printf("[MockMPV] SetOptionInt: %s = %d", name, value)
	return nil
}

func (m *MPV) SetOptionFlag(name string, value bool) error {
	log.Printf("[MockMPV] SetOptionFlag: %s = %v", name, value)
	return nil
}

func (m *MPV) Command(args ...string) error {
	log.Printf("[MockMPV] Command: %v", args)
	if len(args) >= 2 && args[0] == "loadfile" {
		m.url = args[1]
		m.playing = true
		m.paused = false
		m.pos = 0
		go m.simulatePlayback()
	}
	if len(args) >= 2 && args[0] == "set" && args[1] == "pause" {
		if args[2] == "yes" {
			m.paused = true
		} else if args[2] == "no" {
			m.paused = false
		}
	}
	if len(args) >= 2 && args[0] == "cycle" && args[1] == "pause" {
		m.paused = !m.paused
	}
	if len(args) >= 3 && args[0] == "seek" {
		m.pos += parseSeek(args[1])
	}
	if len(args) >= 2 && args[0] == "set" && args[1] == "volume" {
		m.vol = parseFloat(args[2])
	}
	return nil
}

func (m *MPV) CommandAsync(args ...string) error {
	return m.Command(args...)
}

func (m *MPV) GetPropertyString(name string) (string, error) {
	switch name {
	case "path":
		return m.url, nil
	default:
		return "", errors.New("unknown property")
	}
}

func (m *MPV) GetPropertyInt(name string) (int64, error) {
	return 0, errors.New("unknown property")
}

func (m *MPV) GetPropertyDouble(name string) (float64, error) {
	switch name {
	case "time-pos":
		return m.pos, nil
	case "duration":
		return m.dur, nil
	case "volume":
		return m.vol, nil
	default:
		return 0, errors.New("unknown property")
	}
}

func (m *MPV) GetPropertyFlag(name string) (bool, error) {
	switch name {
	case "pause":
		return m.paused, nil
	default:
		return false, errors.New("unknown property")
	}
}

func (m *MPV) ObserveProperty(name string) error {
	log.Printf("[MockMPV] ObserveProperty: %s", name)
	return nil
}

func (m *MPV) UnobserveProperty(name string) error {
	log.Printf("[MockMPV] UnobserveProperty: %s", name)
	return nil
}

func (m *MPV) WaitEvent(timeout float64) *Event {
	time.Sleep(time.Duration(timeout * float64(time.Second)))
	return nil
}

func (m *MPV) Destroy() {
	log.Println("[MockMPV] Destroyed")
}

func (m *MPV) Play(url string) error {
	log.Printf("[MockMPV] Play: %s", url)
	return m.Command("loadfile", url, "replace")
}

func (m *MPV) Pause() error {
	log.Println("[MockMPV] Pause")
	return m.Command("set", "pause", "yes")
}

func (m *MPV) Resume() error {
	log.Println("[MockMPV] Resume")
	return m.Command("set", "pause", "no")
}

func (m *MPV) TogglePause() error {
	log.Println("[MockMPV] TogglePause")
	return m.Command("cycle", "pause")
}

func (m *MPV) Seek(seconds float64, mode string) error {
	log.Printf("[MockMPV] Seek: %f %s", seconds, mode)
	return m.Command("seek", formatFloat(seconds), mode)
}

func (m *MPV) SetVolume(volume float64) error {
	log.Printf("[MockMPV] SetVolume: %f", volume)
	return nil
}

func (m *MPV) SetSpeed(rate float64) error {
	log.Printf("[MockMPV] SetSpeed: %f", rate)
	return nil
}

func (m *MPV) SetAudioDelay(delay float64) error {
	log.Printf("[MockMPV] SetAudioDelay: %f", delay)
	return nil
}

func (m *MPV) ToggleFullscreen() error {
	log.Printf("[MockMPV] ToggleFullscreen")
	return nil
}

func (m *MPV) GetVolume() (float64, error) {
	return m.vol, nil
}

func (m *MPV) GetTimePos() (float64, error) {
	return m.pos, nil
}

func (m *MPV) GetDuration() (float64, error) {
	return m.dur, nil
}

func (m *MPV) GetPause() (bool, error) {
	return m.paused, nil
}

func (m *MPV) simulatePlayback() {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for m.playing && m.pos < m.dur {
		<-ticker.C
		if !m.paused {
			m.pos += 0.5
			if m.pos >= m.dur {
				m.playing = false
				log.Println("[MockMPV] Playback ended")
			}
		}
	}
}

func parseSeek(s string) float64 {
	var sign float64 = 1
	if len(s) > 0 && s[0] == '-' {
		sign = -1
		s = s[1:]
	}
	var result float64
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*10 + float64(c-'0')
		} else if c == '.' {
			break
		}
	}
	return sign * result
}

func parseFloat(s string) float64 {
	var result float64
	var decimal float64 = 1
	inDecimal := false
	for _, c := range s {
		if c >= '0' && c <= '9' {
			if inDecimal {
				decimal *= 10
				result += float64(c-'0') / decimal
			} else {
				result = result*10 + float64(c-'0')
			}
		} else if c == '.' {
			inDecimal = true
		}
	}
	return result
}

func formatFloat(f float64) string {
	return formatFloatBasic(f)
}

func formatFloatBasic(f float64) string {
	if f == float64(int64(f)) {
		return string(rune('0' + int64(f)))
	}
	return string(rune('0'+int64(f))) + "." + string(rune('0'+int64((f-float64(int64(f)))*10)))
}