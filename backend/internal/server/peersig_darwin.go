//go:build darwin && cgo

package server

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <Security/Security.h>
#include <sys/socket.h>
#include <sys/un.h>
#include <string.h>

#ifndef LOCAL_PEERTOKEN
#define LOCAL_PEERTOKEN 0x006
#endif

typedef struct {
	int status;
	int adhoc;
	char team[128];
	char path[1024];
} plumb_ident;

static int plumb_peer_token(int fd, audit_token_t *tok) {
	socklen_t len = sizeof(*tok);
	return getsockopt(fd, SOL_LOCAL, LOCAL_PEERTOKEN, tok, &len);
}

static void plumb_describe(SecCodeRef code, plumb_ident *out) {
	out->status = (int)SecCodeCheckValidity(code, kSecCSDefaultFlags, NULL);
	CFDictionaryRef info = NULL;
	if (SecCodeCopySigningInformation((SecStaticCodeRef)code, kSecCSSigningInformation, &info) == errSecSuccess && info) {
		CFStringRef team = (CFStringRef)CFDictionaryGetValue(info, kSecCodeInfoTeamIdentifier);
		if (team) CFStringGetCString(team, out->team, sizeof out->team, kCFStringEncodingUTF8);
		CFNumberRef flags = (CFNumberRef)CFDictionaryGetValue(info, kSecCodeInfoFlags);
		uint32_t f = 0;
		if (flags) CFNumberGetValue(flags, kCFNumberSInt32Type, &f);
		out->adhoc = (f & kSecCodeSignatureAdhoc) != 0;
		CFRelease(info);
	}
	CFURLRef url = NULL;
	if (SecCodeCopyPath((SecStaticCodeRef)code, kSecCSDefaultFlags, &url) == errSecSuccess && url) {
		CFURLGetFileSystemRepresentation(url, true, (UInt8 *)out->path, sizeof out->path);
		CFRelease(url);
	}
}

static int plumb_guest(const audit_token_t *tok, plumb_ident *out) {
	memset(out, 0, sizeof *out);
	CFDataRef data = CFDataCreate(NULL, (const UInt8 *)tok, sizeof *tok);
	const void *keys[] = { kSecGuestAttributeAudit };
	const void *vals[] = { data };
	CFDictionaryRef attrs = CFDictionaryCreate(NULL, keys, vals, 1, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	SecCodeRef code = NULL;
	OSStatus st = SecCodeCopyGuestWithAttributes(NULL, attrs, kSecCSDefaultFlags, &code);
	CFRelease(attrs);
	CFRelease(data);
	if (st != errSecSuccess || !code) return (int)st;
	plumb_describe(code, out);
	CFRelease(code);
	return 0;
}

static int plumb_self(plumb_ident *out) {
	memset(out, 0, sizeof *out);
	SecCodeRef code = NULL;
	OSStatus st = SecCodeCopySelf(kSecCSDefaultFlags, &code);
	if (st != errSecSuccess || !code) return (int)st;
	plumb_describe(code, out);
	CFRelease(code);
	return 0;
}
*/
import "C"

import "fmt"

// securityVerifier reads signatures with the Security framework: SecCodeCopyGuestWithAttributes on the peer's audit
// token, then SecCodeCheckValidity and the signing information (Team Identifier, ad-hoc flag, path).
type securityVerifier struct{}

func defaultVerifier() CodeVerifier { return securityVerifier{} }

// peerProcessInfo reads the peer's audit token with LOCAL_PEERTOKEN; pid is val[5], pid version val[7].
func peerProcessInfo(fd uintptr) (PeerProcess, error) {
	var tok C.audit_token_t
	if rc, err := C.plumb_peer_token(C.int(fd), &tok); rc != 0 {
		return PeerProcess{}, fmt.Errorf("LOCAL_PEERTOKEN: %w", err)
	}
	var p PeerProcess
	for i := range p.Token {
		p.Token[i] = uint32(tok.val[i])
	}
	p.PID, p.Version = int32(p.Token[5]), p.Token[7]
	return p, nil
}

func (securityVerifier) Self() (CodeIdentity, error) {
	var out C.plumb_ident
	if st := C.plumb_self(&out); st != 0 {
		return CodeIdentity{}, fmt.Errorf("SecCodeCopySelf: OSStatus %d", int(st))
	}
	return identity(&out), nil
}

func (securityVerifier) Peer(p PeerProcess) (CodeIdentity, error) {
	var tok C.audit_token_t
	for i := range p.Token {
		tok.val[i] = C.uint(p.Token[i])
	}
	var out C.plumb_ident
	if st := C.plumb_guest(&tok, &out); st != 0 {
		return CodeIdentity{}, fmt.Errorf("SecCodeCopyGuestWithAttributes: OSStatus %d", int(st))
	}
	return identity(&out), nil
}

func identity(out *C.plumb_ident) CodeIdentity {
	id := CodeIdentity{
		Path:   C.GoString(&out.path[0]),
		TeamID: C.GoString(&out.team[0]),
		Signed: out.status == 0,
		AdHoc:  out.adhoc != 0,
	}
	if id.AdHoc {
		id.TeamID = ""
	}
	return id
}
