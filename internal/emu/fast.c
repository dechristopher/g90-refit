// What the tests do most often in the emulator, in C: calling a routine, the head's screen, the paddle and the clock.
#include "fast.h"
#include <string.h>

enum { PINS = 0x40010000, SET = 0x810, READ = 0x80C, DATA = 8 };      // GPIOB, pin 3: the bytes are data, not a command

uint32_t get(uc_engine *uc, int reg)
{
    uint32_t v = 0;
    uc_reg_read(uc, reg, &v);
    return v;
}

void set(uc_engine *uc, int reg, uint32_t v)
{
    uc_reg_write(uc, reg, &v);
}

static void leave(uc_engine *uc, uint32_t result)
{
    set(uc, UC_ARM_REG_R0, result), set(uc, UC_ARM_REG_PC, get(uc, UC_ARM_REG_LR));
}

static uc_err hook(uc_engine *uc, int kind, void *f, void *data, uint32_t first, uint32_t last)
{
    uc_hook handle;
    return uc_hook_add(uc, &handle, kind, f, data, (uint64_t)first, (uint64_t)last);
}

// ---- running. uc_emu_start has an address to stop at, too, but translates the code there again every time, and cannot start there. So the
// places where the firmware often stops are hooks. Only while something else is running, in a hook of that, they would stop both. ----

static _Thread_local int running;                              // a machine stays on its thread while it runs, with all of its hooks

int run(uc_engine *uc, uint32_t start, uint32_t end)
{
    running++;
    uc_err err = uc_emu_start(uc, start | 1, end, 0, 0);
    running--;
    return err;
}

static void stop(uc_engine *uc, uint64_t at, uint32_t size, Stop *s)
{
    (void)at, (void)size;
    if (s->pass)
        s->pass = 0;
    else
        uc_emu_stop(uc);
}

int stop_on(uc_engine *uc, Stop *s)
{
    return hook(uc, UC_HOOK_CODE, stop, s, s->at, s->at);
}

// Until it comes to the stop, or comes back to it, or something else stops it
int run_to(uc_engine *uc, uint32_t start, Stop *s)
{
    s->pass = (start & ~1u) == s->at;
    return run(uc, start, 0);
}

// Only flash may hold code, and the page of RAM that a test has allowed, if any. To memory that could, Unicorn writes ten times slower, since it may have to translate it again. It asks once for
// each page, and before that sets the bits for conditional instructions (IT) to where it is, though its translated code needs them to be 0:
// or the next block of code would leave some instructions out.
static bool rights(uc_engine *uc, uint64_t at, uc_mem_type kind, uc_tlb_entry *entry, void *data)
{
    const uint32_t *allowed = data;
    if (kind != UC_MEM_FETCH)
        set(uc, UC_ARM_REG_EPSR, 1 << 24);
    entry->paddr = at, entry->perms = at < 0x20000000 || (*allowed && at >> 12 == *allowed >> 12) ? UC_PROT_ALL : UC_PROT_READ | UC_PROT_WRITE;
    return true;
}

int memory_on(uc_engine *uc, void *data)
{
    uc_err err = uc_ctl_tlb_mode(uc, UC_TLB_VIRTUAL);
    return err ? err : hook(uc, UC_HOOK_TLB_FILL, rights, data, 1, 0);
}

// Functions of the test instead of a page of memory. Unicorn 2.1.1, which Debian has, does not find the page while the rights are ours.
static uc_err instead(uc_engine *uc, uint32_t page, uc_cb_mmio_read_t reads, uc_cb_mmio_write_t writes, void *data)
{
    uc_err err = uc_ctl_tlb_mode(uc, UC_TLB_CPU);
    err = err ? err : uc_mem_unmap(uc, page, 0x1000);
    err = err ? err : uc_mmio_map(uc, page, 0x1000, reads, data, writes, data);
    return err ? err : uc_ctl_tlb_mode(uc, UC_TLB_VIRTUAL);
}

