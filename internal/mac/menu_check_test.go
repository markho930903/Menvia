package mac

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMenuChecksAndTemporaryLink(t *testing.T) {
	const id = "test.status"
	const key = "<dict><key>bundle</key><dict><key>_0</key><string>test.status</string></dict></dict>"
	path := filepath.Join(t.TempDir(), "missing")
	original := (&url.URL{Scheme: "file", Path: path}).String()
	binary := fmt.Sprintf("<dict><key>adhocBinary</key><dict><key>_0</key><dict><key>relative</key><string>%s</string></dict></dict></dict>", original)
	fixture := func(locations string, allowed bool) []byte {
		return fmt.Appendf(nil, `<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><%t/><key>menuItemLocations</key><array>%s</array><key>extra</key><string>keep</string></dict></array></plist>`, key, key, allowed, locations)
	}
	check := func(data []byte, owner string, complete bool) (MenuCheck, bool) {
		t.Helper()
		var results map[string]MenuCheck
		if err := perform("checkFixture", map[string]any{"plist": data, "ids": []string{id}, "owners": []string{owner}, "complete": complete}, &results); err != nil {
			t.Fatal(err)
		}
		v, ok := results[id]
		return v, ok
	}
	edit := func(data []byte, attach bool) ([]byte, error) {
		var result []byte
		err := perform("linkFixture", map[string]any{"plist": data, "id": id, "original": original, "attach": attach}, &result)
		return result, err
	}
	editWith := func(data []byte, token string, attach bool) ([]byte, error) {
		var result []byte
		err := perform("linkFixture", map[string]any{"plist": data, "id": id, "original": token, "attach": attach}, &result)
		return result, err
	}
	base := fixture(binary, false)
	if v, ok := check(base, id, true); !ok || !v.Visible || v.StaleURL != original {
		t.Fatal(v, ok)
	}
	if _, ok := check(base, "other", false); ok {
		t.Fatal("partial tree marked hidden")
	}
	if v, ok := check(base, "other", true); !ok || v.Visible || v.StaleURL != "" {
		t.Fatal(v, ok)
	}
	helper := "<dict><key>bundle</key><dict><key>_0</key><string>test.helper</string></dict></dict>"
	if v, ok := check(fixture(helper, false), "test.helper", true); !ok || !v.Visible || v.StaleURL != "" {
		t.Fatal("missed helper", v)
	}
	// Helper bundle missing self-location produces a canonical loc: token when directly visible.
	helperFixture := fixture(helper, false)
	hv, hok := check(helperFixture, id, true)
	if !hok || !hv.Visible || !strings.HasPrefix(hv.StaleURL, "loc:") || len(hv.StaleURL) != 68 {
		t.Fatalf("expected loc token for helper-only record: %+v ok=%v", hv, hok)
	}
	helperLinked, err := editWith(helperFixture, hv.StaleURL, true)
	if err != nil {
		t.Fatal("failed to attach self-location to helper-only record", err)
	}
	if v, _ := check(helperLinked, id, true); !v.Visible || v.StaleURL != "" {
		t.Fatal("expected no repeat repair for helper-only record", v)
	}
	helperRestored, err := editWith(helperLinked, hv.StaleURL, false)
	if err != nil {
		t.Fatal("failed to detach helper-only link", err)
	}
	if v, _ := check(helperRestored, id, true); v.StaleURL != hv.StaleURL {
		t.Fatalf("helper detach mismatch: got %+v want %q", v, hv.StaleURL)
	}
	// Reordered multi-entry record (binary + helper) should still match and round-trip.
	multiFixture := fixture(binary+helper, false)
	mv, mok := check(multiFixture, id, true)
	if !mok || !mv.Visible || !strings.HasPrefix(mv.StaleURL, "loc:") || len(mv.StaleURL) != 68 {
		t.Fatalf("expected loc token for multi-entry record: %+v ok=%v", mv, mok)
	}
	if mv2, _ := check(fixture(helper+binary, false), id, true); mv2.StaleURL != mv.StaleURL {
		t.Fatalf("loc token was not order-independent: %q vs %q", mv.StaleURL, mv2.StaleURL)
	}
	multiLinked, err := editWith(multiFixture, mv.StaleURL, true)
	if err != nil {
		t.Fatal("failed to attach self-location to multi-entry record", err)
	}
	if v, _ := check(multiLinked, id, true); !v.Visible || v.StaleURL != "" {
		t.Fatal("expected no repeat repair for multi-entry record", v)
	}
	multiRestored, err := editWith(fixture(helper+key+binary, true), mv.StaleURL, false)
	if err != nil {
		t.Fatal("failed to detach reordered multi-entry link", err)
	}
	multiHidden, err := TestRegistry(multiRestored, map[string]bool{id: false})
	if err != nil {
		t.Fatal("failed to disable multi-entry record", err)
	}
	if v, _ := check(multiHidden, id, true); v.StaleURL != mv.StaleURL {
		t.Fatalf("multi detach mismatch: got %+v want %q", v, mv.StaleURL)
	}
	// Empty menuItemLocations array should also produce a loc: token and round-trip.
	emptyFixture := fixture("", false)
	ev, eok := check(emptyFixture, id, true)
	if !eok || !ev.Visible || !strings.HasPrefix(ev.StaleURL, "loc:") || len(ev.StaleURL) != 68 {
		t.Fatalf("expected loc token for empty menuItemLocations: %+v ok=%v", ev, eok)
	}
	emptyLinked, err := editWith(emptyFixture, ev.StaleURL, true)
	if err != nil {
		t.Fatal("failed to attach self-location to empty record", err)
	}
	emptyRestored, err := editWith(emptyLinked, ev.StaleURL, false)
	if err != nil {
		t.Fatal("failed to detach empty record link", err)
	}
	if v, _ := check(emptyRestored, id, true); v.StaleURL != ev.StaleURL {
		t.Fatalf("empty detach mismatch: got %+v want %q", v, ev.StaleURL)
	}
	// Existing adhocBinary file on disk must still be repairable (e.g. VSCode / Electron).
	if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if v, ok := check(base, id, true); !ok || !v.Visible || v.StaleURL != original {
		t.Fatalf("existing adhocBinary should be repairable: %+v ok=%v", v, ok)
	}
	linked, err := edit(base, true)
	if err != nil || !bytes.Contains(linked, []byte("keep")) {
		t.Fatal(err, "missing metadata")
	}
	if v, _ := check(linked, id, true); !v.Visible || v.StaleURL != "" {
		t.Fatal("repeated repair", v)
	}
	restored, err := edit(linked, false)
	if v, _ := check(restored, id, true); err != nil || v.StaleURL != original {
		t.Fatal("lost original", v, err)
	}
	for _, data := range [][]byte{fixture(binary, true), fixture(helper, true), fixture(key, false), fixture("<dict/>", false), linked} {
		if _, err := edit(data, true); err == nil {
			t.Fatal("accepted unsafe repair")
		}
	}
	// Mismatched token must be rejected.
	if _, err := editWith(helperFixture, original, true); err == nil {
		t.Fatal("accepted mismatched token")
	}
	reversed, err := edit(fixture(key+binary, true), false)
	if err != nil {
		t.Fatal(err)
	}
	hidden, err := TestRegistry(reversed, map[string]bool{id: false})
	if err != nil {
		t.Fatal("failed to restore enabled switch", err)
	}
	if v, ok := check(hidden, id, true); !ok || v.StaleURL != original {
		t.Fatal("failed to detach reordered link", v)
	}
	changed := fixture(binary+key+helper, false)
	if got, err := edit(changed, false); err != nil || !bytes.Equal(changed, got) {
		t.Fatal("overwrote concurrent registration", err)
	}
	if got, err := editWith(changed, hv.StaleURL, false); err != nil || !bytes.Equal(changed, got) {
		t.Fatal("overwrote concurrent registration for loc token", err)
	}
	// Invalid token format must be rejected on detach.
	if _, err := editWith(linked, "invalid-token", false); err == nil {
		t.Fatal("accepted invalid detach token")
	}
}

