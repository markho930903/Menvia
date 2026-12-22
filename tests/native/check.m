#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
// Read only the disposable app's own title, never any other app's text.
static id readAX(AXUIElementRef e, CFStringRef key) {
    CFTypeRef v = NULL;
    AXUIElementCopyAttributeValue(e, key, &v);
    return CFBridgingRelease(v);
}
static BOOL walk(AXUIElementRef el, pid_t probe, int depth) {
    if (!el || depth > 5)
        return NO;
    pid_t pid = 0;
    if (AXUIElementGetPid(el, &pid) == kAXErrorSuccess && pid == probe) {
        NSString *title = readAX(el, kAXTitleAttribute);
        if ([title isEqual:@"Ⓜ"] || [title isEqual:@"✓"]) {
            puts([title isEqual:@"✓"] ? "pressed" : "visible");
            return YES;
        }
    }
    for (id x in readAX(el, kAXChildrenAttribute))
        if (walk((__bridge AXUIElementRef)x, probe, depth + 1))
            return YES;
    return NO;
}
int main() {
    @autoreleasepool {
        if (!AXIsProcessTrusted())
            return 2;
        NSRunningApplication *p =
            [NSRunningApplication runningApplicationsWithBundleIdentifier:@"local.menvia.probe"]
                .firstObject;
        NSRunningApplication *agent =
            [NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.MenuBarAgent"]
                .firstObject;
        if (!p || !agent)
            return 3;
        AXUIElementRef bar = AXUIElementCreateApplication(agent.processIdentifier);
        NSArray *windows = readAX(bar, kAXWindowsAttribute);
        if (!windows.count)
            windows = readAX(bar, kAXChildrenAttribute);
        if (!windows.count)
            return 4;
        for (id win in windows)
            if (walk((__bridge AXUIElementRef)win, p.processIdentifier, 0))
                return 0;
        puts("hidden");
        return 0;
    }
}
