#import <ApplicationServices/ApplicationServices.h>
#import <Cocoa/Cocoa.h>
#import <CommonCrypto/CommonDigest.h>
#import <IOKit/IOKitLib.h>
#import <Security/Security.h>
#import <ServiceManagement/ServiceManagement.h>
#import <dlfcn.h>
#import <errno.h>
#import <unistd.h>
#import <sys/stat.h>
#import <ifaddrs.h>
#import <net/if.h>
#import <net/if_dl.h>
#import <net/route.h>
#import <os/lock.h>
#import <string.h>
#import <sys/sysctl.h>

static NSString *const prefKey = @"trackedApplications";
static NSString *domain(void) {
    return [@"~/Library/Group "
            @"Containers/group.com.apple.controlcenter/Library/Preferences/group.com.apple.controlcenter"
        stringByExpandingTildeInPath];
}
static id fail(NSString *message) { return @{@"error" : message ?: @"操作失败"}; }
static id ok(id v) { return @{@"value" : v ?: [NSNull null]}; }
typedef CFPropertyListRef (*PreferenceReader)(CFStringRef, CFStringRef, CFStringRef, CFStringRef,
                                              CFStringRef);
typedef void (*PreferenceWriter)(CFStringRef, CFPropertyListRef, CFStringRef, CFStringRef, CFStringRef,
                                 CFStringRef);
typedef Boolean (*PreferenceSync)(CFStringRef, CFStringRef, CFStringRef, CFStringRef);
static PreferenceReader readPref;
static PreferenceWriter storePref;
static PreferenceSync syncPref;
static NSString *containerPath;
static BOOL bindPreferences(void) {
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        readPref = dlsym(RTLD_DEFAULT, "_CFPreferencesCopyValueWithContainer");
        storePref = dlsym(RTLD_DEFAULT, "_CFPreferencesSetValueWithContainer");
        syncPref = dlsym(RTLD_DEFAULT, "_CFPreferencesSynchronizeWithContainer");
        containerPath =
            [@"~/Library/Group Containers/group.com.apple.controlcenter" stringByExpandingTildeInPath];
    });
    return readPref && syncPref;
}
#define MV_DOMAIN                                                                                          \
    CFSTR("group.com.apple.controlcenter"), kCFPreferencesCurrentUser, kCFPreferencesAnyHost,              \
        (__bridge CFStringRef)containerPath
static NSString *plistPath(void) { return [domain() stringByAppendingString:@".plist"]; }

// The preferences service and the file picker grant different capabilities.
// Only a synchronized preference value can be used as a mutation baseline.
static NSURL *selection(void);
static NSData *readData(void) {
    if (!selection() && ![NSFileManager.defaultManager isReadableFileAtPath:plistPath()])
        return nil;
    if (!bindPreferences() || !syncPref(MV_DOMAIN))
        return nil;
    id data = CFBridgingRelease(readPref((__bridge CFStringRef)prefKey, MV_DOMAIN));
    return [data isKindOfClass:NSData.class] ? data : nil;
}
static NSData *trackedData(NSData *outer) {
    if (!outer.length)
        return nil;
    id fields = [NSPropertyListSerialization propertyListWithData:outer options:0 format:nil error:nil];
    if (![fields isKindOfClass:NSDictionary.class])
        return nil;
    id data = fields[prefKey];
    return [data isKindOfClass:NSData.class] ? data : nil;
}

