#pragma once
#include <stdint.h>
#include <unicorn/unicorn.h>

enum { WIDTH = 160, HEIGHT = 128 };

typedef struct {
    double us, slower;
    int64_t at;
    uint32_t ticks;                                            // where the firmware counts ms
    uintptr_t who;                                             // a cgo.Handle of the func(ms int) to call
} Clock;

typedef struct {
    uint16_t lcd[HEIGHT][WIDTH];
    int32_t window[4];                                         // columns from, to; rows from, to
    int64_t at;
    int32_t command, count, data, wrong;
    uint8_t args[4], pins[0x1000];
    Clock *clock;
} Screen;

typedef struct {
    uint32_t at;
    int32_t pass;
} Stop;

typedef struct {
    uint8_t bytes[0x1000];
    uint32_t base;
    int32_t watched[2];                                        // from, to: what the test wants to know of, for reading and for writing
    int32_t written[2];
    uintptr_t who;
} Page;

typedef struct {
    int32_t closed, pulled;                                    // contacts: by somebody, and by the radio itself
} Contacts;

uint32_t get(uc_engine *uc, int reg);
void set(uc_engine *uc, int reg, uint32_t v);
int run(uc_engine *uc, uint32_t start, uint32_t end);
int stop_on(uc_engine *uc, Stop *s);
int run_to(uc_engine *uc, uint32_t start, Stop *s);
int memory_on(uc_engine *uc, void *data);
int call(uc_engine *uc, uint32_t where, const uint32_t *args, int n, uint32_t stack, uint32_t stop, uint32_t *out);
int interrupt(uc_engine *uc, uint32_t where, const uint32_t *args, int n, uint32_t stack, uint32_t stop, uint32_t *out);
void clock_add(uc_engine *uc, Clock *c, double us);
int clock_on(uc_engine *uc, Clock *c);
int screen_on(uc_engine *uc, Screen *s);
int paddle_on(uc_engine *uc, Contacts *c);
int page_on(uc_engine *uc, Page *p);

enum { GO_STUB, GO_CODE, GO_READ, GO_WRITE };
int go_hook(uc_engine *uc, uc_hook *handle, int kind, uint32_t first, uint32_t last, uintptr_t who);
int start(uc_engine **uc);
int allow(uc_engine *uc, uint32_t page);
int forget(uc_engine *uc, uint32_t first, uint32_t end);
int forget_all(uc_engine *uc);

// In Go
extern void goChanged(uintptr_t who, int ms);
extern uint32_t goStub(uintptr_t who, uint32_t r0, uint32_t r1, uint32_t r2, uint32_t r3);
extern void goCode(uintptr_t who, uint32_t at);
extern void goWatch(uintptr_t who, int writes, uint32_t at, int size, uint32_t value);
