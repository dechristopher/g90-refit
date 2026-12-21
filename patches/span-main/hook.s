.syntax unified
.cpu cortex-m4
.fpu fpv4-sp-d16
.thumb
.text
.globl hook0
hook0:                       @ pixel 0 entry: s15 == 0.0
  vmov.f32 s0, s15
.globl hook
hook:                        @ s0 = pixel index, s17 = 6.4
  ldr   r3, =0x20000194      @ z, written by the firmware's own (orphaned) scale setter
  vldr  s1, [r3]
  vmul.f32 s0, s0, s17       @ same rounding order as stock
  vmul.f32 s0, s0, s1
  vmov.f32 s2, #1.0
  vsub.f32 s1, s2, s1
  vldr  s2, half
  vfma.f32 s0, s1, s2        @ + 512*(1-z)
  ldr   r3, =0x080167c9      @ tail-call ceilf
  bx    r3
.align 2
half: .float 512.0
.ltorg