func TestFoldRegistryAtomic(t *testing.T) {
	const id = "test.atomic"
	const key = "<dict><key>bundle</key><dict><key>_0</key><string>test.atomic</string></dict></dict>"
	const helper = "<dict><key>bundle</key><dict><key>_0</key><string>test.helper</string></dict></dict>"
	base := []byte(fmt.Sprintf(`<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><true/><key>menuItemLocations</key><array>%s</array><key>extra</key><string>keep</string></dict></array></plist>`, key, key, helper))
	disabled := []byte(fmt.Sprintf(`<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><false/><key>menuItemLocations</key><array>%s</array><key>extra</key><string>keep</string></dict></array></plist>`, key, key, helper))

	var checks map[string]MenuCheck
	if err := perform("checkFixture", map[string]any{"plist": disabled, "ids": []string{id}, "owners": []string{id}, "complete": true}, &checks); err != nil {
		t.Fatal(err)
	}
	token := checks[id].StaleURL
	if !strings.HasPrefix(token, "loc:") || len(token) != 68 {
		t.Fatalf("expected loc token, got %q", token)
	}

	// Atomic fold: set isAllowed=false AND attach self-location in one write.
	folded, err := TestFoldRegistry(base, map[string]bool{id: false}, map[string]string{id: token})
	if err != nil {
		t.Fatal("atomic fold failed", err)
	}
	if !bytes.Contains(folded, []byte("keep")) {
		t.Fatal("lost unknown metadata during atomic fold")
	}
	if err := perform("checkFixture", map[string]any{"plist": folded, "ids": []string{id}, "owners": []string{id}, "complete": true}, &checks); err != nil {
		t.Fatal(err)
	}
	if checks[id].StaleURL != "" {
		t.Fatalf("expected self-location attached after atomic fold, got %+v", checks[id])
	}

	// Reject mismatched token.
	if _, err := TestFoldRegistry(base, map[string]bool{id: false}, map[string]string{id: "loc:" + strings.Repeat("0", 64)}); err == nil {
		t.Fatal("accepted mismatched link token")
	}
	// Reject attaching link while leaving isAllowed=true.
	if _, err := TestFoldRegistry(base, nil, map[string]string{id: token}); err == nil {
		t.Fatal("accepted attaching link while isAllowed=true")
	}
	// Reject duplicate keys in plist.
	dup := []byte(fmt.Sprintf(`<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><true/><key>menuItemLocations</key><array>%s</array></dict>%s<dict><key>location</key>%s<key>isAllowed</key><true/><key>menuItemLocations</key><array>%s</array></dict></array></plist>`, key, key, helper, key, key, helper))
	if _, err := TestFoldRegistry(dup, map[string]bool{id: false}, map[string]string{id: token}); err == nil {
		t.Fatal("accepted duplicate keys")
	}
	// Reject hostsTray on fold.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		t.Fatal(err)
	}
	u := (&url.URL{Scheme: "file", Path: exe}).String()
	host := []byte(fmt.Sprintf(`<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><true/><key>menuItemLocations</key><array><dict><key>adhocBinary</key><dict><key>_0</key><dict><key>relative</key><string>%s</string></dict></dict></dict></array></dict></array></plist>`, key, key, u))
	if _, err := TestFoldRegistry(host, map[string]bool{id: false}, map[string]string{id: u}); err == nil {
		t.Fatal("accepted hostsTray on atomic fold")
	}
}

