// Package maps contains only the part of the upstream package that hash/maphash uses.
package maps

// Use64BitHash is true because TinyGo's hash/maphash calculates a 64-bit hash on all targets.
const Use64BitHash = true
