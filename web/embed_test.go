package web

import (
	"bytes"
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

// The requested product photograph must be embedded locally, never fetched at
// runtime. Both the original JPEG and the transparent UI derivative are part
// of the binary.
func TestEmbeddedSM809ProImageIsLocal(t *testing.T) {
	jpg, err := Files.ReadFile("assets/sm809pro.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(jpg, []byte{0xff, 0xd8}) {
		t.Fatal("embedded original mouse asset is not a JPEG")
	}
	if len(jpg) < 10_000 {
		t.Fatalf("embedded original mouse photo is unexpectedly small (%d bytes)", len(jpg))
	}
	png, err := Files.ReadFile("assets/sm809pro.png")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(png, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatal("embedded transparent mouse asset is not a PNG")
	}
	if len(png) < 10_000 {
		t.Fatalf("embedded transparent mouse photo is unexpectedly small (%d bytes)", len(png))
	}

	keys, err := Files.ReadFile("keys.js")
	if err != nil {
		t.Fatal(err)
	}
	keyText := string(keys)
	if !strings.Contains(keyText, "const SM809PRO_PHOTO = 'assets/sm809pro.png'") {
		t.Error("keys.js does not reference the embedded SM809 Pro photo")
	}
	for number := 1; number <= 18; number++ {
		if !strings.Contains(keyText, "\n  "+strconv.Itoa(number)+": { x:") {
			t.Errorf("SM809PRO_BUTTONS has no coordinates for physical button %d", number)
		}
	}
	app, err := Files.ReadFile("app.js")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(app), `src="${SM809PRO_PHOTO}"`) {
		t.Error("Keys UI does not render the local SM809 Pro photograph")
	}
	if !strings.Contains(string(app), `width="1024" height="1024"`) {
		t.Error("mouse photograph markup does not preserve its 1024x1024 aspect ratio")
	}
	all := keyText + string(app) + string(mustFile(t, "index.html")) + string(mustFile(t, "style.css"))
	for _, forbidden := range []string{"images-na.ssl-images-amazon.com", "61uTXVPziJL", "susercontent.com", "sm809-mouse.jpg", "sm809-mouse-dark.jpg", "SM809_MOUSE_PHOTO"} {
		if strings.Contains(all, forbidden) {
			t.Errorf("embedded UI still references a remote or superseded mouse image (%q)", forbidden)
		}
	}
}

// The production UI must not present protocol diagnostics or reverse-engineering
// notes. Those remain available through --diagnostics and the application log.
func TestEmbeddedUIHasNoProtocolDiagnostics(t *testing.T) {
	all := string(mustFile(t, "app.js")) + string(mustFile(t, "keys.js")) +
		string(mustFile(t, "index.html")) + string(mustFile(t, "style.css"))
	for _, forbidden := range []string{
		"feature report 5", "feature report 6", "report descriptor",
		"compatibility gate", "GET_FEATURE", "0xBF", "IAP",
		"Protocol fixtures", "reverse-engineer", "reference protocol",
		"No physical SM809 Pro was attached", "PID group",
	} {
		if strings.Contains(all, forbidden) {
			t.Errorf("embedded production UI exposes protocol diagnostics (%q)", forbidden)
		}
	}
}

// The removed LOD control must not remain anywhere in the production UI. The
// power-down interval is a fixed dropdown sourced from the server, never a
// free-form input.
func TestEmbeddedUIPowerDownIsADropdownAndHasNoLODControl(t *testing.T) {
	app := string(mustFile(t, "app.js"))
	for _, forbidden := range []string{
		`id="lod"`, "Lift-off distance", "lift-off distance", "draft.performance.lod",
		`id="sleepMin"`, "type=\"number\" id=\"sleepMin\"",
	} {
		if strings.Contains(app, forbidden) {
			t.Errorf("embedded UI still contains a removed control (%q)", forbidden)
		}
	}
	for _, required := range []string{
		`<span>Power down time</span><select id="powerDown">`,
		"sleepOptions", "performanceDefaults.sleepMinutes", "draft.performance.sleepMinutes",
	} {
		if !strings.Contains(app, required) {
			t.Errorf("embedded UI is missing the power-down dropdown wiring (%q)", required)
		}
	}
}