// A routine from its first instruction until it returns; out: pc, sp, r0, whether it did
int call(uc_engine *uc, uint32_t where, const uint32_t *args, int n, uint32_t stack, uint32_t stop, uint32_t *out)
{
    for (int i = 0; i < n; i++)
        set(uc, UC_ARM_REG_R0 + i, args[i]);
    stop += running ? 16 : 0;                                  // there is no hook
    set(uc, UC_ARM_REG_SP, stack), set(uc, UC_ARM_REG_LR, stop | 1);
    uc_err err = run(uc, where, running ? stop : 0);
    out[0] = get(uc, UC_ARM_REG_PC), out[3] = out[0] == stop, out[1] = get(uc, UC_ARM_REG_SP), out[2] = get(uc, UC_ARM_REG_R0);
    return err;
}

// The same in the middle of something else, which goes on afterwards as if nothing had been
int interrupt(uc_engine *uc, uint32_t where, const uint32_t *args, int n, uint32_t stack, uint32_t stop, uint32_t *out)
{
    uc_context *before;
    uc_err err = uc_context_alloc(uc, &before);
    if (err || (err = uc_context_save(uc, before)))
        return err;
    err = call(uc, where, args, n, stack, stop, out);
    uc_err back = uc_context_restore(uc, before);
    uc_context_free(before);
    return err ? err : back;
}

// ---- the clock ----

void clock_add(uc_engine *uc, Clock *c, double us)
{
    c->us += us;
    int64_t ms = (int64_t)(c->us / 1000);
    if (ms != c->at) {
        uint32_t now = (uint32_t)(c->at = ms);
        uc_mem_write(uc, c->ticks, &now, 4);
        goChanged(c->who, (int)ms);
    }
}

static void block(uc_engine *uc, uint64_t at, uint32_t size, Clock *c)
{
    (void)at;
    clock_add(uc, c, size / 2.6 * 1.8 / 64 * c->slower);
}

int clock_on(uc_engine *uc, Clock *c)
{
    return hook(uc, UC_HOOK_BLOCK, block, c, 1, 0);
}

// ---- the head's screen. Its functions send bytes, one color often, or pixels. The hooks are after their first two instructions, since
// power-head branches off from there; so r4 is on the stack. ----

static uint64_t pins_read(uc_engine *uc, uint64_t offset, unsigned size, void *data)
{
    (void)uc;
    Screen *s = data;
    uint64_t v = 0;
    memcpy(&v, s->pins + offset, size);
    return v;
}

static void pins_write(uc_engine *uc, uint64_t offset, unsigned size, uint64_t value, void *data)
{
    (void)uc;
    Screen *s = data;
    if (offset >= SET && offset < SET + 8 && value & DATA)
        s->data = offset == SET, s->pins[READ] = s->data ? DATA : 0;
    memcpy(s->pins + offset, &value, size);
}

static void draw(uc_engine *uc, Screen *s, const uint16_t *pixels, uint32_t n, int step)
{
    int width = s->window[1] - s->window[0] + 1, height = s->window[3] - s->window[2] + 1;
    if (width <= 0 || height <= 0)
        s->wrong = 1;
    else
        for (uint32_t k = 0; k < n; k++) {
            int64_t i = (s->at + k) % ((int64_t)width * height);
            int64_t x = s->window[0] + i % width, y = s->window[2] + i / width;
            if (x < WIDTH && y < HEIGHT)
                s->lcd[y][x] = pixels[k * step];
        }
    s->at += n;
    if (s->clock)
        clock_add(uc, s->clock, n);
}

static uint32_t begin(uc_engine *uc, uint32_t *from)
{
    set(uc, UC_ARM_REG_SP, get(uc, UC_ARM_REG_SP) + 4);
    *from = get(uc, UC_ARM_REG_R0);
    return get(uc, UC_ARM_REG_R1) & 0xFFFF;
}

