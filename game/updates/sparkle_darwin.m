//go:build sparkle && !ios

#import <Cocoa/Cocoa.h>
#import <Sparkle/Sparkle.h>

void startSparkleUpdater(void) {
    static SPUStandardUpdaterController *controller;
    static dispatch_once_t once;
    dispatch_once(&once, ^{
        dispatch_async(dispatch_get_main_queue(), ^{
            controller = [[SPUStandardUpdaterController alloc]
                initWithStartingUpdater:YES updaterDelegate:nil userDriverDelegate:nil];

            if (NSApp.mainMenu.numberOfItems > 0) {
                NSMenu *appMenu = [NSApp.mainMenu itemAtIndex:0].submenu;
                if (appMenu != nil) {
                    NSInteger index = appMenu.numberOfItems > 0 ? 1 : 0;
                    NSMenuItem *check = [appMenu insertItemWithTitle:@"Check for Updates…"
                        action:@selector(checkForUpdates:) keyEquivalent:@"" atIndex:index];
                    check.target = controller;
                }
            }
        });
    });
}
