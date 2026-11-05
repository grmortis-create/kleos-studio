package api

import (
	"reflect"
	"testing"
)

func TestBrandEmails(t *testing.T) {
	// The address behind data-cfemail: the key 0x42, then each byte XOR 0x42.
	key := byte(0x42)
	hidden := []byte{key}
	for _, b := range []byte("press@brand.gr") {
		hidden = append(hidden, b^key)
	}
	const digits = "0123456789abcdef"
	encoded := ""
	for _, b := range hidden {
		encoded += string(digits[b>>4]) + string(digits[b&15])
	}
	if got := decodeCFEmail(encoded); got != "press@brand.gr" {
		t.Fatalf("decode %q", got)
	}
	if decodeCFEmail("zz") != "" || decodeCFEmail("aa") != "" {
		t.Error("bad input must give nothing")
	}
	page := `<a href="/cdn-cgi/l/email-protection#` + encoded + `">x</a>
	<a class="__cf_email__" data-cfemail="` + encoded + `">[email protected]</a>
	info@brand.gr marketing@brand.gr logo@2x.png someone@other.com test@example.com
	9765ee91544348309ca8564e59eba16d@debug.brand.gr 9765ee91544348309ca8@errors.brand.gr`
	got := brandEmails(page, "brand.gr")
	want := []string{"marketing@brand.gr", "press@brand.gr", "info@brand.gr", "someone@other.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
