package uefi

import "unsafe"

// InputKey is a key press read from the console. Keys without a
// Unicode character, such as the arrow keys, have UnicodeChar set to 0 and
// are identified by ScanCode.
type InputKey struct {
	ScanCode    uint16
	UnicodeChar CHAR16
}

// SimpleTextInput reads keys from the console.
// See UEFI Specification 2.10, section 12.3.
type SimpleTextInput struct {
	reset         uintptr
	readKeyStroke uintptr
	WaitForKey    EFI_EVENT
}

func (p *SimpleTextInput) Reset(extendedVerification BOOLEAN) EFI_STATUS {
	return UefiCall2(p.reset, uintptr(unsafe.Pointer(p)), booleanArg(extendedVerification))
}

// ReadKeyStroke reads the next key without waiting. It returns EFI_NOT_READY
// if no key is waiting.
func (p *SimpleTextInput) ReadKeyStroke(key *InputKey) EFI_STATUS {
	return uefiCall2Ptr(p.readKeyStroke, unsafe.Pointer(p), unsafe.Pointer(key))
}
