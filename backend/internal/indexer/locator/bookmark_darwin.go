//go:build darwin && cgo

package locator

/*
#cgo LDFLAGS: -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <limits.h>
#include <stdlib.h>
#include <string.h>

#ifndef kCFURLBookmarkCreationWithSecurityScope
#define kCFURLBookmarkCreationWithSecurityScope (1UL << 11)
#endif
#ifndef kCFURLBookmarkResolutionWithSecurityScope
#define kCFURLBookmarkResolutionWithSecurityScope (1UL << 10)
#endif

typedef struct {
	unsigned char *data; // malloc'd bookmark bytes, NULL on failure
	long len;
	long code;           // CFError code on failure, 0 otherwise
} plumb_bookmark;

typedef struct {
	int ok;
	int stale;
	long code;           // CFError code on failure
	char path[PATH_MAX * 4];
} plumb_resolved;

static CFURLRef plumb_url(const char *path) {
	CFStringRef s = CFStringCreateWithFileSystemRepresentation(kCFAllocatorDefault, path);
	if (s == NULL) {
		return NULL;
	}
	CFURLRef url = CFURLCreateWithFileSystemPath(kCFAllocatorDefault, s, kCFURLPOSIXPathStyle, true);
	CFRelease(s);
	return url;
}

static long plumb_take_code(CFErrorRef err) {
	if (err == NULL) {
		return -1;
	}
	long code = (long)CFErrorGetCode(err);
	CFRelease(err);
	return code;
}

static plumb_bookmark plumb_bookmark_create(const char *path, int scoped) {
	plumb_bookmark r = {NULL, 0, -1};
	CFURLRef url = plumb_url(path);
	if (url == NULL) {
		return r;
	}
	CFErrorRef err = NULL;
	CFOptionFlags opts = scoped ? kCFURLBookmarkCreationWithSecurityScope : 0;
	CFDataRef d = CFURLCreateBookmarkData(kCFAllocatorDefault, url, opts, NULL, NULL, &err);
	CFRelease(url);
	if (d == NULL) {
		r.code = plumb_take_code(err);
		return r;
	}
	CFIndex n = CFDataGetLength(d);
	r.data = malloc((size_t)(n > 0 ? n : 1));
	if (r.data != NULL) {
		memcpy(r.data, CFDataGetBytePtr(d), (size_t)n);
		r.len = (long)n;
		r.code = 0;
	}
	CFRelease(d);
	return r;
}

static plumb_resolved plumb_bookmark_resolve(const unsigned char *data, long len, int scoped) {
	plumb_resolved r;
	memset(&r, 0, sizeof r);
	r.code = -1;
	CFDataRef d = CFDataCreate(kCFAllocatorDefault, data, (CFIndex)len);
	if (d == NULL) {
		return r;
	}
	CFOptionFlags opts = kCFURLBookmarkResolutionWithoutUIMask | kCFURLBookmarkResolutionWithoutMountingMask;
	if (scoped) {
		opts |= kCFURLBookmarkResolutionWithSecurityScope;
	}
	Boolean stale = false;
	CFErrorRef err = NULL;
	CFURLRef url = CFURLCreateByResolvingBookmarkData(kCFAllocatorDefault, d, opts, NULL, NULL, &stale, &err);
	CFRelease(d);
	if (url == NULL) {
		r.code = plumb_take_code(err);
		return r;
	}
	Boolean started = scoped ? CFURLStartAccessingSecurityScopedResource(url) : false;
	if (CFURLGetFileSystemRepresentation(url, true, (UInt8 *)r.path, sizeof r.path)) {
		r.ok = 1;
		r.code = 0;
		r.stale = stale ? 1 : 0;
	}
	if (started) {
		CFURLStopAccessingSecurityScopedResource(url);
	}
	CFRelease(url);
	return r;
}
*/
import "C"

import (
	"fmt"
	"os"
	"unsafe"

	"plumb.app/backend/internal/core/repo"
)

// CFError code (NSCocoaErrorDomain) that means the bookmark data itself is bad.
const cocoaFileReadCorrupt = 259 // NSFileReadCorruptFileError: the bookmark bytes are not a bookmark

// createPlatform makes a security-scoped bookmark and falls back to a plain bookmark when the scoped one cannot
// be made (decisions/m2-go-16-bookmark-scope.md). It reports false when no bookmark can be made at all.
func createPlatform(abs string) (repo.Locator, bool) {
	if loc, ok := createBookmarkKind(abs, true); ok {
		return loc, true
	}
	return createBookmarkKind(abs, false)
}

// createBookmarkKind makes one kind of bookmark: security-scoped or plain.
func createBookmarkKind(abs string, scoped bool) (repo.Locator, bool) {
	cpath := C.CString(abs)
	defer C.free(unsafe.Pointer(cpath))
	kind, flag := repo.LocatorBookmark, C.int(0)
	if scoped {
		kind, flag = repo.LocatorBookmarkScoped, 1
	}
	r := C.plumb_bookmark_create(cpath, flag)
	if r.data == nil {
		return repo.Locator{}, false
	}
	defer C.free(unsafe.Pointer(r.data))
	return repo.Locator{Kind: kind, Data: C.GoBytes(unsafe.Pointer(r.data), C.int(r.len))}, true
}

// resolvePlatform resolves a bookmark. Any resolve failure except corrupt bookmark data means missing; corrupt data is an error.
func resolvePlatform(loc repo.Locator, storedPath string) (Resolution, error) {
	if len(loc.Data) == 0 {
		return Resolution{}, fmt.Errorf("%w: empty bookmark", ErrInvalidLocator)
	}
	scoped := C.int(0)
	if loc.Kind == repo.LocatorBookmarkScoped {
		scoped = 1
	}
	r := C.plumb_bookmark_resolve((*C.uchar)(unsafe.Pointer(&loc.Data[0])), C.long(len(loc.Data)), scoped)
	if r.ok == 0 {
		if r.code == cocoaFileReadCorrupt {
			return Resolution{}, fmt.Errorf("%w: bookmark did not resolve (CoreFoundation error %d)", ErrInvalidLocator, int64(r.code))
		}
		// Gone, unmounted volume, unreachable target: the locator is valid, the folder is missing (§10.1, §10.17).
		return Resolution{Status: StatusMissing}, nil
	}
	path := C.GoString(&r.path[0])
	stale := r.stale != 0
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		return Resolution{Status: StatusMissing}, nil
	}
	if samePath(path, storedPath) {
		return Resolution{Status: StatusOK, Path: storedPath, Stale: stale}, nil
	}
	return Resolution{Status: StatusMoved, Path: path, Stale: stale}, nil
}