func TestReadOnlyMenuChecks(t *testing.T) {
	if os.Getenv("MENVIA_LIVE") != "1" {
		t.Skip("opt in to read current menu")
	}
	if id := os.Getenv("MENVIA_VISIBLE_BUNDLE"); id != "" && !ButtonsRestored([]string{id}) {
		t.Fatal("expected menu button missing")
	}
	r, err := ReadSwitches()
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, a := range r.Apps {
		if !a.Allowed {
			ids = append(ids, a.ID)
		}
	}
	if len(ids) == 0 {
		t.Skip("no disabled switches")
	}
	result, err := CheckMenu(ids)
	if err != nil {
		t.Fatal(err)
	}
	visible, stale := 0, 0
	for _, v := range result {
		if v.Visible {
			visible++
		}
		if v.StaleURL != "" {
			stale++
		}
	}
	t.Log("disabled", len(ids), "checked", len(result), "visible", visible, "stale", stale)
}

func TestHelperAndBinaryLinkTokens(t *testing.T) {
	const id = "test.parent"
	const helperID = "test.parent.helper"
	const key = "<dict><key>bundle</key><dict><key>_0</key><string>test.parent</string></dict></dict>"
	const helperLoc = "<dict><key>bundle</key><dict><key>_0</key><string>test.parent.helper</string></dict></dict>"
	stalePath := filepath.Join(t.TempDir(), "stale")
	staleURL := (&url.URL{Scheme: "file", Path: stalePath}).String()
	curPath := filepath.Join(t.TempDir(), "CurrentApp")
	curURL := (&url.URL{Scheme: "file", Path: curPath}).String()
	staleBin := fmt.Sprintf("<dict><key>adhocBinary</key><dict><key>_0</key><dict><key>relative</key><string>%s</string></dict></dict></dict>", staleURL)
	curBin := fmt.Sprintf("<dict><key>adhocBinary</key><dict><key>_0</key><dict><key>relative</key><string>%s</string></dict></dict></dict>", curURL)
	fixture := func(locations string, allowed bool) []byte {
		return fmt.Appendf(nil, `<plist version="1.0"><array>%s<dict><key>location</key>%s<key>isAllowed</key><%t/><key>menuItemLocations</key><array>%s</array><key>extra</key><string>keep</string></dict></array></plist>`, key, key, allowed, locations)
	}
	check := func(data []byte, extra map[string]any) (MenuCheck, bool) {
		t.Helper()
		payload := map[string]any{"plist": data, "ids": []string{id}, "owners": []string{}, "complete": true}
		for k, v := range extra {
			payload[k] = v
		}
		var results map[string]MenuCheck
		if err := perform("checkFixture", payload, &results); err != nil {
			t.Fatal(err)
		}
		v, ok := results[id]
		return v, ok
	}
	link := func(data []byte, token string, attach bool) ([]byte, error) {
		var result []byte
		err := perform("linkFixture", map[string]any{"plist": data, "id": id, "original": token, "attach": attach}, &result)
		return result, err
	}

	// 1. Nested helper detected via parentHelpers produces helper:<id>|<baseToken>.
	base := fixture(staleBin, false)
	v, ok := check(base, map[string]any{"parentHelpers": map[string][]string{id: {helperID}}})
	wantHelper := "helper:" + helperID + "|" + staleURL
	if !ok || !v.Visible || v.StaleURL != wantHelper {
		t.Fatalf("expected %q, got %+v ok=%v", wantHelper, v, ok)
	}
	linked, err := link(base, wantHelper, true)
	if err != nil || !bytes.Contains(linked, []byte("keep")) {
		t.Fatalf("helper attach failed: %v", err)
	}
	if _, err := link(linked, wantHelper, true); err == nil {
		t.Fatal("accepted duplicate helper attach")
	}
	if v2, _ := check(linked, map[string]any{"parentHelpers": map[string][]string{id: {helperID}}}); !v2.Visible || v2.StaleURL != "" {
		t.Fatalf("expected no repeat repair for already-linked helper: %+v", v2)
	}
	// Reordered detach still succeeds and restores exact base token.
	reordered := fixture(helperLoc+staleBin, true)
	detached, err := link(reordered, wantHelper, false)
	if err != nil {
		t.Fatalf("reordered helper detach failed: %v", err)
	}
	hidden, err := TestRegistry(detached, map[string]bool{id: false})
	if err != nil {
		t.Fatal(err)
	}
	if v3, _ := check(hidden, map[string]any{"parentHelpers": map[string][]string{id: {helperID}}}); v3.StaleURL != wantHelper {
		t.Fatalf("round-trip helper token mismatch: %+v", v3)
	}
	// Concurrent edit preserves both entries on detach.
	concurrent := fixture(helperLoc+key+staleBin, false)
	if got, err := link(concurrent, wantHelper, false); err != nil || !bytes.Equal(concurrent, got) {
		t.Fatalf("helper detach overwrote concurrent edit: %v", err)
	}

	// 2. helper:<id>|loc:<hash> when base already has self-location.
	selfBase := fixture(key, false)
	hv, hok := check(selfBase, map[string]any{"parentHelpers": map[string][]string{id: {helperID}}})
	if !hok || !hv.Visible || !strings.HasPrefix(hv.StaleURL, "helper:"+helperID+"|loc:") {
		t.Fatalf("expected helper|loc token, got %+v ok=%v", hv, hok)
	}
	hLinked, err := link(selfBase, hv.StaleURL, true)
	if err != nil {
		t.Fatalf("helper|loc attach failed: %v", err)
	}
	hDetached, err := link(hLinked, hv.StaleURL, false)
	if err != nil {
		t.Fatalf("helper|loc detach failed: %v", err)
	}
	if v4, _ := check(hDetached, map[string]any{"parentHelpers": map[string][]string{id: {helperID}}}); v4.StaleURL != hv.StaleURL {
		t.Fatalf("helper|loc round-trip mismatch: %+v vs %+v", v4, hv)
	}

	// 3. Ad-hoc owner directly visible emits bin:<exeURL>|<baseToken>.
	bv, bok := check(base, map[string]any{
		"owners":       []string{id},
		"ownerBinURLs": map[string]string{id: curURL},
		"adhocOwners":  []string{id},
	})
	wantBin := "bin:" + curURL + "|" + staleURL
	if !bok || !bv.Visible || bv.StaleURL != wantBin {
		t.Fatalf("expected %q, got %+v ok=%v", wantBin, bv, bok)
	}
	bLinked, err := link(base, wantBin, true)
	if err != nil {
		t.Fatalf("bin attach failed: %v", err)
	}
	// After attaching bin:, it must not offer the same bin: token again; if still
	// directly visible without self-location it falls back to loc:.
	v5, _ := check(bLinked, map[string]any{"owners": []string{id}, "ownerBinURLs": map[string]string{id: curURL}, "adhocOwners": []string{id}})
	if !v5.Visible || strings.HasPrefix(v5.StaleURL, "bin:") || !strings.HasPrefix(v5.StaleURL, "loc:") {
		t.Fatalf("expected loc: fallback after bin: attached, got %+v", v5)
	}
	bBoth, err := link(bLinked, v5.StaleURL, true)
	if err != nil {
		t.Fatalf("self-location fallback attach failed: %v", err)
	}
	if v6, _ := check(bBoth, map[string]any{"owners": []string{id}, "ownerBinURLs": map[string]string{id: curURL}, "adhocOwners": []string{id}}); !v6.Visible || v6.StaleURL != "" {
		t.Fatalf("expected no further repair once both bin: and self-location exist, got %+v", v6)
	}
	// Detach reordered bin link cleanly.
	bDetached, err := link(fixture(curBin+staleBin, true), wantBin, false)
	if err != nil {
		t.Fatalf("bin detach failed: %v", err)
	}
	if !bytes.Contains(bDetached, []byte(staleURL)) || bytes.Contains(bDetached, []byte(curURL)) {
		t.Fatal("bin detach did not remove only current binary URL")
	}

	// 4. exePaths detects visibility of a registered adhocBinary even when owner PID differs.
	ev, eok := check(fixture(curBin, false), map[string]any{"exePaths": []string{curPath}})
	if !eok || !ev.Visible {
		t.Fatalf("expected exePaths visibility match, got %+v ok=%v", ev, eok)
	}

	// 5. Reject unsafe/invalid helper and bin tokens.
	for _, bad := range []string{
		"helper:com.apple.controlcenter|" + staleURL,
		"helper:local.menvia.desktop|" + staleURL,
		"helper:bad|loc:short",
		"bin:file:///Volumes/Disk/App|" + staleURL,
		"bin:file:///Network/Share/App|" + staleURL,
		"bin:http://example.com/App|" + staleURL,
		"bin:file:///tmp/App|invalid",
	} {
		if _, err := link(base, bad, true); err == nil {
			t.Fatalf("accepted invalid token %q", bad)
		}
	}

	// 6. Atomic fold with helper: token works and verifies exact target location.
	helperFolded, err := TestFoldRegistry(fixture(staleBin, true), map[string]bool{id: false}, map[string]string{id: wantHelper})
	if err != nil {
		t.Fatalf("atomic fold with helper token failed: %v", err)
	}
	if !bytes.Contains(helperFolded, []byte(helperID)) {
		t.Fatal("atomic fold did not persist helper location")
	}
}