// An explicit selection grants access to this file only. Keep the original
// NSURL alive for the session, including any scope supplied by AppKit.
static NSURL *selectedFile;
static BOOL selectedScope;
static NSURL *selection(void) {
    @synchronized(NSFileManager.defaultManager) {
        return selectedFile;
    }
}
static NSString *bookmarkFilePath(void) {
    return [@"~/Library/Application Support/Menvia/menu.bookmark" stringByExpandingTildeInPath];
}
static void saveMenuBookmark(NSURL *url) {
    if (!url)
        return;
    NSData *data = [url bookmarkDataWithOptions:NSURLBookmarkCreationWithSecurityScope
                 includingResourceValuesForKeys:nil
                                  relativeToURL:nil
                                          error:nil];
    if (!data)
        data = [url bookmarkDataWithOptions:0
             includingResourceValuesForKeys:nil
                              relativeToURL:nil
                                      error:nil];
    if (!data.length)
        return;
    NSString *path = bookmarkFilePath();
    [NSFileManager.defaultManager createDirectoryAtPath:path.stringByDeletingLastPathComponent
                            withIntermediateDirectories:YES
                                             attributes:@{NSFilePosixPermissions : @0700}
                                                  error:nil];
    [data writeToFile:path atomically:YES];
}
static id acceptMenuFile(NSURL *url);
static void restoreMenuBookmark(void) {
    if (selection())
        return;
    NSString *path = bookmarkFilePath();
    NSData *data = [NSData dataWithContentsOfFile:path];
    if (!data.length)
        return;
    BOOL stale = NO;
    NSURL *url = [NSURL URLByResolvingBookmarkData:data
                                           options:(NSURLBookmarkResolutionWithSecurityScope |
                                                    NSURLBookmarkResolutionWithoutUI)
                                     relativeToURL:nil
                               bookmarkDataIsStale:&stale
                                             error:nil];
    if (!url)
        url = [NSURL URLByResolvingBookmarkData:data
                                        options:NSURLBookmarkResolutionWithoutUI
                                  relativeToURL:nil
                            bookmarkDataIsStale:&stale
                                          error:nil];
    if (!url || ![[acceptMenuFile(url) objectForKey:@"value"] boolValue]) {
        [NSFileManager.defaultManager removeItemAtPath:path error:nil];
        return;
    }
    if (stale)
        saveMenuBookmark(url);
}
static void clearMenuBookmark(void) {
    @synchronized(NSFileManager.defaultManager) {
        if (selectedScope)
            [selectedFile stopAccessingSecurityScopedResource];
        selectedFile = nil;
        selectedScope = NO;
    }
    [NSFileManager.defaultManager removeItemAtPath:bookmarkFilePath() error:nil];
}
static BOOL hasTeamIdentifier(void) {
    SecCodeRef selfCode = NULL;
    if (SecCodeCopySelf(kSecCSDefaultFlags, &selfCode) != errSecSuccess || !selfCode)
        return NO;
    CFDictionaryRef info = NULL;
    OSStatus status = SecCodeCopySigningInformation(selfCode, kSecCSSigningInformation, &info);
    CFRelease(selfCode);
    if (status != errSecSuccess || !info)
        return NO;
    NSDictionary *dict = CFBridgingRelease(info);
    NSString *team = dict[(__bridge NSString *)kSecCodeInfoTeamIdentifier];
    return [team isKindOfClass:NSString.class] && team.length > 0;
}
static id readKeychain(NSString *account) {
    if (![account isKindOfClass:NSString.class] || !account.length)
        return fail(@"无效钥匙串账户");
    NSDictionary *query = @{
        (__bridge id)kSecClass : (__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService : @"local.menvia.desktop.commercial",
        (__bridge id)kSecAttrAccount : account,
        (__bridge id)kSecAttrSynchronizable : (__bridge id)kCFBooleanFalse,
        (__bridge id)kSecUseAuthenticationUI : (__bridge id)kSecUseAuthenticationUISkip,
        (__bridge id)kSecReturnData : @YES,
        (__bridge id)kSecMatchLimit : (__bridge id)kSecMatchLimitOne,
    };
    CFTypeRef result = NULL;
    OSStatus status = SecItemCopyMatching((__bridge CFDictionaryRef)query, &result);
    if (status != errSecSuccess || !result)
        return ok(@"");
    NSData *data = CFBridgingRelease(result);
    if (![data isKindOfClass:NSData.class])
        return ok(@"");
    NSString *str = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
    return ok(str ?: @"");
}
static id writeKeychain(NSDictionary *args) {
    NSString *account = args[@"account"];
    NSString *value = args[@"value"];
    if (![account isKindOfClass:NSString.class] || !account.length || ![value isKindOfClass:NSString.class])
        return fail(@"无效钥匙串参数");
    BOOL optIn = [NSProcessInfo.processInfo.environment[@"MENVIA_KEYCHAIN"] isEqual:@"1"];
    if (!hasTeamIdentifier() && !optIn)
        return ok(@NO);
    NSData *data = [value dataUsingEncoding:NSUTF8StringEncoding];
    NSDictionary *query = @{
        (__bridge id)kSecClass : (__bridge id)kSecClassGenericPassword,
        (__bridge id)kSecAttrService : @"local.menvia.desktop.commercial",
        (__bridge id)kSecAttrAccount : account,
        (__bridge id)kSecAttrSynchronizable : (__bridge id)kCFBooleanFalse,
        (__bridge id)kSecUseAuthenticationUI : (__bridge id)kSecUseAuthenticationUISkip,
    };
    OSStatus status = SecItemUpdate((__bridge CFDictionaryRef)query,
                                    (__bridge CFDictionaryRef) @{(__bridge id)kSecValueData : data});
    if (status == errSecItemNotFound) {
        NSMutableDictionary *add = [query mutableCopy];
        add[(__bridge id)kSecValueData] = data;
        add[(__bridge id)kSecAttrAccessible] = (__bridge id)kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly;
        status = SecItemAdd((__bridge CFDictionaryRef)add, NULL);
    }
    if (status != errSecSuccess)
        return ok(@NO);
    return ok(@YES);
}
static NSArray *records(NSData *data);
static id acceptMenuFile(NSURL *url) {
    if (!url.isFileURL || ![url.URLByStandardizingPath.path isEqual:plistPath()])
        return fail(@"未选择指定的菜单栏配置文件");
    BOOL scoped = [url startAccessingSecurityScopedResource];
    NSData *raw = [NSData dataWithContentsOfURL:url options:0 error:nil];
    if (!raw || !records(trackedData(raw))) {
        if (scoped)
            [url stopAccessingSecurityScopedResource];
        return fail(raw ? @"控制中心列表格式无法识别" : @"系统仍未允许读取控制中心列表");
    }
    @synchronized(NSFileManager.defaultManager) {
        if (selectedScope)
            [selectedFile stopAccessingSecurityScopedResource];
        selectedFile = url;
        selectedScope = scoped;
    }
    return ok(@YES);
}
static id chooseMenuFile(NSDictionary *labels) {
    __block NSURL *url;
    void (^choose)(void) = ^{
        NSOpenPanel *panel = NSOpenPanel.openPanel;
        panel.title = labels[@"title"];
        panel.message = labels[@"message"];
        panel.canChooseDirectories = NO;
        panel.canChooseFiles = YES;
        panel.allowsMultipleSelection = NO;
        panel.showsHiddenFiles = YES;
        panel.directoryURL = [NSURL fileURLWithPath:plistPath().stringByDeletingLastPathComponent
                                        isDirectory:YES];
        panel.canDownloadUbiquitousContents = NO;
        if ([panel runModal] == NSModalResponseOK)
            url = panel.URL;
    };
    if (NSThread.isMainThread)
        choose();
    else
        dispatch_sync(dispatch_get_main_queue(), choose);
    if (!url)
        return ok(@NO);
    id res = acceptMenuFile(url);
    if ([res[@"value"] boolValue])
        saveMenuBookmark(url);
    return res;
}
static NSArray *records(NSData *data) {
    if (!data.length)
        return nil;
    id list = [NSPropertyListSerialization propertyListWithData:data
                                                        options:NSPropertyListMutableContainers
                                                         format:nil
                                                          error:nil];
    if (![list isKindOfClass:NSArray.class] || [list count] % 2)
        return nil;
    return list;
}
static NSString *identity(NSArray *a, NSUInteger i) {
    id k = a[i], v = a[i + 1];
    if (![k isKindOfClass:NSDictionary.class] || ![v isKindOfClass:NSDictionary.class] ||
        ![k[@"bundle"] isKindOfClass:NSDictionary.class])
        return nil;
    NSString *ident = k[@"bundle"][@"_0"];
    if (![ident isKindOfClass:NSString.class] || !ident.length || ![k isEqual:v[@"location"]] ||
        ![v[@"isAllowed"] isKindOfClass:NSNumber.class])
        return nil;
    return ident;
}
// An unbundled launch can register our status item under the terminal's
// bundle ID. Only the current executable identifies that shared switch.
static BOOL hostsTray(NSDictionary *record) {
    NSArray *locations = record[@"menuItemLocations"];
    if (![locations isKindOfClass:NSArray.class])
        return NO;
    NSURL *executable = NSBundle.mainBundle.executableURL;
    for (id location in locations) {
        if (![location isKindOfClass:NSDictionary.class])
            continue;
        id binary = location[@"adhocBinary"];
        id value = [binary isKindOfClass:NSDictionary.class] ? binary[@"_0"] : nil;
        id path = [value isKindOfClass:NSDictionary.class] ? value[@"relative"] : nil;
        if (![path isKindOfClass:NSString.class])
            continue;
        NSURL *url = [NSURL URLWithString:path];
        if (url.isFileURL && [url.lastPathComponent isEqual:executable.lastPathComponent] &&
            [url.URLByResolvingSymlinksInPath.path isEqual:executable.URLByResolvingSymlinksInPath.path])
            return YES;
    }
    return NO;
}
// Never replace the outer preference file. Edit only existing, recognized
// boolean values (and optional missing self-bundle links) in the nested binary
// plist and preserve unknown records.
static NSString *missingSelfToken(NSDictionary *record);
static NSString *locationsToken(id locations);
static BOOL hasSelfLocation(NSDictionary *record);
static BOOL parseLinkToken(NSString *token, NSDictionary *record, NSDictionary **targetLocOut,
                           NSString **baseTokenOut);
static NSData *editTracked(NSData *base, NSDictionary *updates, NSDictionary *links) {
    NSArray *list = records(base);
    if (!list)
        return nil;
    NSMutableSet *pending = updates.count ? [NSMutableSet setWithArray:updates.allKeys] : [NSMutableSet set];
    NSMutableSet *pendingLinks = links.count ? [NSMutableSet setWithArray:links.allKeys] : [NSMutableSet set];
    NSMutableSet *seen = [NSMutableSet setWithCapacity:list.count / 2];
    for (NSUInteger i = 0; i < list.count; i += 2) {
        NSString *key = identity(list, i);
        if (!key)
            continue;
        BOOL hasUpdate = updates[key] != nil;
        BOOL hasLink = links[key] != nil;
        if (!hasUpdate && !hasLink)
            continue;
        if ([seen containsObject:key] || [key hasPrefix:@"com.apple."] ||
            [key isEqual:NSBundle.mainBundle.bundleIdentifier] || [key isEqual:@"local.menvia.desktop"])
            return nil;
        [seen addObject:key];
        NSMutableDictionary *record = list[i + 1];
        if (hasUpdate) {
            if (![pending containsObject:key])
                return nil;
            [pending removeObject:key];
            BOOL want = [updates[key] boolValue];
            if (!want && hostsTray(record))
                return nil;
            if ([record[@"isAllowed"] boolValue] == want)
                return nil;
            record[@"isAllowed"] = @(want);
        }
        if (hasLink) {
            if (![pendingLinks containsObject:key])
                return nil;
            [pendingLinks removeObject:key];
            NSString *token = links[key];
            NSDictionary *targetLoc = nil;
            NSString *baseToken = nil;
            if (!parseLinkToken(token, record, &targetLoc, &baseToken) ||
                [record[@"isAllowed"] boolValue] || hostsTray(record))
                return nil;
            id rawLocations = record[@"menuItemLocations"];
            if (rawLocations && ![rawLocations isKindOfClass:NSArray.class])
                return nil;
            NSArray *locations = [rawLocations isKindOfClass:NSArray.class] ? rawLocations : @[];
            if ([locations containsObject:targetLoc])
                return nil;
            if (![locationsToken(locations) isEqual:baseToken])
                return nil;
            record[@"menuItemLocations"] = [locations arrayByAddingObject:targetLoc];
        }
    }
    if (pending.count || pendingLinks.count)
        return nil;
    return [NSPropertyListSerialization dataWithPropertyList:list
                                                      format:NSPropertyListBinaryFormat_v1_0
                                                     options:0
                                                       error:nil];
}
static NSData *edited(NSData *base, NSDictionary *updates) {
    return editTracked(base, updates, nil);
}
static NSString *appIcon(NSString *path) {
    if (!path.length)
        return @"";
    static NSCache *cache;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        cache = [NSCache new];
        cache.countLimit = 230;
    });
    NSString *prior = [cache objectForKey:path];
    if (prior)
        return prior;
    NSImage *icon = [NSWorkspace.sharedWorkspace iconForFile:path];
    NSBitmapImageRep *rep = [[NSBitmapImageRep alloc] initWithBitmapDataPlanes:NULL
                                                                    pixelsWide:64
                                                                    pixelsHigh:64
                                                                 bitsPerSample:8
                                                               samplesPerPixel:4
                                                                      hasAlpha:YES
                                                                      isPlanar:NO
                                                                colorSpaceName:NSCalibratedRGBColorSpace
                                                                   bytesPerRow:0
                                                                  bitsPerPixel:0];
    if (!icon || !rep)
        return @"";
    [NSGraphicsContext saveGraphicsState];
    NSGraphicsContext.currentContext = [NSGraphicsContext graphicsContextWithBitmapImageRep:rep];
    NSGraphicsContext.currentContext.imageInterpolation = NSImageInterpolationHigh;
    [icon drawInRect:NSMakeRect(0, 0, 64, 64)];
    [NSGraphicsContext restoreGraphicsState];
    NSString *b = [[rep representationUsingType:NSBitmapImageFileTypePNG
                                     properties:@{}] base64EncodedStringWithOptions:0];
    if (!b)
        return @"";
    NSString *result = [@"data:image/png;base64," stringByAppendingString:b];
    [cache setObject:result forKey:path];
    return result;
}
static NSDictionary<NSString *, NSRunningApplication *> *runningAppMap(void) {
    NSArray<NSRunningApplication *> *all = NSWorkspace.sharedWorkspace.runningApplications;
    NSMutableDictionary<NSString *, NSRunningApplication *> *map =
        [NSMutableDictionary dictionaryWithCapacity:all.count];
    for (NSRunningApplication *app in all) {
        NSString *ident = app.bundleIdentifier;
        if (ident.length && !map[ident])
            map[ident] = app;
    }
    return map;
}
static NSDictionary *appInfoWithRunning(NSString *ident, NSString *path, BOOL allowed,
                                        NSDictionary<NSString *, NSRunningApplication *> *running,
                                        NSSet<NSString *> *cachedIcons) {
    NSRunningApplication *live = nil;
    if (ident.length)
        live = running ? running[ident]
                       : [NSRunningApplication runningApplicationsWithBundleIdentifier:ident].firstObject;
    NSURL *url = path.length ? [NSURL fileURLWithPath:path]
                             : live.bundleURL ?: [NSWorkspace.sharedWorkspace URLForApplicationWithBundleIdentifier:ident];
    if (!ident.length && url) {
        ident = [NSBundle bundleWithURL:url].bundleIdentifier;
        if (ident.length)
            live = running ? running[ident]
                           : [NSRunningApplication runningApplicationsWithBundleIdentifier:ident].firstObject;
    }
    NSString *name = live.localizedName;
    if (!name.length && url)
        name = [NSFileManager.defaultManager displayNameAtPath:url.path].stringByDeletingPathExtension;
    return @{
        @"ID" : ident ?: @"",
        @"Path" : url.path ?: @"",
        @"Name" : name ?: ident ?: @"",
        @"Icon" : url.path && [cachedIcons containsObject:url.path] ? @"" : appIcon(url.path),
        @"Allowed" : @(allowed),
        @"Running" : (live ? @YES : @NO)
    };
}
static NSDictionary *appInfo(NSString *ident, NSString *path, BOOL allowed) {
    return appInfoWithRunning(ident, path, allowed, nil, nil);
}
static id attr(AXUIElementRef e, CFStringRef key);