static void send_bytes(uc_engine *uc, uint64_t at, uint32_t size, Screen *s)
{
    (void)at, (void)size;
    uint8_t data[0x10000];
    uint32_t from, n = begin(uc, &from);
    if (uc_mem_read(uc, from, data, n) || (!n && !s->data))
        s->wrong = 1;
    else if (!s->data) {
        s->command = data[0], s->count = 0;
        s->at = data[0] == 0x2C ? 0 : s->at;
    } else {
        for (uint32_t i = 0; i < n && s->count + i < 4; i++)
            s->args[s->count + i] = data[i];
        s->count += n;
        if ((s->command == 0x2A || s->command == 0x2B) && s->count == 4)
            for (int i = 0; i < 2; i++)
                s->window[2 * (s->command - 0x2A) + i] = s->args[2 * i] << 8 | s->args[2 * i + 1];
    }
    leave(uc, 0);
}

static void send_color(uc_engine *uc, uint64_t at, uint32_t size, Screen *s)
{
    (void)at, (void)size;
    uint16_t color;
    uint32_t from, n = begin(uc, &from);
    s->wrong |= uc_mem_read(uc, from, &color, 2) != 0;
    draw(uc, s, &color, n, 0), leave(uc, 0);
}

static void send_pixels(uc_engine *uc, uint64_t at, uint32_t size, Screen *s)
{
    (void)at, (void)size;
    uint16_t pixels[0x10000];
    uint32_t from, n = begin(uc, &from);
    s->wrong |= uc_mem_read(uc, from, pixels, 2 * n) != 0;
    draw(uc, s, pixels, n, 1), leave(uc, 0);
}

int screen_on(uc_engine *uc, Screen *s)
{
    uc_err err = instead(uc, PINS, pins_read, pins_write, s);
    err = err ? err : hook(uc, UC_HOOK_CODE, send_bytes, s, 0x08013460, 0x08013460);
    err = err ? err : hook(uc, UC_HOOK_CODE, send_color, s, 0x080134B0, 0x080134B0);
    return err ? err : hook(uc, UC_HOOK_CODE, send_pixels, s, 0x080134FC, 0x080134FC);
}

// ---- the main unit's pins: a closed contact pulls its pin down ----
//
// PTT in the socket on the back is one wire for both ways. While the radio transmits for any other reason, it pulls that wire down itself (PC14, high),
// for an amplifier, and so it reads its own PTT (PC13).

enum { GPIOC = 0x40020800, PTT_OUT = 1 << 14, PTT_IN = 1 << 13 >> 8, IS_HIGH = 0x08012504, GO_HIGH = 0x08012538, GO_LOW = 0x08012556 };

static void paddle(uc_engine *uc, uint64_t at, uint32_t size, const Contacts *c)
{
    (void)at, (void)size;
    leave(uc, !((c->closed | c->pulled) & (int32_t)(get(uc, UC_ARM_REG_R1) >> 8)));
}

static void pin_is_set(uc_engine *uc, uint64_t at, uint32_t size, Contacts *c)
{
    (void)size;
    if (get(uc, UC_ARM_REG_R0) == GPIOC && get(uc, UC_ARM_REG_R1) == PTT_OUT)
        c->pulled = at == GO_HIGH ? PTT_IN : 0;
}

int paddle_on(uc_engine *uc, Contacts *c)
{
    uc_err err = hook(uc, UC_HOOK_CODE, paddle, c, IS_HIGH, IS_HIGH);
    err = err ? err : hook(uc, UC_HOOK_CODE, pin_is_set, c, GO_HIGH, GO_HIGH);
    return err ? err : hook(uc, UC_HOOK_CODE, pin_is_set, c, GO_LOW, GO_LOW);
}

// ---- a page of hardware registers that the test watches. A memory hook of Unicorn's would do it, too, but as soon as there is one, every access of the
// machine to its memory takes the slow way: five times as long for a whole picture. Like this only those to this page do. ----

