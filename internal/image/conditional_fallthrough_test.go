package image

import (
	"debug/elf"
	"testing"
)

func TestConditionalFallthroughCannotEscapeVerifiedClosure(t *testing.T) {
	for _, tc := range []struct {
		name string
		code []byte
	}{
		{"c-beqz", []byte{0x01, 0xc0}},
		{"c-bnez", []byte{0x01, 0xe0}},
		{"beq32", []byte{0x63, 0x00, 0x04, 0x00}},
		{"bne32", []byte{0x63, 0x10, 0x04, 0x00}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := uint64(0x40800200)
			fn := elf.Symbol{Value: base, Size: uint64(len(tc.code))}
			if err := checkRVControlClosure(tc.code, base, []elf.Symbol{fn}); err == nil {
				t.Fatal("self-taken edge was valid but conditional fallthrough escaped the verified closure")
			}
		})
	}
}

func TestConditionalBothSuccessorsVerified(t *testing.T) {
	for _, code := range [][]byte{
		{0x01, 0xc0, 0x01, 0x00},
		{0x01, 0xe0, 0x01, 0x00},
		{0x63, 0x00, 0x04, 0x00, 0x01, 0x00, 0x01, 0x00},
		{0x63, 0x10, 0x04, 0x00, 0x01, 0x00, 0x01, 0x00},
	} {
		base := uint64(0x40800200)
		fn := elf.Symbol{Value: base, Size: uint64(len(code))}
		if err := checkRVControlClosure(code, base, []elf.Symbol{fn}); err != nil {
			t.Fatal(err)
		}
		if err := checkRVControl(code, 0x40000100); err != nil {
			t.Fatal("valid ROM successors", err)
		}
	}
	if checkRVControl([]byte{0x01, 0xc0}, 0x4004fffe) == nil {
		t.Fatal("ROM fallthrough crossed executable ceiling")
	}
}
