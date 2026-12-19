#if defined(__XTENSA__)
    .section .iram1.boot, "ax", @progbits
    .global tinygo_esp8266_boot
    .type tinygo_esp8266_boot, @function
    .align 4
    .literal_position
    .literal .Lcache_disable, Cache_Read_Disable
    .literal .Lcache_enable, Cache_Read_Enable
    .literal .Lruntime_main, main
    .literal .Lvecbase, 0x40100000
tinygo_esp8266_boot:
    l32r a0, .Lvecbase
    wsr a0, vecbase
    // Enable mapped flash cache in full cache mode while executing from IRAM.
    l32r a0, .Lcache_disable
    callx0 a0
    l32r a0, .Lcache_enable
    movi.n a2, 0
    movi.n a3, 0
    movi.n a4, 1
    callx0 a0
    rsync
    l32r a0, .Lruntime_main
    jx a0
    .size tinygo_esp8266_boot, .-tinygo_esp8266_boot

    .align 4
    .global Cache_Read_Enable_New
    .type Cache_Read_Enable_New, @function
Cache_Read_Enable_New:
    addi    sp, sp, -16
    s32i.n  a0, sp, 0
    l32r a0, .Lcache_enable
    movi.n a2, 0
    movi.n a3, 0
    movi.n a4, 1
    callx0 a0
    l32i.n a0, sp, 0
    addi sp, sp, 16
    ret.n
    .size Cache_Read_Enable_New, .-Cache_Read_Enable_New
#endif
