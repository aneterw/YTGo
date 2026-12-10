//go:build libmpv
// +build libmpv

package mpv

/*
#cgo windows CFLAGS: -IC:/mpv/include
#cgo windows LDFLAGS: -LC:/mpv/lib -lmpv

#include <mpv/client.h>
#include <stdlib.h>
*/
import "C"
import (
	"errors"
	"strconv"
	"unsafe"
)

type MPV struct {
	handle *C.mpv_handle
}

func Create() (*MPV, error) {
	handle := C.mpv_create()
	if handle == nil {
		return nil, errors.New("failed to create mpv handle")
	}
	return &MPV{handle: handle}, nil
}

func (m *MPV) Initialize() error {
	ret := C.mpv_initialize(m.handle)
	if ret < 0 {
		return errors.New("failed to initialize mpv")
	}
	return nil
}

func (m *MPV) SetOptionString(name, value string) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	cValue := C.CString(value)
	defer C.free(unsafe.Pointer(cValue))
	ret := C.mpv_set_option_string(m.handle, cName, cValue)
	if ret < 0 {
		return errors.New("failed to set option " + name)
	}
	return nil
}

func (m *MPV) SetOptionInt(name string, value int64) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	ret := C.mpv_set_option(m.handle, cName, C.MPV_FORMAT_INT64, unsafe.Pointer(&value))
	if ret < 0 {
		return errors.New("failed to set option " + name)
	}
	return nil
}

func (m *MPV) SetOptionFlag(name string, value bool) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cVal C.int
	if value {
		cVal = 1
	}
	ret := C.mpv_set_option(m.handle, cName, C.MPV_FORMAT_FLAG, unsafe.Pointer(&cVal))
	if ret < 0 {
		return errors.New("failed to set option " + name)
	}
	return nil
}

func (m *MPV) Command(args ...string) error {
	cArgs := make([]*C.char, len(args)+1)
	for i, arg := range args {
		cArgs[i] = C.CString(arg)
		defer C.free(unsafe.Pointer(cArgs[i]))
	}
	cArgs[len(args)] = nil
	ret := C.mpv_command(m.handle, &cArgs[0])
	if ret < 0 {
		return errors.New("command failed")
	}
	return nil
}

func (m *MPV) CommandAsync(args ...string) error {
	cArgs := make([]*C.char, len(args)+1)
	for i, arg := range args {
		cArgs[i] = C.CString(arg)
		defer C.free(unsafe.Pointer(cArgs[i]))
	}
	cArgs[len(args)] = nil
	ret := C.mpv_command_async(m.handle, 0, &cArgs[0])
	if ret < 0 {
		return errors.New("async command failed")
	}
	return nil
}

func (m *MPV) GetPropertyString(name string) (string, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cResult *C.char
	ret := C.mpv_get_property(m.handle, cName, C.MPV_FORMAT_STRING, unsafe.Pointer(&cResult))
	if ret < 0 {
		return "", errors.New("failed to get property " + name)
	}
	return C.GoString(cResult), nil
}

func (m *MPV) GetPropertyInt(name string) (int64, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cResult C.int64_t
	ret := C.mpv_get_property(m.handle, cName, C.MPV_FORMAT_INT64, unsafe.Pointer(&cResult))
	if ret < 0 {
		return 0, errors.New("failed to get property " + name)
	}
	return int64(cResult), nil
}

func (m *MPV) GetPropertyDouble(name string) (float64, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cResult C.double
	ret := C.mpv_get_property(m.handle, cName, C.MPV_FORMAT_DOUBLE, unsafe.Pointer(&cResult))
	if ret < 0 {
		return 0, errors.New("failed to get property " + name)
	}
	return float64(cResult), nil
}

func (m *MPV) GetPropertyFlag(name string) (bool, error) {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	var cResult C.int
	ret := C.mpv_get_property(m.handle, cName, C.MPV_FORMAT_FLAG, unsafe.Pointer(&cResult))
	if ret < 0 {
		return false, errors.New("failed to get property " + name)
	}
	return cResult != 0, nil
}

func (m *MPV) ObserveProperty(name string) error {
	cName := C.CString(name)
	defer C.free(unsafe.Pointer(cName))
	ret := C.mpv_observe_property(m.handle, 0, cName, C.MPV_FORMAT_NONE)
	if ret < 0 {
		return errors.New("failed to observe property " + name)
	}
	return nil
}

func (m *MPV) UnobserveProperty(name string) error {
	_ = name
	return nil
}

