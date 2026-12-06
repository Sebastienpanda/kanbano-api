package utils

import (
	"reflect"
	"strings"
)

// ContainsNUL reports whether a string reachable from v contains a NUL
// character, which PostgreSQL rejects in a text value.
func ContainsNUL(v any) bool {
	return containsNUL(reflect.ValueOf(v))
}

func containsNUL(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.String:
		return strings.ContainsRune(v.String(), 0)
	case reflect.Pointer, reflect.Interface:
		return !v.IsNil() && containsNUL(v.Elem())
	case reflect.Struct:
		for i := range v.NumField() {
			if containsNUL(v.Field(i)) {
				return true
			}
		}
	case reflect.Slice, reflect.Array:
		for i := range v.Len() {
			if containsNUL(v.Index(i)) {
				return true
			}
		}
	case reflect.Map:
		for _, k := range v.MapKeys() {
			if containsNUL(k) || containsNUL(v.MapIndex(k)) {
				return true
			}
		}
	}
	return false
}
