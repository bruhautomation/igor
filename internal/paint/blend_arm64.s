#include "textflag.h"

// func blendRow(dst, under, over *uint32, n int, a uint64)
// Lays over on under, a of 256 of it (1 to 255), for n times eight pixels.
TEXT ·blendRow(SB), NOSPLIT, $0-40
	MOVD dst+0(FP), R0
	MOVD under+8(FP), R1
	MOVD over+16(FP), R2
	MOVD n+24(FP), R3
	MOVD a+32(FP), R4
	MOVD $256, R5
	SUB  R4, R5, R5
	VDUP R4, V30.B16
	VDUP R5, V31.B16
	CBZ  R3, done

loop:
	PRFM   256(R1), PLDL1KEEP
	PRFM   256(R2), PLDL1KEEP
	VLD1.P 32(R1), [V0.B16, V1.B16]
	VLD1.P 32(R2), [V2.B16, V3.B16]
	WORD   $0x2e3fc004 // UMULL  V4.8H, V0.8B, V31.8B
	WORD   $0x6e3fc005 // UMULL2 V5.8H, V0.16B, V31.16B
	WORD   $0x2e3fc026 // UMULL  V6.8H, V1.8B, V31.8B
	WORD   $0x6e3fc027 // UMULL2 V7.8H, V1.16B, V31.16B
	WORD   $0x2e3e8044 // UMLAL  V4.8H, V2.8B, V30.8B
	WORD   $0x6e3e8045 // UMLAL2 V5.8H, V2.16B, V30.16B
	WORD   $0x2e3e8066 // UMLAL  V6.8H, V3.8B, V30.8B
	WORD   $0x6e3e8067 // UMLAL2 V7.8H, V3.16B, V30.16B
	WORD   $0x0f088490 // SHRN   V16.8B, V4.8H, #8
	WORD   $0x4f0884b0 // SHRN2  V16.16B, V5.8H, #8
	WORD   $0x0f0884d1 // SHRN   V17.8B, V6.8H, #8
	WORD   $0x4f0884f1 // SHRN2  V17.16B, V7.8H, #8
	VST1.P [V16.B16, V17.B16], 32(R0)
	SUB    $1, R3, R3
	CBNZ   R3, loop

done:
	RET
