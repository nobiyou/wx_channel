package liteapp

import (
	"debug/pe"
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

const supportedRuntimeSHA256 = "852ace3fc1d2d865ac99f3b87bf83c28595a5076577ce498801a9eab2b74fe48"
const nativeSafeStartFailure uint32 = 0x574c0001

var errNativeRetained = errors.New("native LiteApp DLL retained because safe unload was not confirmed")

func encodeNativeCommand(command nativeCommand) ([]byte, error) {
	if command.Kind < 1 || command.Kind > 3 || (command.Kind != 1 && command.Code != "") {
		return nil, errors.New("invalid native LiteApp command")
	}
	text := utf16.Encode([]rune(command.Code))
	if len(text)*2 > 2<<20 {
		return nil, errors.New("native LiteApp script exceeds limit")
	}
	packet := make([]byte, 24+len(text)*2)
	binary.LittleEndian.PutUint32(packet, command.Kind)
	binary.LittleEndian.PutUint32(packet[4:], uint32(len(text)*2))
	binary.LittleEndian.PutUint64(packet[8:], command.Page)
	binary.LittleEndian.PutUint64(packet[16:], command.Call)
	for index, value := range text {
		binary.LittleEndian.PutUint16(packet[24+index*2:], value)
	}
	return packet, nil
}

// Read the export RVA without loading any untrusted DLL into the Go host.
func nativeStartRVA(path string) (uint32, error) {
	file, err := pe.Open(path)
	if err != nil {
		return 0, errors.New("open native LiteApp DLL failed")
	}
	defer file.Close()
	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || file.Characteristics&pe.IMAGE_FILE_DLL == 0 {
		return 0, errors.New("native LiteApp DLL must be Windows x64")
	}
	read := func(address, size uint32) ([]byte, error) {
		for _, section := range file.Sections {
			if address >= section.VirtualAddress && uint64(address-section.VirtualAddress)+uint64(size) <= uint64(section.Size) {
				bytes, err := section.Data()
				if err != nil {
					return nil, err
				}
				offset := address - section.VirtualAddress
				if uint64(offset)+uint64(size) > uint64(len(bytes)) {
					break
				}
				return bytes[offset : offset+size], nil
			}
		}
		return nil, errors.New("native LiteApp DLL contains an invalid export")
	}
	exports := header.DataDirectory[0]
	data, err := read(exports.VirtualAddress, 40)
	if err != nil {
		return 0, err
	}
	count := binary.LittleEndian.Uint32(data[24:])
	if count > 65536 {
		return 0, errors.New("native LiteApp DLL export limit exceeded")
	}
	functions, names, ordinals := binary.LittleEndian.Uint32(data[28:]), binary.LittleEndian.Uint32(data[32:]), binary.LittleEndian.Uint32(data[36:])
	for index := uint32(0); index < count; index++ {
		namePointer, err := read(names+index*4, 4)
		if err != nil {
			return 0, err
		}
		nameAddress := binary.LittleEndian.Uint32(namePointer)
		name := ""
		for offset := uint32(0); offset < 128; offset++ {
			byte, err := read(nameAddress+offset, 1)
			if err != nil {
				return 0, err
			}
			if byte[0] == 0 {
				break
			}
			name += string(byte)
		}
		if name != "WxLiteAppStart" {
			continue
		}
		ordinal, err := read(ordinals+index*2, 2)
		if err != nil {
			return 0, err
		}
		function, err := read(functions+uint32(binary.LittleEndian.Uint16(ordinal))*4, 4)
		if err != nil {
			return 0, err
		}
		rva := binary.LittleEndian.Uint32(function)
		if rva >= exports.VirtualAddress && uint64(rva) < uint64(exports.VirtualAddress)+uint64(exports.Size) {
			return 0, errors.New("native LiteApp start export cannot be forwarded")
		}
		for _, section := range file.Sections {
			if rva >= section.VirtualAddress && uint64(rva) < uint64(section.VirtualAddress)+uint64(section.Size) && section.Characteristics&0x20000000 != 0 {
				return rva, nil
			}
		}
		return 0, errors.New("native LiteApp start export is not executable")
	}
	return 0, errors.New("native LiteApp DLL has no start export")
}
