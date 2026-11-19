; Preserve the Windows x64 volatile state before observing an entry, then jump
; through MinHook's trampoline without changing the original function ABI.
EXTERN wx_on_hook:PROC
EXTERN wx_original_0:QWORD
EXTERN wx_original_1:QWORD
EXTERN wx_original_2:QWORD
EXTERN wx_original_3:QWORD
.code
WX_OBSERVER MACRO number
wx_hook_&number PROC FRAME
    pushfq
    sub rsp, 240
    .allocstack 248
    .endprolog
    mov [rsp+32], rax
    mov [rsp+40], rcx
    mov [rsp+48], rdx
    mov [rsp+56], r8
    mov [rsp+64], r9
    lea rax, [rsp+248]
    mov [rsp+72], rax
    mov [rsp+80], r10
    mov [rsp+88], r11
    movdqu [rsp+96], xmm0
    movdqu [rsp+112], xmm1
    movdqu [rsp+128], xmm2
    movdqu [rsp+144], xmm3
    movdqu [rsp+160], xmm4
    movdqu [rsp+176], xmm5
    lea rcx, [rsp+40]
    mov edx, number
    call wx_on_hook
    movdqu xmm0, [rsp+96]
    movdqu xmm1, [rsp+112]
    movdqu xmm2, [rsp+128]
    movdqu xmm3, [rsp+144]
    movdqu xmm4, [rsp+160]
    movdqu xmm5, [rsp+176]
    push QWORD PTR [rsp+240]
    popfq
    mov rax, [rsp+32]
    mov rcx, [rsp+40]
    mov rdx, [rsp+48]
    mov r8, [rsp+56]
    mov r9, [rsp+64]
    mov r10, [rsp+80]
    mov r11, [rsp+88]
    lea rsp, [rsp+248]
    jmp QWORD PTR [wx_original_&number]
wx_hook_&number ENDP
ENDM
WX_OBSERVER 0
WX_OBSERVER 1
WX_OBSERVER 2
WX_OBSERVER 3
END
