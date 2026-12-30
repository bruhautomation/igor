#include "textflag.h"

// func turnBlocks(dst *uint32, dstBy int, src *uint32, srcBy int, n int, swap *[16]byte)
// Takes 16 rows of 4n pixels and writes 4n rows of 16: each of the 16 rows becomes a column. The steps
// from row to row are in bytes and may be negative. swap says where each byte of four pixels goes.
TEXT ·turnBlocks(SB), NOSPLIT, $0-48
	MOVD dst+0(FP), R0
	MOVD dstBy+8(FP), R1
	MOVD src+16(FP), R2
	MOVD srcBy+24(FP), R3
	MOVD n+32(FP), R4
	MOVD swap+40(FP), R5
	VLD1 (R5), [V31.B16]
	MOVD $0, R9
	CBZ  R4, done

loop:
	// Every fourth time a new cache line begins: ask for the ones after the next, of all 16 rows.
	AND  $3, R9, R10
	CBNZ R10, load
	ADD  $192, R2, R6
	MOVD $16, R7
ahead:
	PRFM (R6), PLDL1KEEP
	ADD  R3, R6, R6
	SUB  $1, R7, R7
	CBNZ R7, ahead

load:
	MOVD R2, R6
	VLD1 (R6), [V0.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V1.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V2.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V3.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V4.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V5.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V6.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V7.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V8.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V9.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V10.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V11.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V12.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V13.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V14.B16]
	ADD  R3, R6, R6
	VLD1 (R6), [V15.B16]

#define TURN4(a, b, c, d) \
	VTRN1 b.S4, a.S4, V16.S4 \
	VTRN2 b.S4, a.S4, V17.S4 \
	VTRN1 d.S4, c.S4, V18.S4 \
	VTRN2 d.S4, c.S4, V19.S4 \
	VTRN1 V18.D2, V16.D2, a.D2 \
	VTRN1 V19.D2, V17.D2, b.D2 \
	VTRN2 V18.D2, V16.D2, c.D2 \
	VTRN2 V19.D2, V17.D2, d.D2 \
	VTBL V31.B16, [a.B16], a.B16 \
	VTBL V31.B16, [b.B16], b.B16 \
	VTBL V31.B16, [c.B16], c.B16 \
	VTBL V31.B16, [d.B16], d.B16

	TURN4(V0, V1, V2, V3)
	TURN4(V4, V5, V6, V7)
	TURN4(V8, V9, V10, V11)
	TURN4(V12, V13, V14, V15)

	FSTPQ (F0, F4), (R0)
	FSTPQ (F8, F12), 32(R0)
	ADD   R1, R0, R0
	FSTPQ (F1, F5), (R0)
	FSTPQ (F9, F13), 32(R0)
	ADD   R1, R0, R0
	FSTPQ (F2, F6), (R0)
	FSTPQ (F10, F14), 32(R0)
	ADD   R1, R0, R0
	FSTPQ (F3, F7), (R0)
	FSTPQ (F11, F15), 32(R0)
	ADD   R1, R0, R0

	ADD  $16, R2, R2
	ADD  $1, R9, R9
	CMP  R4, R9
	BLT  loop
done:
	RET