static BOOL thirdParty(NSString *key) {
    return key.length && ![key hasPrefix:@"com.apple."] && ![key isEqual:@"local.menvia.desktop"] &&
           ![key isEqual:NSBundle.mainBundle.bundleIdentifier];
}

static NSString *enclosingAppBundleID(NSRunningApplication *app) {
    if (!app)
        return nil;
    NSString *path = app.bundleURL.path ?: app.executableURL.path;
    if (!path.length)
        return nil;
    NSRange range = [path rangeOfString:@".app/"];
    if (range.location == NSNotFound)
        return nil;
    NSString *outerPath = [path substringToIndex:range.location + 4];
    NSString *parentID = [NSBundle bundleWithPath:outerPath].bundleIdentifier;
    if (!thirdParty(parentID) || [parentID isEqual:app.bundleIdentifier])
        return nil;
    return parentID;
}

static NSString *resolvedFilePath(NSString *fileURL) {
    if (![fileURL isKindOfClass:NSString.class] || ![fileURL hasPrefix:@"file:///"])
        return nil;
    NSURL *url = [NSURL URLWithString:fileURL];
    if (!url.isFileURL || url.host.length || !url.path.isAbsolutePath)
        return nil;
    return url.URLByResolvingSymlinksInPath.path;
}

static BOOL isAdhocApp(NSRunningApplication *app) {
    NSURL *url = app.bundleURL ?: app.executableURL;
    if (!url.isFileURL)
        return NO;
    SecStaticCodeRef code = NULL;
    if (SecStaticCodeCreateWithPath((__bridge CFURLRef)url, kSecCSDefaultFlags, &code) != errSecSuccess || !code)
        return NO;
    CFDictionaryRef info = NULL;
    OSStatus st = SecCodeCopySigningInformation(code, kSecCSSigningInformation, &info);
    CFRelease(code);
    if (st != errSecSuccess || !info)
        return NO;
    NSDictionary *dict = CFBridgingRelease(info);
    NSString *team = dict[(__bridge NSString *)kSecCodeInfoTeamIdentifier];
    return !([team isKindOfClass:NSString.class] && team.length > 0);
}

static NSArray<NSRunningApplication *> *runningNestedHelpers(NSString *parentID) {
    if (!thirdParty(parentID))
        return @[];
    NSMutableArray<NSRunningApplication *> *helpers = [NSMutableArray array];
    for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
        if (thirdParty(app.bundleIdentifier) && [enclosingAppBundleID(app) isEqual:parentID])
            [helpers addObject:app];
    }
    return helpers;
}

// MenuBarAgent hosts remote status buttons. Read only their roles and PIDs,
// and only if Accessibility is already granted. Never press a button here.
typedef struct {
    int remaining;
    BOOL sawButton;
    CFAbsoluteTime deadline;
} MenuScan;

static BOOL collectOwners(AXUIElementRef element, pid_t agentPid, NSMutableOrderedSet *owners,
                          NSMutableSet *exePaths, NSMutableDictionary *parentHelpers,
                          NSMutableDictionary *ownerBinURLs, NSMutableSet *adhocOwners,
                          int depth, MenuScan *scan) {
    if (!element || depth > 6 || --scan->remaining < 0 || CFAbsoluteTimeGetCurrent() > scan->deadline)
        return NO;
    pid_t pid = 0;
    if (AXUIElementGetPid(element, &pid) != kAXErrorSuccess)
        return NO;
    if (pid != 0 && pid != agentPid) {
        scan->sawButton = YES;
        NSRunningApplication *app = [NSRunningApplication runningApplicationWithProcessIdentifier:pid];
        NSString *bid = app.bundleIdentifier;
        if (thirdParty(bid)) {
            [owners addObject:bid];
            if (ownerBinURLs && app.executableURL.isFileURL && !ownerBinURLs[bid]) {
                NSString *exeURL = app.executableURL.absoluteString;
                if (exeURL.length)
                    ownerBinURLs[bid] = exeURL;
            }
            if (adhocOwners && isAdhocApp(app))
                [adhocOwners addObject:bid];
        }
        NSString *resolvedExe = app.executableURL.URLByResolvingSymlinksInPath.path;
        if (exePaths && resolvedExe.length)
            [exePaths addObject:resolvedExe];
        if (parentHelpers) {
            NSString *parentID = enclosingAppBundleID(app);
            if (parentID.length && thirdParty(bid)) {
                NSMutableOrderedSet *set = parentHelpers[parentID];
                if (!set) {
                    set = [NSMutableOrderedSet orderedSet];
                    parentHelpers[parentID] = set;
                }
                [set addObject:bid];
            }
        }
        // Never recurse into third-party status item internals.
        return YES;
    }
    AXUIElementSetMessagingTimeout(element, 0.2);
    NSString *role = attr(element, kAXRoleAttribute);
    if (!role)
        return NO;
    if ([role isEqual:@"AXButton"] || [role isEqual:@"AXMenuBarItem"] || [role isEqual:@"AXMenuButton"])
        scan->sawButton = YES;
    CFTypeRef children = NULL;
    AXError err = AXUIElementCopyAttributeValue(element, kAXChildrenAttribute, &children);
    NSArray *items = CFBridgingRelease(children);
    if (err != kAXErrorSuccess)
        return err == kAXErrorNoValue || err == kAXErrorAttributeUnsupported;
    BOOL complete = YES;
    for (id child in items)
        if (!collectOwners((__bridge AXUIElementRef)child, agentPid, owners, exePaths, parentHelpers,
                           ownerBinURLs, adhocOwners, depth + 1, scan))
            complete = NO;
    return complete;
}

