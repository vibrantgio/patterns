//go:build darwin

#import <AppKit/AppKit.h>

#include <unistd.h>

#include "window_darwin.h"

int vgio_windowsource_on_screen(VgioSeen *out, int max) {
	@autoreleasepool {
		NSArray *all = CFBridgingRelease(CGWindowListCopyWindowInfo(
			kCGWindowListOptionOnScreenOnly, kCGNullWindowID));
		int n = 0;
		for (NSDictionary *w in all) {
			if (n == max) {
				break;
			}
			if ([w[(id)kCGWindowOwnerPID] intValue] != getpid() ||
			    [w[(id)kCGWindowLayer] intValue] != 0 ||
			    [w[(id)kCGWindowAlpha] doubleValue] == 0) {
				continue;
			}
			CGRect r = CGRectZero;
			CGRectMakeWithDictionaryRepresentation((__bridge CFDictionaryRef)w[(id)kCGWindowBounds], &r);
			out[n++] = (VgioSeen){[w[(id)kCGWindowNumber] intValue],
				r.origin.x, r.origin.y, r.size.width, r.size.height};
		}
		return n;
	}
}

static void on_window(const char *title, void (^f)(NSWindow *w)) {
	NSString *want = @(title);
	dispatch_sync(dispatch_get_main_queue(), ^{
		for (NSWindow *w in [NSApp windows]) {
			if ([w isVisible] && [[w title] isEqualToString:want]) {
				f(w);
				return;
			}
		}
	});
}

static double top(void) {
	return NSMaxY([[[NSScreen screens] firstObject] frame]);
}

int vgio_windowsource_number(const char *title) {
	__block int n = 0;
	on_window(title, ^(NSWindow *w) { n = (int)[w windowNumber]; });
	return n;
}

VgioSeen vgio_windowsource_room(const char *title) {
	__block VgioSeen room = {0};
	on_window(title, ^(NSWindow *w) {
		NSRect r = [[w screen] visibleFrame];
		room = (VgioSeen){0, NSMinX(r), top() - NSMaxY(r), NSWidth(r), NSHeight(r)};
	});
	return room;
}

int vgio_windowsource_fixed(const char *title) {
	__block int fixed = 0;
	on_window(title, ^(NSWindow *w) {
		NSSize size = [w contentRectForFrameRect:[w frame]].size;
		fixed = NSEqualSizes([w contentMinSize], size) && NSEqualSizes([w contentMaxSize], size);
	});
	return fixed;
}

void vgio_windowsource_move(const char *title, double x, double y) {
	on_window(title, ^(NSWindow *w) {
		[w setFrameTopLeftPoint:NSMakePoint(x, top() - y)];
	});
}

void vgio_windowsource_close(const char *title) {
	on_window(title, ^(NSWindow *w) { [w performClose:nil]; });
}

int vgio_windowsource_press(const char *key, int code) {
	NSString *chars = @(key);
	__block int pressed = 0;
	dispatch_sync(dispatch_get_main_queue(), ^{
		for (NSWindow *w in [NSApp orderedWindows]) {
			if (![w isVisible]) {
				continue;
			}
			NSEvent *e = [NSEvent keyEventWithType:NSEventTypeKeyDown
			                              location:NSZeroPoint
			                         modifierFlags:NSEventModifierFlagCommand
			                             timestamp:[[NSProcessInfo processInfo] systemUptime]
			                          windowNumber:[w windowNumber]
			                               context:nil
			                            characters:chars
			           charactersIgnoringModifiers:chars
			                             isARepeat:NO
			                               keyCode:(unsigned short)code];
			[NSApp postEvent:e atStart:NO];
			pressed = 1;
			return;
		}
	});
	return pressed;
}
