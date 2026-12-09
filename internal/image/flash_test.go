package image

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"testing"
)

func TestSettingsPartitionBounds(t *testing.T) {
	for _, tc := range []struct {
		addr, size uint64
		bad        bool
	}{
		{flashBase, settingsStart, false}, {flashBase + settingsStart - 4, 4, false},
		{flashBase + settingsStart - 4, 8, true}, {flashBase + settingsStart, 4, true},
		{flashBase - 4, 4, true}, {flashBase, 1 << 63, true},
	} {
		if err := flashRange(tc.addr, tc.size); (err != nil) != tc.bad {
			t.Fatal(tc, err)
		}
	}
}
func TestFlashControlProofRejectsXIPAndIndirect(t *testing.T) {
	code := make([]byte, 8)
	// AUIPC ra, 0x1800000; JALR ra, ra: SRAM->XIP is forbidden.
	binary.LittleEndian.PutUint32(code, 0x01800097)
	binary.LittleEndian.PutUint32(code[4:], 0x000080e7)
	if checkRVControl(code, ramBase) == nil {
		t.Fatal("accepted XIP call")
	}
	binary.LittleEndian.PutUint32(code, 0x000080e7)
	if checkRVControl(code[:4], ramBase) == nil {
		t.Fatal("accepted unknown indirect call")
	}
	if err := checkRVControl([]byte{0x82, 0x80}, ramBase); err != nil {
		t.Fatal("rejected return", err)
	}
}

func TestFlashBridgeChecksConditionalClosure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		code   []byte
		bad    bool
		shared bool
	}{
		{"taken-escape", []byte{0x11, 0xc0, 0x82, 0x80}, true, false},
		{"fallthrough-escape", []byte{0x01, 0xc0}, true, false},
		{"both-edges-inside", []byte{0x01, 0xc0, 0x82, 0x80}, false, false},
		{"shared-taken-escape", []byte{0x11, 0xc0, 0x82, 0x80}, true, true},
		{"shared-fallthrough-escape", []byte{0x01, 0xc0}, true, true},
		{"shared-both-edges-inside", []byte{0x01, 0xc0, 0x82, 0x80}, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Minimal synthetic ELF32: one SRAM function and an empty
			// relocation section. No compiler or firmware fixture is needed.
			names := []byte("\x00.iram\x00.rela.iram\x00.shstrtab\x00")
			shoff := (52 + len(tc.code) + len(names) + 3) &^ 3
			data := make([]byte, shoff+4*40)
			copy(data, []byte{0x7f, 'E', 'L', 'F', 1, 1, 1})
			put16 := func(off int, value uint16) { binary.LittleEndian.PutUint16(data[off:], value) }
			put32 := func(off int, value uint32) { binary.LittleEndian.PutUint32(data[off:], value) }
			put16(16, uint16(elf.ET_EXEC))
			put16(18, uint16(elf.EM_RISCV))
			put32(20, 1)
			put32(32, uint32(shoff))
			put16(40, 52)
			put16(46, 40)
			put16(48, 4)
			put16(50, 3)
			copy(data[52:], tc.code)
			copy(data[52+len(tc.code):], names)
			for index, fields := range [][10]uint32{
				{},
				{1, uint32(elf.SHT_PROGBITS), 6, uint32(ramBase), 52, uint32(len(tc.code)), 0, 0, 2, 0},
				{7, uint32(elf.SHT_RELA), 0, 0, 52, 0, 0, 1, 4, 12},
				{18, uint32(elf.SHT_STRTAB), 0, 0, uint32(52 + len(tc.code)), uint32(len(names)), 0, 0, 1, 0},
			} {
				for field, value := range fields {
					put32(shoff+index*40+field*4, value)
				}
			}
			f, err := elf.NewFile(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			fn := elf.Symbol{Name: "c6_flash_mutate", Value: ramBase, Size: uint64(len(tc.code)), Section: 1, Info: byte(elf.STT_FUNC)}
			if tc.shared {
				fn.Name = "c6_shared_v2_flash_mutate"
			}
			err = checkFlashBridge(f, []elf.Symbol{fn})
			if (err != nil) != tc.bad {
				t.Fatalf("bridge conditional closure: got %v, want rejection %v", err, tc.bad)
			}
		})
	}
}
