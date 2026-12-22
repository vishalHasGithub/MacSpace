//go:build darwin

package darwin

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation -framework AppKit

#import <Foundation/Foundation.h>
#import <AppKit/AppKit.h>
#include <stdlib.h>

static int macspace_trash_item(const char *path, char **outTrashedPath, char **outErr) {
    @autoreleasepool {
        if (path == NULL) {
            *outErr = strdup("null path");
            return -1;
        }
        NSString *nsPath = [NSString stringWithUTF8String:path];
        if (nsPath == nil || nsPath.length == 0) {
            *outErr = strdup("invalid utf-8 path");
            return -1;
        }
        NSURL *srcURL = [NSURL fileURLWithPath:nsPath];
        NSURL *resultingURL = nil;
        NSError *error = nil;
        BOOL ok = [[NSFileManager defaultManager] trashItemAtURL:srcURL
                                               resultingItemURL:&resultingURL
                                                          error:&error];
        if (!ok) {
            NSString *msg = error ? [error localizedDescription] : @"failed to move item to Trash";
            *outErr = strdup([msg UTF8String]);
            return -1;
        }
        if (resultingURL != nil && resultingURL.path != nil) {
            *outTrashedPath = strdup([resultingURL.path UTF8String]);
        }
        return 0;
    }
}

static char *macspace_running_bundle_ids(void) {
    @autoreleasepool {
        NSArray<NSRunningApplication *> *apps = [[NSWorkspace sharedWorkspace] runningApplications];
        NSMutableArray<NSString *> *ids = [NSMutableArray array];
        for (NSRunningApplication *app in apps) {
            if (app.bundleIdentifier != nil && app.bundleIdentifier.length > 0) {
                [ids addObject:app.bundleIdentifier];
            }
        }
        NSString *joined = [ids componentsJoinedByString:@"\n"];
        return strdup([joined UTF8String]);
    }
}
*/
import "C"

import (
	"errors"
	"strings"
	"unsafe"
)

// MoveToTrash moves a security-validated path to macOS Trash via NSFileManager.
// Returns the resulting path inside Trash (if reported by Foundation).
func MoveToTrash(validatedAbsPath string) (string, error) {
	cPath := C.CString(validatedAbsPath)
	defer C.free(unsafe.Pointer(cPath))

	var cTrashed *C.char
	var cErr *C.char
	rc := C.macspace_trash_item(cPath, &cTrashed, &cErr)
	if cTrashed != nil {
		defer C.free(unsafe.Pointer(cTrashed))
	}
	if cErr != nil {
		defer C.free(unsafe.Pointer(cErr))
	}
	if rc != 0 {
		msg := "move to Trash failed"
		if cErr != nil {
			msg = C.GoString(cErr)
		}
		return "", errors.New(msg)
	}
	if cTrashed != nil {
		return C.GoString(cTrashed), nil
	}
	return "", nil
}

// RunningBundleIDs returns a set of bundle identifiers for currently running apps.
func RunningBundleIDs() map[string]bool {
	raw := C.macspace_running_bundle_ids()
	if raw == nil {
		return map[string]bool{}
	}
	defer C.free(unsafe.Pointer(raw))
	s := C.GoString(raw)
	out := make(map[string]bool)
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			out[strings.ToLower(line)] = true
		}
	}
	return out
}