// Never use background candidates to infer visibility. An inaccessible or
// truncated tree may prove presence but cannot prove absence.
static BOOL scanMenuBar(NSMutableOrderedSet *owners, NSMutableSet *exePaths,
                        NSMutableDictionary *parentHelpers, NSMutableDictionary *ownerBinURLs,
                        NSMutableSet *adhocOwners) {
    BOOL complete = YES;
    NSArray *agents = [NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.MenuBarAgent"];
    MenuScan scan = {1200, NO, CFAbsoluteTimeGetCurrent() + 2.0};
    for (NSRunningApplication *agent in agents) {
        pid_t agentPid = agent.processIdentifier;
        AXUIElementRef bar = AXUIElementCreateApplication(agentPid);
        AXUIElementSetMessagingTimeout(bar, 0.25);
        NSArray *windows = attr(bar, kAXWindowsAttribute);
        if (!windows.count)
            windows = attr(bar, kAXChildrenAttribute);
        if (!windows.count)
            complete = NO;
        for (id window in windows)
            if (!collectOwners((__bridge AXUIElementRef)window, agentPid, owners, exePaths, parentHelpers,
                               ownerBinURLs, adhocOwners, 0, &scan))
                complete = NO;
        CFRelease(bar);
    }
    return complete && scan.sawButton;
}

static BOOL menuOwners(NSMutableOrderedSet *owners) {
    return scanMenuBar(owners, nil, nil, nil, nil);
}

static NSString *singleBinary(id locations) {
    if (![locations isKindOfClass:NSArray.class] || [locations count] != 1)
        return nil;
    id item = locations[0];
    if (![item isKindOfClass:NSDictionary.class] || [item count] != 1)
        return nil;
    id binary = item[@"adhocBinary"];
    id value = [binary isKindOfClass:NSDictionary.class] ? binary[@"_0"] : nil;
    id url = [value isKindOfClass:NSDictionary.class] ? value[@"relative"] : nil;
    return [url isKindOfClass:NSString.class] ? url : nil;
}

static BOOL hasSelfLocation(NSDictionary *record) {
    id location = record[@"location"];
    id locations = record[@"menuItemLocations"];
    return location && [locations isKindOfClass:NSArray.class] && [locations containsObject:location];
}

static NSString *canonicalLocationsToken(id locations) {
    NSArray *items = nil;
    if (!locations) {
        items = @[];
    } else if ([locations isKindOfClass:NSArray.class]) {
        items = locations;
    } else {
        return nil;
    }
    NSMutableArray<NSData *> *parts = [NSMutableArray arrayWithCapacity:items.count];
    for (id item in items) {
        NSData *xml = [NSPropertyListSerialization dataWithPropertyList:item
                                                                 format:NSPropertyListXMLFormat_v1_0
                                                                options:0
                                                                  error:nil];
        if (!xml)
            return nil;
        [parts addObject:xml];
    }
    [parts sortUsingComparator:^NSComparisonResult(NSData *a, NSData *b) {
        if (a.length < b.length)
            return NSOrderedAscending;
        if (a.length > b.length)
            return NSOrderedDescending;
        int cmp = a.length ? memcmp(a.bytes, b.bytes, a.length) : 0;
        if (cmp < 0)
            return NSOrderedAscending;
        if (cmp > 0)
            return NSOrderedDescending;
        return NSOrderedSame;
    }];
    CC_SHA256_CTX ctx;
    CC_SHA256_Init(&ctx);
    for (NSData *part in parts) {
        uint64_t len = CFSwapInt64HostToLittle((uint64_t)part.length);
        CC_SHA256_Update(&ctx, &len, sizeof(len));
        if (part.length)
            CC_SHA256_Update(&ctx, part.bytes, (CC_LONG)part.length);
    }
    unsigned char digest[CC_SHA256_DIGEST_LENGTH];
    CC_SHA256_Final(digest, &ctx);
    NSMutableString *hex = [NSMutableString stringWithCapacity:4 + CC_SHA256_DIGEST_LENGTH * 2];
    [hex appendString:@"loc:"];
    for (NSUInteger i = 0; i < CC_SHA256_DIGEST_LENGTH; i++)
        [hex appendFormat:@"%02x", digest[i]];
    return hex;
}

static BOOL isValidBaseToken(NSString *token) {
    if (![token isKindOfClass:NSString.class])
        return NO;
    if ([token hasPrefix:@"file:///"])
        return YES;
    if (![token hasPrefix:@"loc:"] || token.length != 68)
        return NO;
    for (NSUInteger i = 4; i < 68; i++) {
        unichar c = [token characterAtIndex:i];
        if (!((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')))
            return NO;
    }
    return YES;
}

static BOOL isSafeBinaryURL(NSString *raw) {
    if (![raw isKindOfClass:NSString.class] || ![raw hasPrefix:@"file:///"] || [raw containsString:@"|"])
        return NO;
    NSURL *url = [NSURL URLWithString:raw];
    return url.isFileURL && !url.host.length && url.path.isAbsolutePath &&
           ![url.path hasPrefix:@"/Volumes/"] && ![url.path hasPrefix:@"/Network/"];
}

static BOOL parseLinkToken(NSString *token, NSDictionary *record, NSDictionary **targetLocOut,
                           NSString **baseTokenOut) {
    if (![token isKindOfClass:NSString.class] || !token.length)
        return NO;
    if ([token hasPrefix:@"helper:"]) {
        NSString *rest = [token substringFromIndex:7];
        NSRange sep = [rest rangeOfString:@"|"];
        if (sep.location == NSNotFound)
            return NO;
        NSString *helperID = [rest substringToIndex:sep.location];
        NSString *base = [rest substringFromIndex:sep.location + 1];
        if (!thirdParty(helperID) || !isValidBaseToken(base))
            return NO;
        if (targetLocOut)
            *targetLocOut = @{@"bundle" : @{@"_0" : helperID}};
        if (baseTokenOut)
            *baseTokenOut = base;
        return YES;
    }
    if ([token hasPrefix:@"bin:"]) {
        NSString *rest = [token substringFromIndex:4];
        NSRange sep = [rest rangeOfString:@"|"];
        if (sep.location == NSNotFound)
            return NO;
        NSString *binURL = [rest substringToIndex:sep.location];
        NSString *base = [rest substringFromIndex:sep.location + 1];
        if (!isSafeBinaryURL(binURL) || !isValidBaseToken(base))
            return NO;
        if (targetLocOut)
            *targetLocOut = @{@"adhocBinary" : @{@"_0" : @{@"relative" : binURL}}};
        if (baseTokenOut)
            *baseTokenOut = base;
        return YES;
    }
    if (isValidBaseToken(token)) {
        NSDictionary *loc = record[@"location"];
        if (![loc isKindOfClass:NSDictionary.class])
            return NO;
        if (targetLocOut)
            *targetLocOut = loc;
        if (baseTokenOut)
            *baseTokenOut = token;
        return YES;
    }
    return NO;
}

static NSString *locationsToken(id locations) {
    if (locations && ![locations isKindOfClass:NSArray.class])
        return nil;
    NSString *single = singleBinary(locations);
    if (single.length && [single hasPrefix:@"file:///"])
        return single;
    return canonicalLocationsToken(locations);
}

static NSString *missingSelfToken(NSDictionary *record) {
    if (!record[@"location"] || hasSelfLocation(record))
        return nil;
    return locationsToken(record[@"menuItemLocations"]);
}

static NSDictionary *checkedItems(NSArray *pairs, NSArray *ids, NSSet *owners, NSSet *exePaths,
                                  NSDictionary *parentHelpers, NSDictionary *ownerBinURLs,
                                  NSSet *adhocOwners, BOOL complete) {
    NSMutableDictionary *result = [NSMutableDictionary dictionary];
    for (NSUInteger i = 0; i < pairs.count; i += 2) {
        NSString *key = identity(pairs, i);
        if (!thirdParty(key) || ![ids containsObject:key])
            continue;
        NSDictionary *record = pairs[i + 1];
        if ([record[@"isAllowed"] boolValue] || hostsTray(record))
            continue;
        id rawLocations = record[@"menuItemLocations"];
        NSArray *locations = [rawLocations isKindOfClass:NSArray.class] ? rawLocations : @[];
        BOOL direct = [owners containsObject:key], visible = direct;
        for (id item in locations) {
            if (![item isKindOfClass:NSDictionary.class])
                continue;
            id bundle = item[@"bundle"];
            id helper = [bundle isKindOfClass:NSDictionary.class] ? bundle[@"_0"] : nil;
            if ([helper isKindOfClass:NSString.class] && thirdParty(helper) && [owners containsObject:helper])
                visible = YES;
            id binary = item[@"adhocBinary"];
            id value = [binary isKindOfClass:NSDictionary.class] ? binary[@"_0"] : nil;
            id rel = [value isKindOfClass:NSDictionary.class] ? value[@"relative"] : nil;
            NSString *resolved = resolvedFilePath(rel);
            if (resolved.length && exePaths && [exePaths containsObject:resolved])
                visible = YES;
        }
        id nested = parentHelpers ? parentHelpers[key] : nil;
        NSArray *nestedList = [nested isKindOfClass:NSOrderedSet.class] ? [nested array]
                              : [nested isKindOfClass:NSArray.class]    ? nested
                                                                        : nil;
        if (nestedList.count > 0)
            visible = YES;
        if (!complete && !visible)
            continue;
        NSString *repairToken = nil;
        NSString *baseTok = locationsToken(rawLocations);
        if (direct && baseTok.length) {
            NSString *binURL = ownerBinURLs ? ownerBinURLs[key] : nil;
            NSDictionary *binLoc =
                isSafeBinaryURL(binURL) ? @{@"adhocBinary" : @{@"_0" : @{@"relative" : binURL}}} : nil;
            BOOL missingBin = binLoc && ![locations containsObject:binLoc];
            if (missingBin && adhocOwners && [adhocOwners containsObject:key]) {
                repairToken = [NSString stringWithFormat:@"bin:%@|%@", binURL, baseTok];
            } else if (!hasSelfLocation(record)) {
                repairToken = baseTok;
            } else if (missingBin) {
                repairToken = [NSString stringWithFormat:@"bin:%@|%@", binURL, baseTok];
            }
        }
        if (!repairToken.length && nestedList.count > 0 && baseTok.length) {
            for (id helper in nestedList) {
                if (![helper isKindOfClass:NSString.class] || !thirdParty(helper))
                    continue;
                NSDictionary *helperLoc = @{@"bundle" : @{@"_0" : helper}};
                if (![locations containsObject:helperLoc]) {
                    repairToken = [NSString stringWithFormat:@"helper:%@|%@", helper, baseTok];
                    break;
                }
            }
        }
        result[key] = repairToken.length ? @{@"Visible" : @YES, @"StaleURL" : repairToken}
                                         : @{@"Visible" : @(visible)};
    }
    return result;
}

static NSArray *runningMenuApps(BOOL trusted, NSString **source) {
    NSMutableOrderedSet *owners = [NSMutableOrderedSet orderedSet];
    if (trusted)
        menuOwners(owners);
    *source = @"accessibility";
    if (!owners.count) {
        // Accessory apps are candidates, not proof of a status item. Do not
        // present them as a verified list or use them to write preferences.
        *source = @"candidates";
        for (NSRunningApplication *app in NSWorkspace.sharedWorkspace.runningApplications) {
            NSString *path = app.bundleURL.path;
            if (thirdParty(app.bundleIdentifier) && app.activationPolicy == NSApplicationActivationPolicyAccessory &&
                [path.pathExtension isEqual:@"app"] && ![path containsString:@".app/"])
                [owners addObject:app.bundleIdentifier];
        }
    }
    NSDictionary<NSString *, NSRunningApplication *> *running = runningAppMap();
    NSMutableArray *apps = [NSMutableArray arrayWithCapacity:owners.count];
    for (NSString *key in owners)
        [apps addObject:appInfoWithRunning(key, nil, NO, running, nil)];
    return apps;
}

static id menu(BOOL detailed) {
    if (![NSProcessInfo.processInfo isOperatingSystemAtLeastVersion:(NSOperatingSystemVersion){27, 0, 0}])
        return fail(@"需要 macOS 27 或更高版本");
    NSURL *selected = selection();
    NSString *source = @"preferences";
    NSString *issue = @"";
    NSData *data = readData();
    NSArray *a = records(data);
    if (!a && !selected) {
        restoreMenuBookmark();
        selected = selection();
        if (selected) {
            data = readData();
            a = records(data);
        }
    }
    BOOL trusted = detailed && AXIsProcessTrusted();
    if (!a && detailed) {
        // A noninteractive poll must never present a permission dialog.
        NSData *raw = nil;
        if (selected || [NSFileManager.defaultManager isReadableFileAtPath:plistPath()])
            raw = [NSData dataWithContentsOfURL:selected ?: [NSURL fileURLWithPath:plistPath()]
                                        options:0 error:nil];
        a = records(trackedData(raw));
        source = @"file";
        if (!a) {
            issue = (raw || data) ? @"format" : @"access";
            NSArray *apps = runningMenuApps(trusted, &source);
            return ok(@{@"Apps": apps, @"Source": source, @"Issue": issue, @"Trusted": @(trusted)});
        }
    }
    if (!a)
        return fail(data ? @"控制中心列表格式无法识别" : @"未授权修改菜单栏应用列表");
    if (![source isEqual:@"preferences"] || !storePref ||
        ![NSFileManager.defaultManager isWritableFileAtPath:plistPath()]) {
        if (!detailed)
            return fail(@"未授权修改菜单栏应用列表");
        issue = @"readonly";
    }
    NSDictionary<NSString *, NSRunningApplication *> *running = detailed ? runningAppMap() : nil;
    NSMutableArray *apps = [NSMutableArray arrayWithCapacity:a.count / 2];
    NSMutableSet *known = [NSMutableSet setWithCapacity:a.count / 2];
    for (NSUInteger i = 0; i < a.count; i += 2) {
        NSString *key = identity(a, i);
        if (!thirdParty(key) || [known containsObject:key])
            continue;
        [known addObject:key];
        BOOL allowed = [a[i + 1][@"isAllowed"] boolValue];
        BOOL host = hostsTray(a[i + 1]);
        // Keep the switch available for recovery of older journals.
        if (detailed && host)
            continue;
        if (detailed) {
            [apps addObject:appInfoWithRunning(key, nil, allowed, running, nil)];
        } else {
            NSString *linkToken = host ? @"" : (missingSelfToken(a[i + 1]) ?: @"");
            NSString *locToken = host ? @"" : (canonicalLocationsToken(a[i + 1][@"menuItemLocations"]) ?: @"");
            NSMutableDictionary *entry = [@{@"ID" : key, @"Allowed" : @(allowed), @"HostsTray" : @(host)} mutableCopy];
            if (linkToken.length > 0)
                entry[@"LinkToken"] = linkToken;
            if (locToken.length > 0)
                entry[@"LocToken"] = locToken;
            [apps addObject:entry];
        }
    }
    return ok(@{@"Apps": apps, @"Trusted": @(trusted), @"Source": source, @"Issue": issue});
}
// macOS 27 stores ordering separately from the Control Center visibility switches.
#define MV_BAR_DOMAIN                                                                                      \
    CFSTR("com.apple.MenuBar"), kCFPreferencesCurrentUser, kCFPreferencesAnyHost,                          \
        (__bridge CFStringRef)[@"~/Library/Group Containers/com.apple.MenuBar" stringByExpandingTildeInPath]
#define MV_POSITIONS CFSTR("TrailingItemPreferredPositions")
static NSDictionary *barPositions(void) {
    NSString *path = [@"~/Library/Group Containers/com.apple.MenuBar/Library/Preferences/com.apple.MenuBar.plist"
        stringByExpandingTildeInPath];
    if (![NSFileManager.defaultManager isWritableFileAtPath:path] || !bindPreferences() || !storePref ||
        !syncPref(MV_BAR_DOMAIN))
        return nil;
    id positions = CFBridgingRelease(readPref(MV_POSITIONS, MV_BAR_DOMAIN));
    return [positions isKindOfClass:NSDictionary.class] ? positions : nil;
}

static id menuPositions(NSString *key) {
    NSDictionary *positions = barPositions();
    if (!positions || !thirdParty(key))
        return ok(nil);
    NSMutableSet *owners = [NSMutableSet setWithObject:key];
    for (NSRunningApplication *helper in runningNestedHelpers(key))
        [owners addObject:helper.bundleIdentifier];
    NSArray *pairs = records(readData());
    for (NSUInteger i = 0; i < pairs.count; i += 2) {
        if (![identity(pairs, i) isEqual:key] || [pairs[i + 1][@"isAllowed"] boolValue])
            continue;
        for (NSDictionary *location in pairs[i + 1][@"menuItemLocations"]) {
            NSString *helper = location[@"bundle"][@"_0"];
            if ([helper isKindOfClass:NSString.class] && thirdParty(helper))
                [owners addObject:helper];
            // Ad-hoc status items can be keyed by executable name. Only trust
            // a path belonging to this running app, never a stale build path.
            NSString *path = location[@"adhocBinary"][@"_0"][@"relative"];
            if (![path isKindOfClass:NSString.class])
                continue;
            NSURL *url = [NSURL URLWithString:path];
            for (NSRunningApplication *app in [NSRunningApplication runningApplicationsWithBundleIdentifier:key])
                if (url.isFileURL && [url.path isEqual:app.executableURL.path] && thirdParty(url.lastPathComponent))
                    [owners addObject:url.lastPathComponent];
        }
        return ok(@{@"Positions": positions, @"Owners": owners.allObjects});
    }
    return ok(nil);
}

static id setPositions(NSDictionary *payload) {
    NSDictionary *base = barPositions();
    if (!base)
        return fail(@"未授权修改菜单栏应用列表");
    NSMutableDictionary *next = [base mutableCopy];
    NSDictionary *moves = payload[@"moves"];
    BOOL restore = [payload[@"restore"] boolValue];
    for (NSString *key in moves) {
        NSArray *pair = moves[key];
        if (![key hasPrefix:@"status:"] || [key hasPrefix:@"status:com.apple."] ||
            [key hasPrefix:@"status:local.menvia.desktop::"] || pair.count != 2)
            return fail(@"图标重复或无效");
        // Leave a manual rearrangement or removed item alone on restoration.
        if ([base[key] isEqual:pair[restore ? 1 : 0]])
            next[key] = pair[restore ? 0 : 1];
    }
    if ([next isEqual:base])
        return ok(@YES);
    if (![base isEqual:barPositions()])
        return fail(@"菜单栏设置已经变化，请刷新后重试");
    storePref(MV_POSITIONS, (__bridge CFDictionaryRef)next, MV_BAR_DOMAIN);
    if (!syncPref(MV_BAR_DOMAIN))
        return fail(@"无法保存系统菜单栏设置");
    return ok(@YES);
}

static id saveTrackedCAS(NSData *base, NSData *next, BOOL *conflict) {
    if (conflict)
        *conflict = NO;
    if (!next)
        return fail(@"菜单栏设置已经变化，请刷新后重试");
    if (![base isEqual:readData()]) {
        if (conflict)
            *conflict = YES;
        return fail(@"菜单栏设置已经变化，请刷新后重试");
    }
    if (!storePref || ![NSFileManager.defaultManager isWritableFileAtPath:plistPath()])
        return fail(@"未授权修改菜单栏应用列表");
    storePref((__bridge CFStringRef)prefKey, (__bridge CFDataRef)next, MV_DOMAIN);
    if (!syncPref(MV_DOMAIN))
        return fail(@"无法保存系统菜单栏设置");
    return nil;
}

static NSMutableDictionary *uniqueItem(NSArray *pairs, NSString *key) {
    NSMutableDictionary *record = nil;
    for (NSUInteger i = 0; i < pairs.count; i += 2) {
        if (![identity(pairs, i) isEqual:key])
            continue;
        if (record)
            return nil;
        record = pairs[i + 1];
    }
    return record;
}

// A repair never replaces a registered location. Compare the exact shape
// before undoing it so a later registration by the app wins.
static NSData *editLink(NSData *base, NSDictionary *args, BOOL *unchanged) {
    NSString *key = args[@"id"], *original = args[@"original"];
    BOOL attach = [args[@"attach"] boolValue];
    if (!thirdParty(key) || !original.length)
        return nil;
    NSArray *pairs = records(base);
    NSMutableDictionary *record = uniqueItem(pairs, key);
    if (!record)
        return nil;
    NSDictionary *targetLoc = nil;
    NSString *baseToken = nil;
    if (!parseLinkToken(original, record, &targetLoc, &baseToken))
        return nil;
    id locations = record[@"menuItemLocations"];
    if (attach) {
        if ([record[@"isAllowed"] boolValue] || hostsTray(record))
            return nil;
        if (locations && ![locations isKindOfClass:NSArray.class])
            return nil;
        NSArray *baseLocations = [locations isKindOfClass:NSArray.class] ? locations : @[];
        if ([baseLocations containsObject:targetLoc])
            return nil;
        if (![locationsToken(baseLocations) isEqual:baseToken])
            return nil;
        record[@"menuItemLocations"] = [baseLocations arrayByAddingObject:targetLoc];
    } else {
        // The system may serialize locations in any order.
        if (![locations isKindOfClass:NSArray.class]) {
            *unchanged = YES;
            return nil;
        }
        NSUInteger index = [locations indexOfObject:targetLoc];
        if (index == NSNotFound) {
            *unchanged = YES;
            return nil;
        }
        NSMutableArray *remaining = [locations mutableCopy];
        [remaining removeObjectAtIndex:index];
        BOOL matches = NO;
        if ([baseToken hasPrefix:@"file:///"]) {
            matches = [singleBinary(remaining) isEqual:baseToken];
        } else if ([baseToken hasPrefix:@"loc:"]) {
            matches = [canonicalLocationsToken(remaining) isEqual:baseToken];
        } else {
            return nil;
        }
        if (!matches) {
            *unchanged = YES;
            return nil;
        }
        record[@"menuItemLocations"] = remaining;
    }
    return [NSPropertyListSerialization dataWithPropertyList:pairs format:NSPropertyListBinaryFormat_v1_0
                                                    options:0 error:nil];
}

static id linkMenu(NSDictionary *args) {
    NSString *key = args[@"id"];
    NSData *next = nil;
    for (int attempt = 0; attempt < 3; attempt++) {
        BOOL unchanged = NO;
        NSData *base = readData();
        next = editLink(base, args, &unchanged);
        if (unchanged)
            return ok(@YES);
        BOOL conflict = NO;
        id failure = saveTrackedCAS(base, next, &conflict);
        if (!failure)
            break;
        if (!conflict || attempt == 2)
            return failure;
        usleep(30000);
    }
    NSDictionary *expected = uniqueItem(records(next), key);
    NSDictionary *after = uniqueItem(records(readData()), key);
    NSArray *wanted = expected[@"menuItemLocations"], *actual = after[@"menuItemLocations"];
    if ([actual isKindOfClass:NSArray.class] && [expected[@"isAllowed"] isEqual:after[@"isAllowed"]] &&
        actual.count == wanted.count && [[NSSet setWithArray:actual] isEqual:[NSSet setWithArray:wanted]])
        return ok(@YES);
    return fail(@"系统没有接受全部更改，请恢复后重试");
}

static id visibilityWithLinks(NSDictionary *payload) {
    NSDictionary *changes = [payload[@"changes"] isKindOfClass:NSDictionary.class] ? payload[@"changes"] : @{};
    NSDictionary *links = [payload[@"links"] isKindOfClass:NSDictionary.class] ? payload[@"links"] : @{};
    if (!changes.count && !links.count)
        return ok(@YES);
    if (![NSProcessInfo.processInfo isOperatingSystemAtLeastVersion:(NSOperatingSystemVersion){27, 0, 0}])
        return fail(@"系统版本不支持");
    NSData *next = nil;
    for (int attempt = 0; attempt < 3; attempt++) {
        NSData *base = readData();
        next = editTracked(base, changes, links);
        BOOL conflict = NO;
        id failure = saveTrackedCAS(base, next, &conflict);
        if (!failure)
            break;
        if (!conflict || attempt == 2)
            return failure;
        usleep(30000);
    }
    NSArray *after = records(readData());
    NSUInteger seenChanges = 0, seenLinks = 0;
    for (NSUInteger i = 0; i < after.count; i += 2) {
        NSString *key = identity(after, i);
        if (!key)
            continue;
        NSDictionary *record = after[i + 1];
        if (changes[key] && [changes[key] isEqual:record[@"isAllowed"]])
            seenChanges++;
        if (links[key] && ![record[@"isAllowed"] boolValue]) {
            NSDictionary *targetLoc = nil;
            if (parseLinkToken(links[key], record, &targetLoc, nil)) {
                id locs = record[@"menuItemLocations"];
                if ([locs isKindOfClass:NSArray.class] && [locs containsObject:targetLoc])
                    seenLinks++;
            }
        }
    }
    if (seenChanges != changes.count || seenLinks != links.count)
        return fail(@"系统没有接受全部更改，请恢复后重试");
    return ok(@YES);
}
static id visibility(NSDictionary *changes) {
    return visibilityWithLinks(@{@"changes" : changes ?: @{}});
}
static id attr(AXUIElementRef e, CFStringRef key) {
    CFTypeRef v = NULL;
    AXUIElementCopyAttributeValue(e, key, &v);
    return CFBridgingRelease(v);
}
static BOOL pressOwned(AXUIElementRef node, pid_t target, int depth) {
    if (depth > 5 || !node)
        return NO;
    pid_t pid = 0;
    if (AXUIElementGetPid(node, &pid) == kAXErrorSuccess && pid == target) {
        NSString *role = attr(node, kAXRoleAttribute);
        if (([role isEqual:@"AXButton"] || [role isEqual:@"AXMenuBarItem"] ||
             [role isEqual:@"AXMenuButton"]) &&
            AXUIElementPerformAction(node, kAXPressAction) == kAXErrorSuccess)
            return YES;
    }
    for (id child in attr(node, kAXChildrenAttribute))
        if (pressOwned((__bridge AXUIElementRef)child, target, depth + 1))
            return YES;
    return NO;
}
static id press(NSString *key) {
    if (!AXIsProcessTrusted())
        return fail(@"图标已展开。要直接打开原菜单，请为 Menvia 启用辅助功能。");
    NSMutableOrderedSet *owners = [NSMutableOrderedSet orderedSetWithObject:key];
    for (NSRunningApplication *helper in runningNestedHelpers(key))
        [owners addObject:helper.bundleIdentifier];
    NSArray *pairs = records(readData());
    for (NSUInteger i = 0; i < pairs.count; i += 2) {
        if (![identity(pairs, i) isEqual:key])
            continue;
        for (NSDictionary *location in pairs[i + 1][@"menuItemLocations"]) {
            NSString *helper = location[@"bundle"][@"_0"];
            if ([helper isKindOfClass:NSString.class] && helper.length && ![helper hasPrefix:@"com.apple."])
                [owners addObject:helper];
        }
    }
    for (NSString *owner in owners)
        for (NSRunningApplication *a in
             [NSRunningApplication runningApplicationsWithBundleIdentifier:owner]) {
            for (NSRunningApplication *agent in
                 [NSRunningApplication runningApplicationsWithBundleIdentifier:@"com.apple.MenuBarAgent"]) {
                AXUIElementRef bar = AXUIElementCreateApplication(agent.processIdentifier);
                AXUIElementSetMessagingTimeout(bar, 0.5);
                NSArray *windows = attr(bar, kAXWindowsAttribute);
                if (!windows.count)
                    windows = attr(bar, kAXChildrenAttribute);
                CFRelease(bar);
                for (id window in windows)
                    if (pressOwned((__bridge AXUIElementRef)window, a.processIdentifier, 0))
                        return ok(@YES);
            }
            AXUIElementRef app = AXUIElementCreateApplication(a.processIdentifier);
            AXUIElementSetMessagingTimeout(app, 0.65);
            id extra = attr(app, kAXExtrasMenuBarAttribute);
            CFRelease(app);
            if (!extra)
                continue;
            NSArray *items = attr((__bridge AXUIElementRef)extra, kAXChildrenAttribute);
            for (id e in items)
                if (AXUIElementPerformAction((__bridge AXUIElementRef)e, kAXPressAction) == kAXErrorSuccess)
                    return ok(@YES);
        }
    return fail(@"图标已展开，应用未提供可直接打开的菜单。请点菜单栏中的原图标。");
}
static id serviceProp(const char *name, CFStringRef key) {
    io_service_t entry = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching(name));
    if (!entry)
        return nil;
    CFTypeRef prop = IORegistryEntryCreateCFProperty(entry, key, kCFAllocatorDefault, 0);
    IOObjectRelease(entry);
    return CFBridgingRelease(prop);
}
static NSDictionary *service(const char *name) {
    io_service_t entry = IOServiceGetMatchingService(kIOMainPortDefault, IOServiceMatching(name));
    if (!entry)
        return @{};
    CFMutableDictionaryRef props = NULL;
    IORegistryEntryCreateCFProperties(entry, &props, kCFAllocatorDefault, 0);
    IOObjectRelease(entry);
    return CFBridgingRelease(props) ?: @{};
}
static NSDictionary *measure(BOOL withTemperature);
static NSString *sampled = @"";
static id perform(NSString *op, id payload) {
    if ([op isEqual:@"requestMenuAccess"]) {
        // Only a user gesture may initiate a real open and the macOS
        // consent flow. A preflight check alone cannot request access.
        return acceptMenuFile([NSURL fileURLWithPath:plistPath()]);
    }
    if ([op isEqual:@"chooseMenuFile"])
        return chooseMenuFile(payload);
    if ([op isEqual:@"clearMenuBookmark"]) {
        clearMenuBookmark();
        return ok(@YES);
    }
    if ([op isEqual:@"readKeychain"])
        return readKeychain(payload);
    if ([op isEqual:@"writeKeychain"])
        return writeKeychain(payload);
    if ([op isEqual:@"parseMenuFile"]) {
        NSData *raw = [[NSData alloc] initWithBase64EncodedString:payload options:0];
        NSArray *a = records(trackedData(raw));
        if (!a)
            return fail(@"控制中心列表格式无法识别");
        return ok(@(a.count / 2));
    }
    if ([op isEqual:@"menu"])
        return menu(YES);
    if ([op isEqual:@"discoverMenu"]) {
        NSString *source;
        BOOL trusted = AXIsProcessTrusted();
        NSArray *apps = runningMenuApps(trusted, &source);
        return ok(@{@"Source": source, @"Apps": apps, @"Trusted": @(trusted), @"Issue": @"access"});
    }
    if ([op isEqual:@"buttonsRestored"]) {
        if (!AXIsProcessTrusted())
            return ok(@NO);
        NSMutableOrderedSet *owners = [NSMutableOrderedSet orderedSet];
        NSMutableDictionary *parentHelpers = [NSMutableDictionary dictionary];
        scanMenuBar(owners, nil, parentHelpers, nil, nil);
        NSArray *pairs = records(readData());
        for (NSString *ident in payload) {
            if ([owners containsObject:ident])
                continue;
            NSMutableOrderedSet *related = [NSMutableOrderedSet orderedSetWithObject:ident];
            BOOL helperVisible = [parentHelpers[ident] count] > 0;
            NSDictionary *record = uniqueItem(pairs, ident);
            id locations = record[@"menuItemLocations"];
            if ([locations isKindOfClass:NSArray.class]) {
                for (id item in locations) {
                    id bundle = [item isKindOfClass:NSDictionary.class] ? item[@"bundle"] : nil;
                    id helper = [bundle isKindOfClass:NSDictionary.class] ? bundle[@"_0"] : nil;
                    if ([helper isKindOfClass:NSString.class] && thirdParty(helper)) {
                        [related addObject:helper];
                        if ([owners containsObject:helper])
                            helperVisible = YES;
                    }
                }
            }
            if (helperVisible)
                continue;
            for (NSRunningApplication *helper in runningNestedHelpers(ident))
                [related addObject:helper.bundleIdentifier];
            BOOL hasExtras = NO;
            for (NSString *candidate in related) {
                for (NSRunningApplication *app in
                     [NSRunningApplication runningApplicationsWithBundleIdentifier:candidate]) {
                    AXUIElementRef axApp = AXUIElementCreateApplication(app.processIdentifier);
                    AXUIElementSetMessagingTimeout(axApp, 0.25);
                    id extra = attr(axApp, kAXExtrasMenuBarAttribute);
                    CFRelease(axApp);
                    if (!extra)
                        continue;
                    NSArray *children = attr((__bridge AXUIElementRef)extra, kAXChildrenAttribute);
                    if (children.count > 0) {
                        hasExtras = YES;
                        break;
                    }
                }
                if (hasExtras)
                    break;
            }
            if (hasExtras)
                return ok(@NO);
        }
        return ok(@YES);
    }
    if ([op isEqual:@"checkMenu"]) {
        if (!AXIsProcessTrusted())
            return ok(@{});
        NSMutableOrderedSet *owners = [NSMutableOrderedSet orderedSet];
        NSMutableSet *exePaths = [NSMutableSet set];
        NSMutableDictionary *parentHelpers = [NSMutableDictionary dictionary];
        NSMutableDictionary *ownerBinURLs = [NSMutableDictionary dictionary];
        NSMutableSet *adhocOwners = [NSMutableSet set];
        BOOL complete = scanMenuBar(owners, exePaths, parentHelpers, ownerBinURLs, adhocOwners);
        return ok(checkedItems(records(readData()), payload, owners.set, exePaths, parentHelpers,
                               ownerBinURLs, adhocOwners, complete));
    }
    if ([op isEqual:@"linkMenu"])
        return linkMenu(payload);
    if ([op isEqual:@"checkFixture"] || [op isEqual:@"linkFixture"]) {
        NSData *data = [[NSData alloc] initWithBase64EncodedString:payload[@"plist"] options:0];
        if ([op isEqual:@"checkFixture"]) {
            NSSet *exePaths = [payload[@"exePaths"] isKindOfClass:NSArray.class]
                                  ? [NSSet setWithArray:payload[@"exePaths"]]
                                  : nil;
            NSDictionary *parentHelpers = [payload[@"parentHelpers"] isKindOfClass:NSDictionary.class]
                                              ? payload[@"parentHelpers"]
                                              : nil;
            NSDictionary *ownerBinURLs = [payload[@"ownerBinURLs"] isKindOfClass:NSDictionary.class]
                                             ? payload[@"ownerBinURLs"]
                                             : nil;
            NSSet *adhocOwners = [payload[@"adhocOwners"] isKindOfClass:NSArray.class]
                                     ? [NSSet setWithArray:payload[@"adhocOwners"]]
                                     : nil;
            return ok(checkedItems(records(data), payload[@"ids"], [NSSet setWithArray:payload[@"owners"]],
                                   exePaths, parentHelpers, ownerBinURLs, adhocOwners,
                                   [payload[@"complete"] boolValue]));
        }
        BOOL unchanged = NO;
        NSData *next = editLink(data, payload, &unchanged);
        if (unchanged)
            next = data;
        return next ? ok([next base64EncodedStringWithOptions:0]) : fail(@"unsupported fixture");
    }
    if ([op isEqual:@"switches"])
        return menu(NO);
    if ([op isEqual:@"menuPositions"])
        return menuPositions(payload);
    if ([op isEqual:@"setPositions"])
        return setPositions(payload);
    if ([op isEqual:@"visibility"])
        return visibility(payload);
    if ([op isEqual:@"visibilityWithLinks"])
        return visibilityWithLinks(payload);
    if ([op isEqual:@"foldFixture"]) {
        NSData *data = [[NSData alloc] initWithBase64EncodedString:payload[@"plist"] options:0];
        NSDictionary *changes = [payload[@"changes"] isKindOfClass:NSDictionary.class] ? payload[@"changes"] : nil;
        NSDictionary *links = [payload[@"links"] isKindOfClass:NSDictionary.class] ? payload[@"links"] : nil;
        NSData *result = editTracked(data, changes, links);
        return result ? ok([result base64EncodedStringWithOptions:0]) : fail(@"unsupported fixture");
    }
    if ([op isEqual:@"fixture"]) {
        NSData *data = [[NSData alloc] initWithBase64EncodedString:payload[@"plist"] options:0];
        NSData *result = edited(data, payload[@"changes"]);
        return result ? ok([result base64EncodedStringWithOptions:0]) : fail(@"unsupported fixture");
    }
    if ([op isEqual:@"press"])
        return press(payload);
    if ([op isEqual:@"app"])
        return ok(appInfo(nil, payload, YES));
    if ([op isEqual:@"apps"] || [op isEqual:@"panelApps"]) {
        BOOL panel = [op isEqual:@"panelApps"];
        NSArray *items = panel ? payload[@"items"] : payload;
        BOOL byID = panel && [payload[@"byID"] boolValue];
        NSArray *cached = panel ? payload[@"cached"] : nil;
        NSSet *icons = [cached isKindOfClass:NSArray.class] ? [NSSet setWithArray:cached] : nil;
        if (![items isKindOfClass:NSArray.class])
            return fail(@"应用列表无效");
        NSDictionary<NSString *, NSRunningApplication *> *running = runningAppMap();
        NSMutableArray *out = [NSMutableArray arrayWithCapacity:items.count];
        for (id item in items) {
            if ([item isKindOfClass:NSString.class])
                [out addObject:appInfoWithRunning(byID ? item : nil, byID ? nil : item, YES, running, icons)];
        }
        return ok(out);
    }
    if ([op isEqual:@"sensors"])
        return ok(measure([payload boolValue]));
    if ([op isEqual:@"runningIDs"]) {
        return ok(runningAppMap().allKeys ?: @[]);
    }
    if ([op isEqual:@"inspectPlists"]) {
        if (![payload isKindOfClass:NSArray.class])
            return fail(@"列表无效");
        NSMutableDictionary *out = [NSMutableDictionary dictionary];
        NSFileManager *fm = NSFileManager.defaultManager;
        for (id item in (NSArray *)payload) {
            if (![item isKindOfClass:NSString.class] || ![item length])
                continue;
            NSDictionary *attrs = [fm attributesOfItemAtPath:item error:nil];
            if (![attrs.fileType isEqual:NSFileTypeRegular] || attrs.fileSize > 2 * 1024 * 1024)
                continue;
            NSData *data = [NSData dataWithContentsOfFile:item options:0 error:nil];
            if (!data.length)
                continue;
            id plist = [NSPropertyListSerialization propertyListWithData:data
                                                                 options:NSPropertyListImmutable
                                                                  format:nil
                                                                   error:nil];
            if (![plist isKindOfClass:NSDictionary.class])
                continue;
            NSMutableArray *progArgs = [NSMutableArray array];
            id rawArgs = plist[@"ProgramArguments"];
            if ([rawArgs isKindOfClass:NSArray.class]) {
                for (id a in (NSArray *)rawArgs) {
                    if ([a isKindOfClass:NSString.class]) {
                        [progArgs addObject:a];
                        if (progArgs.count >= 32)
                            break;
                    }
                }
            }
            NSMutableArray *assoc = [NSMutableArray array];
            id rawAssoc = plist[@"AssociatedBundleIdentifiers"];
            if ([rawAssoc isKindOfClass:NSString.class] && [(NSString *)rawAssoc length]) {
                [assoc addObject:rawAssoc];
            } else if ([rawAssoc isKindOfClass:NSArray.class]) {
                for (id a in (NSArray *)rawAssoc) {
                    if ([a isKindOfClass:NSString.class] && [(NSString *)a length])
                        [assoc addObject:a];
                }
            }
            NSString *label = [plist[@"Label"] isKindOfClass:NSString.class] ? plist[@"Label"] : @"";
            NSString *prog = [plist[@"Program"] isKindOfClass:NSString.class] ? plist[@"Program"] : @"";
            NSString *bid =
                [plist[@"CFBundleIdentifier"] isKindOfClass:NSString.class] ? plist[@"CFBundleIdentifier"] : @"";
            NSString *bname =
                [plist[@"CFBundleName"] isKindOfClass:NSString.class] ? plist[@"CFBundleName"] : @"";
            NSString *dname =
                [plist[@"CFBundleDisplayName"] isKindOfClass:NSString.class] ? plist[@"CFBundleDisplayName"] : @"";
            id rawDisabled = plist[@"Disabled"];
            BOOL disabled = [rawDisabled isKindOfClass:NSNumber.class] && [rawDisabled boolValue];
            id rawRun = plist[@"RunAtLoad"];
            BOOL runAtLoad = [rawRun isKindOfClass:NSNumber.class] && [rawRun boolValue];
            id rawKeep = plist[@"KeepAlive"];
            BOOL keepAlive = ([rawKeep isKindOfClass:NSNumber.class] && [rawKeep boolValue]) ||
                             ([rawKeep isKindOfClass:NSDictionary.class] && [(NSDictionary *)rawKeep count] > 0);
            out[item] = @{
                @"Label" : label,
                @"Program" : prog,
                @"ProgramArguments" : progArgs,
                @"AssociatedBundleIdentifiers" : assoc,
                @"Disabled" : @(disabled),
                @"RunAtLoad" : @(runAtLoad),
                @"KeepAlive" : @(keepAlive),
                @"BundleID" : bid,
                @"BundleName" : bname,
                @"DisplayName" : dname,
            };
        }
        return ok(out);
    }
    if ([op isEqual:@"brokenAliases"]) {
        if (![payload isKindOfClass:NSArray.class])
            return fail(@"列表无效");
        NSMutableArray *broken = [NSMutableArray array];
        NSURLBookmarkResolutionOptions opts =
            NSURLBookmarkResolutionWithoutUI | NSURLBookmarkResolutionWithoutMounting;
        for (id item in (NSArray *)payload) {
            if (![item isKindOfClass:NSString.class] || ![item length])
                continue;
            NSURL *url = [NSURL fileURLWithPath:item];
            NSNumber *isAlias = nil;
            NSNumber *isSymlink = nil;
            [url getResourceValue:&isAlias forKey:NSURLIsAliasFileKey error:nil];
            [url getResourceValue:&isSymlink forKey:NSURLIsSymbolicLinkKey error:nil];
            if (!isAlias.boolValue || isSymlink.boolValue)
                continue;
            NSError *err = nil;
            NSURL *resolved = [NSURL URLByResolvingAliasFileAtURL:url options:opts error:&err];
            if (!resolved)
                [broken addObject:item];
        }
        return ok(broken);
    }
    if ([op isEqual:@"bundleSigning"]) {
        if (![payload isKindOfClass:NSArray.class])
            return fail(@"列表无效");
        NSMutableDictionary *out = [NSMutableDictionary dictionary];
        for (id item in (NSArray *)payload) {
            if (![item isKindOfClass:NSString.class] || ![item length])
                continue;
            NSURL *url = [NSURL fileURLWithPath:item];
            SecStaticCodeRef code = NULL;
            if (SecStaticCodeCreateWithPath((__bridge CFURLRef)url, kSecCSDefaultFlags, &code) != errSecSuccess ||
                !code)
                continue;
            CFDictionaryRef info = NULL;
            OSStatus st = SecCodeCopySigningInformation(code, kSecCSSigningInformation, &info);
            CFRelease(code);
            if (st != errSecSuccess || !info)
                continue;
            NSDictionary *dict = CFBridgingRelease(info);
            NSString *team = dict[(__bridge NSString *)kSecCodeInfoTeamIdentifier];
            NSDictionary *ent = dict[(__bridge NSString *)kSecCodeInfoEntitlementsDict];
            NSMutableArray *groups = [NSMutableArray array];
            id rawGroups =
                [ent isKindOfClass:NSDictionary.class] ? ent[@"com.apple.security.application-groups"] : nil;
            if ([rawGroups isKindOfClass:NSArray.class]) {
                for (id g in (NSArray *)rawGroups) {
                    if ([g isKindOfClass:NSString.class] && [(NSString *)g length])
                        [groups addObject:g];
                }
            }
            out[item] = @{
                @"TeamID" : [team isKindOfClass:NSString.class] ? team : @"",
                @"AppGroups" : groups,
            };
        }
        return ok(out);
    }
    if ([op isEqual:@"login"]) {
        if (@available(macOS 13.0, *)) {
            SMAppService *svc = SMAppService.mainAppService;
            if (payload != NSNull.null) {
                NSError *err = nil;
                if ([payload boolValue])
                    [svc registerAndReturnError:&err];
                else
                    [svc unregisterAndReturnError:&err];
                if (err)
                    return fail(err.localizedDescription);
            }
            return ok(@[ @"off", @"on", @"approval", @"unavailable" ][MIN((NSUInteger)svc.status, 3)]);
        }
        return fail(@"当前系统无法设置登录启动");
    }
    if ([op isEqual:@"sample"]) {
        @synchronized(NSProcessInfo.processInfo) {
            sampled = @"pending";
        }
        dispatch_async(dispatch_get_main_queue(), ^{
            [[NSColorSampler new] showSamplerWithSelectionHandler:^(NSColor *value) {
                NSColor *c = [value colorUsingColorSpace:NSColorSpace.sRGBColorSpace];
                @synchronized(NSProcessInfo.processInfo) {
                    sampled =
                        c ? [NSString stringWithFormat:@"#%02X%02X%02X", (int)round(255 * c.redComponent),
                                                       (int)round(255 * c.greenComponent),
                                                       (int)round(255 * c.blueComponent)]
                          : @"";
                }
            }];
        });
        return ok(@YES);
    }
    if ([op isEqual:@"color"]) {
        @synchronized(NSProcessInfo.processInfo) {
            return ok(sampled);
        }
    }
    if ([op isEqual:@"clip"]) {
        NSPasteboard *p = NSPasteboard.generalPasteboard;
        for (NSString *t in @[
                 @"org.nspasteboard.ConcealedType", @"org.nspasteboard.TransientType",
                 @"org.nspasteboard.AutoGeneratedType", @"com.agilebits.onepassword"
             ])
            if ([p.types containsObject:t])
                return ok(@"");
        NSString *s = [p stringForType:NSPasteboardTypeString];
        return ok(s.length <= 65536 ? (s ?: @"") : @"");
    }
    return fail(@"未知原生操作");
}
char *mvPerform(const char *op, const char *payload) {
    @autoreleasepool {
        @try {
            NSData *in = [NSData dataWithBytesNoCopy:(void *)payload
                                              length:payload ? strlen(payload) : 0
                                        freeWhenDone:NO];
            id p = [NSJSONSerialization JSONObjectWithData:in
                                                   options:NSJSONReadingFragmentsAllowed
                                                     error:nil];
            id reply = perform([NSString stringWithUTF8String:op], p);
            NSData *d = [NSJSONSerialization dataWithJSONObject:reply options:0 error:nil];
            if (!d)
                return NULL;
            char *out = malloc(d.length + 1);
            if (!out)
                return NULL;
            memcpy(out, d.bytes, d.length);
            out[d.length] = '\0';
            return out;
        } @catch (NSException *e) {
            return strdup("{\"error\":\"系统接口暂不可用\"}");
        }
    }
}
// Temperature event services are available on many Apple Silicon models.
// Feature-detect the optional entry points. A missing or implausible value
// must not be presented as a real reading.
static double temperatures(NSString **sensor) {
    typedef CFTypeRef (*createFn)(CFAllocatorRef);
    typedef void (*matchFn)(CFTypeRef, CFDictionaryRef);
    typedef CFArrayRef (*servicesFn)(CFTypeRef);
    typedef CFTypeRef (*eventFn)(CFTypeRef, int, int, int);
    typedef double (*floatFn)(CFTypeRef, int);
    typedef CFTypeRef (*propFn)(CFTypeRef, CFStringRef);
    static createFn create;
    static matchFn match;
    static servicesFn services;
    static eventFn event;
    static floatFn value;
    static propFn prop;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        create = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientCreate");
        match = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientSetMatching");
        services = dlsym(RTLD_DEFAULT, "IOHIDEventSystemClientCopyServices");
        event = dlsym(RTLD_DEFAULT, "IOHIDServiceClientCopyEvent");
        value = dlsym(RTLD_DEFAULT, "IOHIDEventGetFloatValue");
        prop = dlsym(RTLD_DEFAULT, "IOHIDServiceClientCopyProperty");
    });
    if (!create || !match || !services || !event || !value || !prop)
        return -1;
    static os_unfair_lock hidLock = OS_UNFAIR_LOCK_INIT;
    static CFTypeRef hidClient = NULL;
    static NSArray *hidServices = nil;
    static CFAbsoluteTime hidServicesAt = 0;

    os_unfair_lock_lock(&hidLock);
    if (!hidClient) {
        hidClient = create(kCFAllocatorDefault);
        if (hidClient)
            match(hidClient, (__bridge CFDictionaryRef) @{@"PrimaryUsagePage" : @0xff00, @"PrimaryUsage" : @5});
    }
    if (!hidClient) {
        os_unfair_lock_unlock(&hidLock);
        return -1;
    }
    CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
    if (!hidServices || now - hidServicesAt >= 60.0) {
        NSArray *all = CFBridgingRelease(services(hidClient));
        NSMutableArray *cached = [NSMutableArray arrayWithCapacity:all.count];
        for (id obj in all) {
            CFTypeRef s = (__bridge CFTypeRef)obj;
            NSString *name = CFBridgingRelease(prop(s, CFSTR("Product")));
            if (![name isKindOfClass:NSString.class])
                continue;
            [cached addObject:@{@"service" : obj, @"name" : name}];
        }
        hidServices = cached;
        hidServicesAt = now;
    }
    double highest = -1;
    NSString *bestName = @"";
    BOOL sawEvent = NO;
    for (NSDictionary *entry in hidServices) {
        CFTypeRef s = (__bridge CFTypeRef)entry[@"service"];
        CFTypeRef e = event(s, 15, 0, 0);
        if (!e)
            continue;
        sawEvent = YES;
        double c = value(e, 15 << 16);
        CFRelease(e);
        if (c > 5 && c < 130 && c > highest) {
            highest = c;
            bestName = entry[@"name"];
        }
    }
    if (!sawEvent && hidServices.count > 0)
        hidServicesAt = 0;
    os_unfair_lock_unlock(&hidLock);
    if (highest > 0 && sensor)
        *sensor = bestName;
    return highest;
}
static NSDictionary *measure(BOOL withTemperature) {
    id gpuObj = serviceProp("IOAccelerator", CFSTR("PerformanceStatistics"));
    NSDictionary *gpu = [gpuObj isKindOfClass:NSDictionary.class] ? gpuObj : nil;
    NSDictionary *b = service("AppleSmartBattery"), *capacity = b[@"BatteryData"];
    double design = [capacity[@"DesignCapacity"] doubleValue],
           max = [capacity[@"AppleRawMaxCapacity"] doubleValue];
    double watts = [b[@"Voltage"] doubleValue] * [b[@"InstantAmperage"] intValue] / 1000000.;
    NSString *sensor = @"";
    double degrees = withTemperature ? temperatures(&sensor) : -1;
    uint64_t rx = 0, tx = 0;
    NSMutableArray *interfaces = [NSMutableArray array];
    int mib[] = {CTL_NET, PF_ROUTE, 0, 0, NET_RT_IFLIST2, 0};
    size_t len = 0;
    if (sysctl(mib, 6, NULL, &len, NULL, 0) == 0 && len) {
        size_t cap = len + len / 8 + 256;
        NSMutableData *data = [NSMutableData dataWithLength:cap];
        size_t outLen = cap;
        if (sysctl(mib, 6, data.mutableBytes, &outLen, NULL, 0) == 0) {
            size_t off = 0;
            while (off + sizeof(struct if_msghdr) <= outLen) {
                struct if_msghdr2 *it = (void *)((char *)data.mutableBytes + off);
                if (!it->ifm_msglen || off + it->ifm_msglen > outLen)
                    break;
                off += it->ifm_msglen;
                if (it->ifm_type != RTM_IFINFO2 || it->ifm_msglen < sizeof(*it) ||
                    !(it->ifm_flags & IFF_UP) || !(it->ifm_flags & IFF_RUNNING))
                    continue;
                char name[IF_NAMESIZE];
                if (!if_indextoname(it->ifm_index, name))
                    continue;
                if (strncmp(name, "en", 2) && strncmp(name, "pdp_ip", 6))
                    continue;
                if (!it->ifm_data.ifi_ibytes && !it->ifm_data.ifi_obytes)
                    continue;
                rx += it->ifm_data.ifi_ibytes;
                tx += it->ifm_data.ifi_obytes;
                [interfaces addObject:[NSString stringWithUTF8String:name]];
            }
        }
    }
    return @{
        @"GPU" : gpu[@"Device Utilization %"] ?: @(-1),
        @"Temperature" : @(degrees),
        @"Sensor" : sensor,
        @"Thermal" :
            @[ @"正常", @"温热", @"较热", @"过热" ][MIN(3, NSProcessInfo.processInfo.thermalState)],
        @"Level" : b[@"CurrentCapacity"] ?: @(-1),
        @"Cycles" : b[@"CycleCount"] ?: @(-1),
        @"Health" : @(design > 0 && max > 0 ? (int)round(max / design * 100) : -1),
        @"Charging" : @([b[@"IsCharging"] boolValue]),
        @"AC" : @([b[@"ExternalConnected"] boolValue]),
        @"Battery" : (b[@"CurrentCapacity"] ? @YES : @NO),
        @"Watts" : @(watts),
        @"RX" : @(rx),
        @"TX" : @(tx),
        @"Network" : [interfaces componentsJoinedByString:@" · "]
    };
}
