package ot

import "testing"

func TestDEP13TablesLookup(t *testing.T) {
	if BidiMirror('(') != ')' || BidiMirror('a') != 'a' {
		t.Fatal("BidiMirror lookup broken")
	}
	if got := getScriptTag('a'); got != "Latn" {
		t.Fatalf("getScriptTag(a) = %q", got)
	}
	if got := getScriptTag(0x0627); got != "Arab" {
		t.Fatalf("getScriptTag(alef) = %q", got)
	}
	if got := getScriptTag(0x10FFFF); got != "Zzzz" {
		t.Fatalf("getScriptTag(max) = %q", got)
	}
}
