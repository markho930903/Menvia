#import <Cocoa/Cocoa.h>
static NSStatusItem *item;
@interface Target : NSObject
- (void)tapped:(id)sender;
@end
@implementation Target
- (void)tapped:(id)sender {
    item.button.title = @"✓";
    item.button.toolTip = @"Menvia probe opened";
}
@end
int main() {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        item = [NSStatusBar.systemStatusBar statusItemWithLength:NSVariableStatusItemLength];
        item.button.title = @"Ⓜ";
        item.button.toolTip = @"Menvia Probe";
        item.autosaveName = @"MenviaProbe";
        static Target *target;
        target = [Target new];
        item.button.target = target;
        item.button.action = @selector(tapped:);
        dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 32 * NSEC_PER_SEC), dispatch_get_main_queue(), ^{
            [NSApp terminate:nil];
        });
        [NSApp run];
    }
}
