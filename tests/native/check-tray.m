// Opt-in regression check. Limit AX actions and window metadata to the
// installed Menvia. Do not change any permissions or system preferences.
#import <Cocoa/Cocoa.h>
#import <ApplicationServices/ApplicationServices.h>

static pid_t target;
static id value(AXUIElementRef el, CFStringRef key) {
    CFTypeRef v = NULL;
    AXUIElementCopyAttributeValue(el, key, &v);
    return CFBridgingRelease(v);
}
static BOOL pressTray(AXUIElementRef el, int depth) {
    if (!el || depth > 5)
        return NO;
    pid_t pid = 0;
    if (AXUIElementGetPid(el, &pid) == kAXErrorSuccess && pid == target) {
        NSString *role = value(el, kAXRoleAttribute);
        if ([role isEqual:@"AXButton"] || [role isEqual:@"AXMenuBarItem"])
            return AXUIElementPerformAction(el, kAXPressAction) == kAXErrorSuccess;
    }
    for (id c in value(el, kAXChildrenAttribute))
        if (pressTray((__bridge AXUIElementRef)c, depth + 1))
            return YES;
    return NO;
}

static BOOL step(NSString *action, BOOL expectDashboard, BOOL expectPanel) {
    if ([action isEqual:@"tray"]) {
        NSRunningApplication *agent =
            [NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.MenuBarAgent"].firstObject;
        if (!agent)
            return NO;
        AXUIElementRef root = AXUIElementCreateApplication(agent.processIdentifier);
        NSArray *windows = value(root, kAXWindowsAttribute) ?: value(root, kAXChildrenAttribute);
        CFRelease(root);
        BOOL pressed = NO;
        for (id win in windows)
            if (pressTray((__bridge AXUIElementRef)win, 0)) {
                pressed = YES;
                break;
            }
        if (!pressed)
            return NO;
        [NSThread sleepForTimeInterval:1];
    }
    int dashboard = 0, panel = 0;
    NSArray *rows = CFBridgingRelease(CGWindowListCopyWindowInfo(kCGWindowListOptionOnScreenOnly,
                                                                kCGNullWindowID));
    for (NSDictionary *w in rows) {
        if ([w[(id)kCGWindowOwnerPID] intValue] != target)
            continue;
        CGRect r;
        if (!CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)w[(id)kCGWindowBounds], &r))
            continue;
        if (r.size.width >= 800 && r.size.height >= 550)
            dashboard++;
        if (r.size.width < 380 || r.size.width > 450 || r.size.height < 410)
            continue;
        panel++;
        if (![action isEqual:@"dashboard"])
            continue;
        AXUIElementRef sys = AXUIElementCreateSystemWide(), hit = NULL;
        AXUIElementCopyElementAtPosition(sys, r.origin.x + 72, CGRectGetMaxY(r) - 33, &hit);
        CFRelease(sys);
        id obj = CFBridgingRelease(hit);
        for (int i = 0; obj && i < 4; i++) {
            AXUIElementRef button = (__bridge AXUIElementRef)obj;
            pid_t pid = 0;
            if (AXUIElementGetPid(button, &pid) != kAXErrorSuccess || pid != target)
                return NO;
            NSString *label = value(button, kAXTitleAttribute) ?: value(button, kAXDescriptionAttribute);
            if ([value(button, kAXRoleAttribute) isEqual:@"AXButton"] &&
                ([label isEqual:@"打开主窗口"] || [label isEqual:@"Open dashboard"])) {
                if (AXUIElementPerformAction(button, kAXPressAction) != kAXErrorSuccess)
                    return NO;
                [NSThread sleepForTimeInterval:1];
                return step(@"dashboard shown", YES, NO);
            }
            obj = value(button, kAXParentAttribute);
        }
        return NO;
    }
    printf("%s dashboard=%d panel=%d\n", action.UTF8String, dashboard, panel);
    return dashboard == expectDashboard && panel == expectPanel;
}

int main(void) {
    @autoreleasepool {
        NSRunningApplication *app =
            [NSRunningApplication runningApplicationsWithBundleIdentifier:@"local.menvia.desktop"].firstObject;
        if (!app || ![app.bundleURL.path isEqual:@"/Applications/Menvia.app"] || !AXIsProcessTrusted())
            return 2;
        target = app.processIdentifier;
        return step(@"initial", NO, NO) && step(@"tray", NO, YES) && step(@"dashboard", YES, NO) &&
                       step(@"tray", NO, YES) && step(@"tray", NO, NO)
                   ? 0
                   : 1;
    }
}
