package liteapp

import (
	"debug/pe"
	"encoding/binary"
	"os"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestNativeDLLHasNoInterpreterOrCompilerRuntimeDependency(t *testing.T) {
	path := os.Getenv("WX_CHANNEL_TEST_NATIVE_DLL")
	if path == "" {
		t.Skip("requires the locally built native test DLL")
	}
	path = nativeDLLForTest(t, path)
	file, err := pe.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// debug/pe.ImportedLibraries is an unimplemented stub; symbol names include
	// the actual import DLL after ':' for both MSVC and MinGW PE files.
	imports, err := file.ImportedSymbols()
	if err != nil || len(imports) == 0 {
		t.Fatalf("DLL imports unavailable: %v", err)
	}
	for _, name := range imports {
		for _, dependency := range []string{"python", "frida", "vcruntime", "msvcp", "libgcc", "libstdc++", "libwinpthread"} {
			if strings.Contains(strings.ToLower(name), dependency) {
				t.Fatalf("DLL requires non-system runtime %s", name)
			}
		}
	}
}

func TestNativeCommandPreservesX64PointersAndUTF16(t *testing.T) {
	command := nativeCommand{Kind: 1, Page: 0x1234567887654321, Call: 18446744073709551615, Code: "标题😀"}
	packet, err := encodeNativeCommand(command)
	if err != nil {
		t.Fatal(err)
	}
	if binary.LittleEndian.Uint64(packet[8:]) != command.Page || binary.LittleEndian.Uint64(packet[16:]) != command.Call {
		t.Fatal("native x64 values lost precision")
	}
	var units []uint16
	for index := 24; index < len(packet); index += 2 {
		units = append(units, binary.LittleEndian.Uint16(packet[index:]))
	}
	if string(utf16.Decode(units)) != command.Code || int(binary.LittleEndian.Uint32(packet[4:])) != len(packet)-24 {
		t.Fatal("native UTF16 command changed")
	}
	for _, bad := range []nativeCommand{{Kind: 0}, {Kind: 4}, {Kind: 2, Code: "unexpected"}, {Kind: 1, Code: strings.Repeat("x", (1<<20)+1)}} {
		if _, err := encodeNativeCommand(bad); err == nil {
			t.Fatal("invalid native command accepted")
		}
	}
}
