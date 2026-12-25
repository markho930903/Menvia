package mac

import (
	"bytes"
	"encoding/base64"
	"encoding/xml"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestSensors(t *testing.T) {
	v, e := Sensors(false)
	if e != nil || v.Temperature != -1 || v.Sensor != "" {
		t.Fatal(v, e)
	}
	v, e = Sensors(true)
	if e != nil || v.GPU > 100 || v.Temperature > 130 {
		t.Fatal(v, e)
	}
	t.Log(v)
}
func TestReadOnlyMenu(t *testing.T) {
	if os.Getenv("MENVIA_LIVE") != "1" {
		t.Skip("opt in to read the real catalog")
	}
	r, e := ReadMenu()
	if e != nil || len(r.Apps) == 0 || r.Source != "preferences" || r.Issue != "" {
		t.Fatal(e, r.Source, r.Issue)
	}
	t.Log("App count", len(r.Apps), "AX", r.Trusted)
}
func TestMutation(t *testing.T) {
	fixture := []byte(`<?xml version="1.0"?><plist version="1.0"><array><dict><key>bundle</key><dict><key>_0</key><string>test.id</string></dict></dict><dict><key>location</key><dict><key>bundle</key><dict><key>_0</key><string>test.id</string></dict></dict><key>isAllowed</key><true/><key>metadata</key><string>preserve</string></dict><dict/><dict/></array></plist>`)
	hidden, e := TestRegistry(fixture, map[string]bool{"test.id": false})
	if e != nil {
		t.Fatal(e)
	}
	restored, e := TestRegistry(hidden, map[string]bool{"test.id": true})
	if e != nil {
		t.Fatal(e)
	}
	for i, data := range [][]byte{hidden, restored} {
		c := exec.Command("/usr/bin/plutil", "-convert", "xml1", "-o", "-", "-")
		c.Stdin = bytes.NewReader(data)
		b, e := c.Output()
		if e != nil || !bytes.Contains(b, []byte("preserve")) || !bytes.Contains(b, []byte([]string{"<false/>", "<true/>"}[i])) {
			t.Fatal(string(b), e)
		}
	}
	if _, e = TestRegistry(fixture, map[string]bool{"other": false}); e == nil {
		t.Fatal("missing item accepted")
	}
}

func TestTrayHostVisibility(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	fixture := func(path string, allowed bool) []byte {
		var location bytes.Buffer
		u := url.URL{Scheme: "file", Path: path}
		if err := xml.EscapeText(&location, []byte(u.String())); err != nil {
			t.Fatal(err)
		}
		const owner = `<dict><key>bundle</key><dict><key>_0</key><string>terminal.host</string></dict></dict>`
		state := `<false/>`
		if allowed {
			state = `<true/>`
		}
		return []byte(`<plist version="1.0"><array>` + owner + `<dict><key>location</key>` + owner +
			`<key>isAllowed</key>` + state + `<key>menuItemLocations</key><array><dict/>` +
			`<dict><key>adhocBinary</key><dict><key>_0</key><dict><key>relative</key><string>` +
			location.String() + `</string></dict></dict></dict></array></dict></array></plist>`)
	}
	hide := map[string]bool{"terminal.host": false}
	if _, err := TestRegistry(fixture(exe, true), hide); err == nil {
		t.Error("hid the host of the current tray")
	}
	if _, err := TestRegistry(fixture(exe, false), map[string]bool{"terminal.host": true}); err != nil {
		t.Fatal("could not restore a previously hidden host", err)
	}
	if _, err := TestRegistry(fixture(filepath.Join(t.TempDir(), filepath.Base(exe)), true), hide); err != nil {
		t.Fatal("blocked an unrelated executable with the same name", err)
	}
}

func TestMenuFileEnvelope(t *testing.T) {
	const pair = `<plist version="1.0"><array><dict/><dict/></array></plist>`
	wrap := func(inner string) []byte {
		return []byte(`<plist version="1.0"><dict><key>trackedApplications</key><data>` + base64.StdEncoding.EncodeToString([]byte(inner)) + `</data></dict></plist>`)
	}
	var count int
	if err := perform("parseMenuFile", wrap(pair), &count); err != nil || count != 1 {
		t.Fatal(err, count)
	}
	for _, bad := range [][]byte{nil, []byte(pair), wrap("garbage"), wrap(`<plist version="1.0"><array><dict/></array></plist>`), []byte(`<plist version="1.0"><dict><key>trackedApplications</key><string>invalid</string></dict></plist>`)} {
		if err := perform("parseMenuFile", bad, &count); err == nil {
			t.Error("invalid menu envelope accepted")
		}
	}
}

func TestReadOnlyDiscovery(t *testing.T) {
	if os.Getenv("MENVIA_LIVE") != "1" {
		t.Skip("opt in to enumerate menu bar apps")
	}
	var r Registry
	if err := perform("discoverMenu", nil, &r); err != nil {
		t.Fatal(err)
	}
	t.Log("source", r.Source, "count", len(r.Apps), "trusted", r.Trusted)
	if r.Issue != "access" || len(r.Apps) == 0 || r.Trusted && r.Source != "accessibility" {
		t.Fatal("no usable discovery source")
	}
	seen := map[string]bool{}
	for _, app := range r.Apps {
		if app.ID == "" || app.ID == "local.menvia.desktop" || app.Allowed || seen[app.ID] {
			t.Fatal("invalid or actionable preview entry")
		}
		seen[app.ID] = true
	}
}

func TestCleanBridgeHelpers(t *testing.T) {
	ids, err := RunningIDs()
	if err != nil || len(ids) == 0 {
		t.Fatalf("RunningIDs: %v %v", len(ids), err)
	}
	dir := t.TempDir()
	plist := filepath.Join(dir, "test.plist")
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
	<key>Label</key><string>com.example.agent</string>
	<key>ProgramArguments</key><array><string>/usr/bin/true</string><string>--flag</string></array>
	<key>AssociatedBundleIdentifiers</key><string>com.example.app</string>
	<key>Disabled</key><true/>
	<key>RunAtLoad</key><true/>
	<key>CFBundleIdentifier</key><string>com.example.app</string>
	<key>CFBundleName</key><string>Example</string>
</dict></plist>`
	if err := os.WriteFile(plist, []byte(xml), 0600); err != nil {
		t.Fatal(err)
	}
	sym := filepath.Join(dir, "sym.plist")
	if err := os.Symlink(plist, sym); err != nil {
		t.Fatal(err)
	}
	parsed, err := InspectPlists([]string{plist, sym, filepath.Join(dir, "missing.plist")})
	if err != nil {
		t.Fatal(err)
	}
	meta, ok := parsed[plist]
	if !ok || meta.Label != "com.example.agent" || !meta.Disabled || !meta.RunAtLoad ||
		!slices.Equal(meta.AssociatedBundleIdentifiers, []string{"com.example.app"}) ||
		!slices.Equal(meta.ProgramArguments, []string{"/usr/bin/true", "--flag"}) {
		t.Fatalf("unexpected plist meta: %+v", meta)
	}
	if _, exists := parsed[sym]; exists {
		t.Fatal("symlink plist should not be parsed")
	}
	broken, err := BrokenAliases([]string{plist, sym})
	if err != nil || len(broken) != 0 {
		t.Fatalf("BrokenAliases unexpected: %v %v", broken, err)
	}
	if _, err := BundleSignings([]string{"/System/Applications/Notes.app"}); err != nil {
		t.Fatalf("BundleSignings: %v", err)
	}
}

func TestPanelAppsReusesOnlyMatchingIcons(t *testing.T) {
	ids := []string{"com.apple.finder", "local.menvia.missing-fixture", "com.apple.finder"}
	apps, err := PanelApps(ids, true, nil)
	if err != nil || len(apps) != len(ids) || apps[0].ID != ids[0] || apps[1].ID != ids[1] || apps[2].ID != ids[2] || apps[0].Path == "" || apps[0].Icon == "" {
		t.Fatal("missing app metadata or order mismatch", err, len(apps))
	}
	cached, err := PanelApps(ids, true, []string{apps[0].Path})
	if err != nil || len(cached) != len(ids) || cached[0].Icon != "" || cached[0].Name != apps[0].Name || cached[0].Path != apps[0].Path || cached[2].Icon != "" {
		t.Fatal("incorrect cache hit", err)
	}
	pins, err := PanelApps([]string{apps[0].Path}, false, []string{"/Applications/NotThis.app"})
	if err != nil || len(pins) != 1 || pins[0].Icon == "" || pins[0].ID != ids[0] {
		t.Fatal("incorrect pin lookup", err)
	}
}
