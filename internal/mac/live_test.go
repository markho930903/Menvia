package mac

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestOwnDisposableMenu(t *testing.T) {
	if os.Getenv("MENVIA_TEST_PROBE") != "yes" {
		t.Skip("requires disposable status fixture")
	}
	const id = "local.menvia.probe"
	enabled := func() bool {
		v, e := ReadMenu()
		if e != nil {
			t.Fatal(e)
		}
		for _, a := range v.Apps {
			if a.ID == id && a.Running {
				return a.Allowed
			}
		}
		t.Fatal("probe not registered")
		return false
	}
	expect := func(want string) {
		var got string
		for range 12 {
			b, e := exec.Command(os.Getenv("MENVIA_AX_PROBE")).Output()
			if e != nil {
				t.Fatal("probe check failed", e)
			}
			got = strings.TrimSpace(string(b))
			if got == want {
				t.Log(want)
				return
			}
			time.Sleep(300 * time.Millisecond)
		}
		t.Fatalf("wanted %s; got %s", want, got)
	}
	if !enabled() {
		t.Fatal("probe already disabled")
	}
	expect("visible")
	defer func() {
		if !enabled() {
			if e := SetMenu(map[string]bool{id: true}); e != nil {
				t.Error(e)
			}
		}
	}()
	if e := SetMenu(map[string]bool{id: false}); e != nil {
		t.Fatal(e)
	}
	expect("hidden")
	if enabled() {
		t.Fatal("preference not persisted")
	}
	if e := SetMenu(map[string]bool{id: true}); e != nil {
		t.Fatal(e)
	}
	expect("visible")
	if e := Press(id); e != nil {
		t.Fatal(e)
	}
	expect("pressed")
}

func TestDisposableProbeStaleRepair(t *testing.T) {
	if os.Getenv("MENVIA_TEST_PROBE") != "yes" {
		t.Skip("requires disposable status fixture")
	}
	const id = "local.menvia.probe"
	expect := func(want string) {
		t.Helper()
		var got string
		for range 15 {
			b, err := exec.Command(os.Getenv("MENVIA_AX_PROBE")).Output()
			if err != nil {
				t.Fatal("probe check failed", err)
			}
			got = strings.TrimSpace(string(b))
			if got == want || (want == "visible" && got == "pressed") {
				return
			}
			time.Sleep(250 * time.Millisecond)
		}
		t.Fatalf("wanted %s; got %s", want, got)
	}

	// Tiny scoped helper that mutates ONLY local.menvia.probe's record so we
	// can exercise the real CheckMenu/LinkMenu paths without adding test hooks to bridge.m.
	dir := t.TempDir()
	src := filepath.Join(dir, "probe_stale.m")
	bin := filepath.Join(dir, "probe_stale")
	code := `#import <Cocoa/Cocoa.h>
#import <dlfcn.h>
typedef CFPropertyListRef (*R)(CFStringRef, CFStringRef, CFStringRef, CFStringRef, CFStringRef);
typedef void (*W)(CFStringRef, CFPropertyListRef, CFStringRef, CFStringRef, CFStringRef, CFStringRef);
typedef Boolean (*S)(CFStringRef, CFStringRef, CFStringRef, CFStringRef);
int main(int argc, const char *argv[]) {
  @autoreleasepool {
    if (argc < 2) return 2;
    R r = dlsym(RTLD_DEFAULT, "_CFPreferencesCopyValueWithContainer");
    W w = dlsym(RTLD_DEFAULT, "_CFPreferencesSetValueWithContainer");
    S s = dlsym(RTLD_DEFAULT, "_CFPreferencesSynchronizeWithContainer");
    NSString *c = [@"~/Library/Group Containers/group.com.apple.controlcenter" stringByExpandingTildeInPath];
    #define D CFSTR("group.com.apple.controlcenter"), kCFPreferencesCurrentUser, kCFPreferencesAnyHost, (__bridge CFStringRef)c
    s(D);
    NSData *d = CFBridgingRelease(r(CFSTR("trackedApplications"), D));
    NSMutableArray *list = [NSPropertyListSerialization propertyListWithData:d options:NSPropertyListMutableContainers format:nil error:nil];
    NSUInteger idx = NSNotFound;
    for (NSUInteger i = 0; i < list.count; i += 2) {
      if ([list[i][@"bundle"][@"_0"] isEqual:@"local.menvia.probe"]) { idx = i; break; }
    }
    if (idx == NSNotFound) return 3;
    NSString *mode = [NSString stringWithUTF8String:argv[1]];
    NSMutableDictionary *rec = [list[idx + 1] mutableCopy];
    if ([mode isEqual:@"stale"]) {
      NSData *orig = [NSPropertyListSerialization dataWithPropertyList:rec format:NSPropertyListBinaryFormat_v1_0 options:0 error:nil];
      [orig writeToFile:[NSString stringWithUTF8String:argv[2]] atomically:YES];
      rec[@"isAllowed"] = @NO;
      rec[@"menuItemLocations"] = @[@{@"adhocBinary": @{@"_0": @{@"relative": @"file:///nonexistent/menvia-stale/MenuProbe"}}}];
    } else {
      NSData *orig = [NSData dataWithContentsOfFile:[NSString stringWithUTF8String:argv[2]]];
      rec = [NSPropertyListSerialization propertyListWithData:orig options:NSPropertyListMutableContainers format:nil error:nil];
    }
    list[idx + 1] = rec;
    NSData *out = [NSPropertyListSerialization dataWithPropertyList:list format:NSPropertyListBinaryFormat_v1_0 options:0 error:nil];
    w(CFSTR("trackedApplications"), (__bridge CFDataRef)out, D);
    return s(D) ? 0 : 4;
  }
}`
	if err := os.WriteFile(src, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("clang", "-fobjc-arc", "-framework", "Cocoa", src, "-o", bin).CombinedOutput(); err != nil {
		t.Fatalf("clang failed: %v\n%s", err, out)
	}
	backup := filepath.Join(dir, "orig.plist")
	if out, err := exec.Command(bin, "stale", backup).CombinedOutput(); err != nil {
		t.Fatalf("setup stale probe failed: %v\n%s", err, out)
	}
	defer func() {
		_ = exec.Command(bin, "restore", backup).Run()
		expect("visible")
	}()

	expect("visible")
	checks, err := CheckMenu([]string{id})
	if err != nil {
		t.Fatal(err)
	}
	chk, ok := checks[id]
	if !ok || !chk.Visible || !strings.HasPrefix(chk.StaleURL, "bin:") {
		t.Fatalf("expected Visible=true and bin: repair token for ad-hoc probe, got %+v ok=%v", chk, ok)
	}
	// Attaching the bin: link while isAllowed is already false must hide immediately.
	if err := LinkMenu(id, chk.StaleURL, true); err != nil {
		t.Fatalf("LinkMenu attach failed: %v", err)
	}
	expect("hidden")

	// Restore switch while link is still attached, then detach cleanly.
	if err := SetMenu(map[string]bool{id: true}); err != nil {
		t.Fatalf("SetMenu restore failed: %v", err)
	}
	expect("visible")
	if err := LinkMenu(id, chk.StaleURL, false); err != nil {
		t.Fatalf("LinkMenu detach failed: %v", err)
	}
	t.Log("stale ad-hoc probe repaired with bin: token and cleanly restored")
}