func mustFile(t *testing.T, name string) []byte {
	t.Helper()
	b, err := Files.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The UI must retain the original five-section navigation, now with Device.
func TestEmbeddedUIHasMainNavigation(t *testing.T) {
	app := string(mustFile(t, "app.js"))
	for _, id := range []string{"profiles", "keys", "performance", "lighting", "device"} {
		if !strings.Contains(app, "id: '"+id+"'") {
			t.Errorf("main navigation is missing %q", id)
		}
	}
	for _, label := range []string{"Profiles", "Keys", "Performance", "Lighting", "Device"} {
		if !strings.Contains(app, "label: '"+label+"'") {
			t.Errorf("main navigation label is missing %q", label)
		}
	}
}

// Macro support is a required SM809 Pro feature. Cursor movement must not be
// exposed because the stock firmware loses it.
func TestEmbeddedUIHasMacroSupportWithoutCursorMovement(t *testing.T) {
	app := string(mustFile(t, "app.js"))
	for _, required := range []string{
		"openMacroManager", "openMacroEditor", "newMacroTemplate", "macroButtonCode",
		"MacroButtonCode", "macro-events", "Key down", "Key up", "Delay",
	} {
		if !strings.Contains(app, required) {
			t.Errorf("macro UI is missing %q", required)
		}
	}
	if strings.Contains(app, "cursorMove") {
		t.Error("macro UI exposes cursor movement, which the stock firmware does not execute correctly")
	}
}

// The Keys page must show the local SM809 Pro photograph with a marker for
// every physical button and must keep the original locking convention.
func TestEmbeddedKeysMousePhotoAndMarkers(t *testing.T) {
	app := string(mustFile(t, "app.js"))
	for _, required := range []string{
		"mouse-photo", "mouse-marker", "mouse-hotspot", "data-slot", "lockedForButton",
		"Reset buttons", "SM809PRO_BUTTONS",
	} {
		if !strings.Contains(app, required) {
			t.Errorf("Keys UI is missing %q", required)
		}
	}
	for _, forbidden := range []string{"mouse-svg", "mouse-body", "SM809_MOUSE_SPOTS", "SM809_MOUSE_BUTTONS"} {
		if strings.Contains(app, forbidden) {
			t.Errorf("Keys UI still contains the old mouse image mapping (%q)", forbidden)
		}
	}
	// No Holtek identity may leak into the embedded SM809 Pro UI.
	for _, forbidden := range []string{"04d9", "a09f", "Holtek"} {
		if strings.Contains(app, forbidden) {
			t.Errorf("embedded UI still contains old Holtek identity (%q)", forbidden)
		}
	}
}

// The profile selector belongs to the shared header and switches profiles
// through the same active-profile state as the Profiles page.
func TestEmbeddedUIHasGlobalProfileSelector(t *testing.T) {
	index := string(mustFile(t, "index.html"))
	header := strings.Index(index, `<header id="top">`)
	layout := strings.Index(index, `<div class="layout">`)
	button := strings.Index(index, `id="profileBtn"`)
	if header < 0 || layout < 0 || button < 0 || button < header || button > layout {
		t.Fatal("the profile selector is not in the shared header before the page layout")
	}
	for _, required := range []string{`aria-haspopup="menu"`, `aria-expanded="false"`} {
		if !strings.Contains(index, required) {
			t.Errorf("header profile button is missing %q", required)
		}
	}
	app := string(mustFile(t, "app.js"))
	for _, required := range []string{"function openProfileMenu", "function switchProfile", "data-profile-option", "switchingProfile", "busyNow"} {
		if !strings.Contains(app, required) {
			t.Errorf("global profile selector is missing %q", required)
		}
	}
}

// The embedded UI must not depend on the removed Holtek driver or inject
// old identities into the API path.
func TestEmbeddedAssetsHaveNoOldIdentity(t *testing.T) {
	err := fs.WalkDir(Files, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		switch {
		case strings.HasSuffix(path, ".js"), strings.HasSuffix(path, ".html"), strings.HasSuffix(path, ".css"):
			data, err := Files.ReadFile(path)
			if err != nil {
				return err
			}
			text := strings.ToLower(string(data))
			for _, forbidden := range []string{"04d9", "a09f", "holtek"} {
				if strings.Contains(text, forbidden) {
					t.Errorf("embedded asset %s still references the old Holtek target (%q)", path, forbidden)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
