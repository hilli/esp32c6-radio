package image

import (
	"debug/elf"
	"testing"
)

func TestCompressedConditionalBranchRejectsUncheckedSRAM(t *testing.T) {
	// Literal RV32C C.BEQZ s0,+2. The taken PC is exactly outside this
	// only verified function; accepting it would skip closure validation.
	root := elf.Symbol{Value: ramBase, Size: 2}
	if err := checkRVControlClosure([]byte{0x09, 0xc0}, ramBase, []elf.Symbol{root}); err == nil {
		t.Fatal("C.BEQZ taken target outside verified closure was accepted")
	}
}

func TestCompressedConditionalLiteralTargets(t *testing.T) {
	// Hand-encoded CB-format vectors from imm[8|4:3|7:6|2:1|5].
	// No encoder under test constructs these literal instruction bytes.
	for _, tc := range []struct {
		name   string
		code   []byte
		offset int64
	}{
		{"beq-zero", []byte{0x01, 0xc0}, 0},
		{"beq-forward", []byte{0x09, 0xc0}, 2},
		{"beq-bit1-plus-bit2", []byte{0x19, 0xc0}, 6},
		{"beq-max", []byte{0x7d, 0xcc}, 254},
		{"beq-min", []byte{0x01, 0xd0}, -256},
		{"beq-backward", []byte{0x7d, 0xdc}, -2},
		{"bne-zero", []byte{0x01, 0xe0}, 0},
		{"bne-forward", []byte{0x09, 0xe0}, 2},
		{"bne-max", []byte{0x7d, 0xec}, 254},
		{"bne-min", []byte{0x01, 0xf0}, -256},
		{"bne-backward", []byte{0x7d, 0xfc}, -2},
		{"beq-imm3", []byte{0x01, 0xc4}, 8},
		{"beq-imm5", []byte{0x05, 0xc0}, 32},
		{"bne-imm6", []byte{0x21, 0xe0}, 64},
		{"bne-imm7", []byte{0x41, 0xe0}, 128},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := uint64(ramBase + 512)
			code := append(append([]byte(nil), tc.code...), 0x01, 0x00)
			root := elf.Symbol{Value: base, Size: uint64(len(code))}
			target := uint64(int64(base) + tc.offset)
			fn := elf.Symbol{Value: target, Size: 2}
			if err := checkRVControlClosure(code, base, []elf.Symbol{root, fn}); err != nil {
				t.Fatal(err)
			}
			if (tc.offset < 0 || tc.offset >= int64(len(code))) && checkRVControlClosure(code, base, []elf.Symbol{root}) == nil {
				t.Fatal("wrong decoded target or closure not checked")
			}
		})
	}
}

func TestCompressedConditionalMemoryEdges(t *testing.T) {
	for _, tc := range []struct {
		base uint64
		code []byte
		bad  bool
	}{
		{0x40000000, []byte{0x7d, 0xfc}, true},
		{0x4004fffe, []byte{0x09, 0xc0}, true},
		{ramBase, []byte{0x7d, 0xdc}, true},
		{ramLimit - 2, []byte{0x09, 0xe0}, true},
		{flashBase, []byte{0x01, 0xc0}, true},
		{0x40000100, []byte{0x09, 0xe0}, false},
		{ramBase + 2, []byte{0x7d, 0xdc}, false},
	} {
		err := checkRVControl(tc.code, tc.base)
		if (err != nil) != tc.bad {
			t.Fatalf("%#x %x: %v", tc.base, tc.code, err)
		}
	}
}

func TestRVProofRejectsMisalignedReservedAndTruncated(t *testing.T) {
	for _, code := range [][]byte{
		{0x09},                   // partial compressed
		{0x63, 0x00},             // partial 32-bit
		{0x00, 0x00},             // C.UNIMP / reserved C.ADDI4SPN immediate
		{0x00, 0x80},             // reserved quadrant0 funct4
		{0x02, 0x40},             // C.LWSP rd=x0
		{0x02, 0x80},             // reserved C.JR rs1=x0
		{0x02, 0x90},             // C.EBREAK, not a return
		{0x1f, 0x00, 0x00, 0x00}, // unsupported >=48-bit
		{0x63, 0x20, 0x00, 0x00}, // reserved branch funct3=2
		{0x67, 0x90, 0x00, 0x00}, // reserved JALR funct3=1
	} {
		if checkRVControl(code, ramBase) == nil {
			t.Fatalf("invalid %x accepted", code)
		}
	}
	if checkRVControl([]byte{0x01, 0xc0}, ramBase+1) == nil {
		t.Fatal("misaligned instruction range")
	}
	if closedTarget(ramBase, 1, nil) == nil {
		t.Fatal("odd taken target")
	}
	fn := elf.Symbol{Value: ramBase, Size: 2}
	if closedTarget(ramBase, 2, []elf.Symbol{fn}) == nil {
		t.Fatal("exclusive closure end admitted")
	}
	if checkRVControl([]byte{0x01, 0xc0}, 0x100000000) == nil {
		t.Fatal("non-RV32 address")
	}
}
