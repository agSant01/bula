//go:build darwin

package crypto

import (
	"crypto/sha512"
	"encoding/hex"
	"os"
	"path/filepath"
	"unsafe"
)

/*
#cgo LDFLAGS: -framework Security -framework CoreFoundation
#include <CoreFoundation/CoreFoundation.h>
#include <Security/Security.h>
#include <stdlib.h>
#include <string.h>

static CFStringRef cfstr(const char *s) {
	return CFStringCreateWithCString(kCFAllocatorDefault, s, kCFStringEncodingUTF8);
}

static int kc_put(const char *service, const char *account, const void *data, int n) {
	CFStringRef svc = cfstr(service);
	CFStringRef acc = cfstr(account);
	if (svc == NULL || acc == NULL) {
		if (svc) CFRelease(svc);
		if (acc) CFRelease(acc);
		return -1;
	}
	CFDataRef payload = CFDataCreate(kCFAllocatorDefault, data, n);
	CFMutableDictionaryRef query = CFDictionaryCreateMutable(kCFAllocatorDefault, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(query, kSecAttrService, svc);
	CFDictionarySetValue(query, kSecAttrAccount, acc);
	SecItemDelete(query);
	CFDictionarySetValue(query, kSecValueData, payload);
	CFDictionarySetValue(query, kSecAttrAccessible, kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly);
	OSStatus st = SecItemAdd(query, NULL);
	CFRelease(query);
	CFRelease(payload);
	CFRelease(acc);
	CFRelease(svc);
	return (int)st;
}

static int kc_get(const char *service, const char *account, void *out, int cap, int *n) {
	CFStringRef svc = cfstr(service);
	CFStringRef acc = cfstr(account);
	if (svc == NULL || acc == NULL) {
		if (svc) CFRelease(svc);
		if (acc) CFRelease(acc);
		return -1;
	}
	CFMutableDictionaryRef query = CFDictionaryCreateMutable(kCFAllocatorDefault, 0, &kCFTypeDictionaryKeyCallBacks, &kCFTypeDictionaryValueCallBacks);
	CFDictionarySetValue(query, kSecClass, kSecClassGenericPassword);
	CFDictionarySetValue(query, kSecAttrService, svc);
	CFDictionarySetValue(query, kSecAttrAccount, acc);
	CFDictionarySetValue(query, kSecReturnData, kCFBooleanTrue);
	CFDictionarySetValue(query, kSecMatchLimit, kSecMatchLimitOne);
	CFTypeRef result = NULL;
	OSStatus st = SecItemCopyMatching(query, &result);
	CFRelease(query);
	CFRelease(acc);
	CFRelease(svc);
	if (st != errSecSuccess || result == NULL) {
		return (int)st;
	}
	CFDataRef data = (CFDataRef)result;
	int len = (int)CFDataGetLength(data);
	if (len > cap || len < 0) {
		CFRelease(result);
		return -1;
	}
	memcpy(out, CFDataGetBytePtr(data), (size_t)len);
	*n = len;
	CFRelease(result);
	return 0;
}
*/
import "C"

const keychainService = "bula.identity"

func wrapKey(dir string) ([]byte, error) {
	account := wrapAccount(dir)
	if key, err := keychainGet(account); err == nil {
		_ = os.Remove(filepath.Join(dir, wrapKeyFile))
		return key, nil
	}
	key, err := fileWrapKey(dir)
	if err != nil {
		return nil, err
	}
	if keychainPut(account, key) == nil {
		_ = os.Remove(filepath.Join(dir, wrapKeyFile))
	}
	return key, nil
}

func wrapAccount(dir string) string {
	sum := sha512.Sum384([]byte(filepath.Clean(dir)))
	return hex.EncodeToString(sum[:16])
}

func keychainPut(account string, key []byte) error {
	svc := C.CString(keychainService)
	acc := C.CString(account)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	st := C.kc_put(svc, acc, unsafe.Pointer(&key[0]), C.int(len(key)))
	if st != 0 {
		return os.ErrPermission
	}
	return nil
}

func keychainGet(account string) ([]byte, error) {
	svc := C.CString(keychainService)
	acc := C.CString(account)
	defer C.free(unsafe.Pointer(svc))
	defer C.free(unsafe.Pointer(acc))
	out := make([]byte, wrapKeySize)
	var n C.int
	st := C.kc_get(svc, acc, unsafe.Pointer(&out[0]), C.int(len(out)), &n)
	if st != 0 || int(n) != wrapKeySize {
		return nil, os.ErrNotExist
	}
	return out, nil
}
