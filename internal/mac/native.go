//go:build darwin

// Package mac confines macOS-specific operations to a small, typed bridge.
package mac

/*
#cgo CFLAGS: -fobjc-arc -fblocks
#cgo LDFLAGS: -framework Cocoa -framework ApplicationServices -framework IOKit -framework ServiceManagement -framework Security
#include <stdlib.h>
#include <string.h>
char *mvPerform(const char *operation, const char *payload);
*/
import "C"
import (
	"encoding/json"
	"errors"
	"fmt"
	"unsafe"
)

var nullPayload = C.CString("null")

func perform(op string, args any, out any) error {
	name := C.CString(op)
	defer C.free(unsafe.Pointer(name))
	var p *C.char
	if args == nil {
		p = nullPayload
	} else {
		b, err := json.Marshal(args)
		if err != nil {
			return err
		}
		p = C.CString(string(b))
		defer C.free(unsafe.Pointer(p))
	}
	r := C.mvPerform(name, p)
	if r == nil {
		return errors.New("原生服务未返回数据")
	}
	defer C.free(unsafe.Pointer(r))
	raw := unsafe.Slice((*byte)(unsafe.Pointer(r)), int(C.strlen(r)))
	var reply struct {
		Error string
		Value json.RawMessage
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	if reply.Error != "" {
		return errors.New(reply.Error)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(reply.Value, out)
}

type App struct {
	ID, Name, Path, Icon string
	Running, Allowed     bool
	HostsTray            bool   `json:",omitempty"`
	LinkToken            string `json:",omitempty"`
	LocToken             string `json:",omitempty"`
}
type Registry struct {
	Source, Issue string
	Apps          []App
	Trusted       bool
}

func ReadMenu() (Registry, error)           { var v Registry; err := perform("menu", nil, &v); return v, err }
func SetMenu(changes map[string]bool) error { return perform("visibility", changes, nil) }
func SetMenuWithLinks(changes map[string]bool, links map[string]string) error {
	return perform("visibilityWithLinks", map[string]any{"changes": changes, "links": links}, nil)
}
func Press(id string) error                 { return perform("press", id, nil) }
func AppInfo(path string) (App, error) { var a App; e := perform("app", path, &a); return a, e }
func AppInfos(paths []string) ([]App, error) {
	var apps []App
	e := perform("apps", paths, &apps)
	return apps, e
}
func ShowColor()                            { _ = perform("sample", nil, nil) }
func LastColor() string                     { var s string; _ = perform("color", nil, &s); return s }
func Login(enabled *bool) (string, error) {
	var s string
	e := perform("login", enabled, &s)
	return s, e
}
func Clipboard() (string, error) { var s string; err := perform("clip", nil, &s); return s, err }

type Telemetry struct {
	GPU, Temperature      float64
	Sensor, Thermal       string
	Level, Cycles, Health int
	Charging, AC, Battery bool
	Watts                 float64
	RX, TX                uint64
	Network               string
}

func Sensors(withTemperature bool) (Telemetry, error) {
	var v Telemetry
	err := perform("sensors", withTemperature, &v)
	return v, err
}
func TestRegistry(data []byte, sets map[string]bool) ([]byte, error) {
	var b []byte
	e := perform("fixture", map[string]any{"plist": data, "changes": sets}, &b)
	return b, e
}
func TestFoldRegistry(data []byte, sets map[string]bool, links map[string]string) ([]byte, error) {
	var b []byte
	e := perform("foldFixture", map[string]any{"plist": data, "changes": sets, "links": links}, &b)
	return b, e
}

func ReadSwitches() (Registry, error) {
	var v Registry
	err := perform("switches", nil, &v)
	return v, err
}
// PanelApps preserves input order and always resolves live application state.
// PNGs already decoded by the native panel need not cross the bridge again.
func PanelApps(items []string, byID bool, cached []string) ([]App, error) {
	if len(items) == 0 {
		return nil, nil
	}
	var apps []App
	err := perform("panelApps", map[string]any{"items": items, "byID": byID, "cached": cached}, &apps)
	return apps, err
}

func ChooseMenuFile(title, message string) (bool, error) {
	var selected bool
	err := perform("chooseMenuFile", map[string]string{"title": title, "message": message}, &selected)
	return selected, err
}

func RequestMenuAccess() (bool, error) {
	var granted bool
	err := perform("requestMenuAccess", nil, &granted)
	return granted, err
}

func ClearMenuBookmark() error {
	return perform("clearMenuBookmark", nil, nil)
}

func ReadKeychain(account string) (string, error) {
	var value string
	err := perform("readKeychain", account, &value)
	return value, err
}

func WriteKeychain(account, value string) error {
	return perform("writeKeychain", map[string]string{"account": account, "value": value}, nil)
}

type PlistMeta struct {
	Label                       string
	Program                     string
	ProgramArguments            []string
	AssociatedBundleIdentifiers []string
	Disabled                    bool
	RunAtLoad                   bool
	KeepAlive                   bool
	BundleID                    string
	BundleName                  string
	DisplayName                 string
}

type BundleSigning struct {
	TeamID    string
	AppGroups []string
}

func RunningIDs() ([]string, error) {
	var ids []string
	err := perform("runningIDs", nil, &ids)
	return ids, err
}

func InspectPlists(paths []string) (map[string]PlistMeta, error) {
	if len(paths) == 0 {
		return map[string]PlistMeta{}, nil
	}
	var out map[string]PlistMeta
	err := perform("inspectPlists", paths, &out)
	return out, err
}

func BrokenAliases(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return []string{}, nil
	}
	var out []string
	err := perform("brokenAliases", paths, &out)
	return out, err
}

func BundleSignings(paths []string) (map[string]BundleSigning, error) {
	if len(paths) == 0 {
		return map[string]BundleSigning{}, nil
	}
	var out map[string]BundleSigning
	err := perform("bundleSigning", paths, &out)
	return out, err
}