func (m *MPV) WaitEvent(timeout float64) *Event {
	cEvent := C.mpv_wait_event(m.handle, C.double(timeout))
	if cEvent == nil {
		return nil
	}
	return &Event{event: cEvent}
}

func (m *MPV) Destroy() {
	C.mpv_destroy(m.handle)
	m.handle = nil
}

type Event struct {
	event *C.mpv_event
}

func (e *Event) Type() EventType {
	return EventType(e.event.event_id)
}

func (e *Event) PropertyName() string {
	if e.event.event_id == C.MPV_EVENT_PROPERTY_CHANGE {
		prop := (*C.mpv_event_property)(unsafe.Pointer(e.event.data))
		return C.GoString(prop.name)
	}
	return ""
}

func (e *Event) ClientMessageArgs() []string {
	if e.event.event_id != C.MPV_EVENT_CLIENT_MESSAGE {
		return nil
	}
	cm := (*C.mpv_event_client_message)(unsafe.Pointer(e.event.data))
	if cm == nil || cm.num_args <= 0 {
		return nil
	}
	args := make([]string, 0, int(cm.num_args))
	for _, p := range unsafe.Slice(cm.args, int(cm.num_args)) {
		args = append(args, C.GoString(p))
	}
	return args
}

func (e *Event) PropertyData() unsafe.Pointer {
	if e.event.event_id == C.MPV_EVENT_PROPERTY_CHANGE {
		prop := (*C.mpv_event_property)(unsafe.Pointer(e.event.data))
		return unsafe.Pointer(prop.data)
	}
	return nil
}

type EventType int

const (
	EventNone             EventType = C.MPV_EVENT_NONE
	EventShutdown         EventType = C.MPV_EVENT_SHUTDOWN
	EventLogMessage       EventType = C.MPV_EVENT_LOG_MESSAGE
	EventGetPropertyReply EventType = C.MPV_EVENT_GET_PROPERTY_REPLY
	EventSetPropertyReply EventType = C.MPV_EVENT_SET_PROPERTY_REPLY
	EventCommandReply     EventType = C.MPV_EVENT_COMMAND_REPLY
	EventStartFile        EventType = C.MPV_EVENT_START_FILE
	EventEndFile          EventType = C.MPV_EVENT_END_FILE
	EventFileLoaded       EventType = C.MPV_EVENT_FILE_LOADED
	EventIdle             EventType = C.MPV_EVENT_IDLE
	EventTick             EventType = C.MPV_EVENT_TICK
	EventClientMessage    EventType = C.MPV_EVENT_CLIENT_MESSAGE
	EventVideoReconfig    EventType = C.MPV_EVENT_VIDEO_RECONFIG
	EventAudioReconfig    EventType = C.MPV_EVENT_AUDIO_RECONFIG
	EventSeek             EventType = C.MPV_EVENT_SEEK
	EventPlaybackRestart  EventType = C.MPV_EVENT_PLAYBACK_RESTART
	EventPropertyChange   EventType = C.MPV_EVENT_PROPERTY_CHANGE
	EventHook             EventType = C.MPV_EVENT_HOOK
)

func (m *MPV) Play(url string) error {
	return m.Command("loadfile", url, "replace")
}

func (m *MPV) Pause() error {
	return m.Command("set", "pause", "yes")
}

func (m *MPV) Resume() error {
	return m.Command("set", "pause", "no")
}

func (m *MPV) TogglePause() error {
	return m.Command("cycle", "pause")
}

func (m *MPV) Seek(seconds float64, mode string) error {
	return m.Command("seek", formatFloat(seconds), mode)
}

func (m *MPV) SetVolume(volume float64) error {
	return m.Command("set", "volume", formatFloat(volume))
}

func (m *MPV) SetSpeed(rate float64) error {
	return m.Command("set", "speed", formatFloat(rate))
}

func (m *MPV) SetAudioDelay(delay float64) error {
	return m.Command("set", "audio-delay", formatFloat(delay))
}

func (m *MPV) ToggleFullscreen() error {
	return m.Command("cycle", "fullscreen")
}

func (m *MPV) GetVolume() (float64, error) {
	return m.GetPropertyDouble("volume")
}

func (m *MPV) GetTimePos() (float64, error) {
	return m.GetPropertyDouble("time-pos")
}

func (m *MPV) GetDuration() (float64, error) {
	return m.GetPropertyDouble("duration")
}

func (m *MPV) GetPause() (bool, error) {
	return m.GetPropertyFlag("pause")
}

func formatFloat(f float64) string {
	return strconv.FormatFloat(f, 'f', -1, 64)
}