static uint64_t page_read(uc_engine *uc, uint64_t offset, unsigned size, void *data)
{
    (void)uc;
    Page *p = data;
    uint64_t v = 0;
    if ((int32_t)offset <= p->watched[1] && (int32_t)(offset + size) > p->watched[0])
        goWatch(p->who, 0, p->base + (uint32_t)offset, (int)size, 0);
    memcpy(&v, p->bytes + offset, size);
    return v;
}

static void page_write(uc_engine *uc, uint64_t offset, unsigned size, uint64_t value, void *data)
{
    (void)uc;
    Page *p = data;
    if ((int32_t)offset <= p->written[1] && (int32_t)(offset + size) > p->written[0])
        goWatch(p->who, 1, p->base + (uint32_t)offset, (int)size, (uint32_t)value);
    memcpy(p->bytes + offset, &value, size);
}

int page_on(uc_engine *uc, Page *p)
{
    uc_err err = uc_mem_read(uc, p->base, p->bytes, sizeof p->bytes);
    return err ? err : instead(uc, p->base, page_read, page_write, p);
}

// ---- hooks that call Go. Those for memory see rights() ----

static void stub(uc_engine *uc, uint64_t at, uint32_t size, void *who)
{
    (void)at, (void)size;
    leave(uc, goStub((uintptr_t)who, get(uc, UC_ARM_REG_R0), get(uc, UC_ARM_REG_R1), get(uc, UC_ARM_REG_R2), get(uc, UC_ARM_REG_R3)));
}

static void code(uc_engine *uc, uint64_t at, uint32_t size, void *who)
{
    (void)uc, (void)size;
    goCode((uintptr_t)who, (uint32_t)at);
}

static void memory(uc_engine *uc, uc_mem_type kind, uint64_t at, int size, int64_t value, void *who)
{
    set(uc, UC_ARM_REG_EPSR, 1 << 24);
    goWatch((uintptr_t)who, kind == UC_MEM_WRITE, (uint32_t)at, size, (uint32_t)value);
}

int go_hook(uc_engine *uc, uc_hook *handle, int kind, uint32_t first, uint32_t last, uintptr_t who)
{
    void *f = kind == GO_STUB ? (void *)stub : kind == GO_CODE ? (void *)code : (void *)memory;
    int type = kind == GO_READ ? UC_HOOK_MEM_READ : kind == GO_WRITE ? UC_HOOK_MEM_WRITE : UC_HOOK_CODE;
    return uc_hook_add(uc, handle, type, f, (void *)who, (uint64_t)first, (uint64_t)last);
}

// ---- what is a macro in Unicorn's header ----

enum { CODE = 16 << 20 };                                      // bytes for the translated code: enough for 4 times ours. Unicorn would take 1 GB, and
                                                               // the one of Debian fills all of it whenever it forgets the code

int start(uc_engine **uc)
{
    uc_err err = uc_open(UC_ARCH_ARM, UC_MODE_THUMB | UC_MODE_MCLASS, uc);
    err = err ? err : uc_ctl_set_cpu_model(*uc, UC_CPU_ARM_CORTEX_M4);
    return err ? err : uc_ctl_set_tcg_buffer_size(*uc, CODE);
}

int allow(uc_engine *uc, uint32_t page)                        // the same as in instead(): 2.1.1 would say that there is no memory
{
    uc_err err = uc_ctl_tlb_mode(uc, UC_TLB_CPU);
    err = err ? err : uc_mem_protect(uc, page, 0x1000, UC_PROT_ALL);
    err = err ? err : uc_ctl_tlb_mode(uc, UC_TLB_VIRTUAL);
    return err ? err : uc_ctl_flush_tlb(uc);
}

int forget(uc_engine *uc, uint32_t first, uint32_t end)
{
    return uc_ctl_remove_cache(uc, (uint64_t)first, (uint64_t)end);
}

int forget_all(uc_engine *uc)
{
    return uc_ctl_flush_tb(uc);
}
