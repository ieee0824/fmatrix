// Out-of-tree QEMU plugin. One ARM vCPU, no OS, identity addresses.
// Intervals start at the RET of main.start and stop before main.end.
// Excluding both markers counts the BL to end, i.e. 1 in an empty pair.
#include <inttypes.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <qemu-plugin.h>

#if QEMU_PLUGIN_VERSION != 7
#error "armprobe uses the QEMU plugin version 7 interface"
#endif

QEMU_PLUGIN_EXPORT int qemu_plugin_version = QEMU_PLUGIN_VERSION;
static qemu_plugin_u64 instructions;
static uint64_t begin_pc, end_pc, pause_pc, resume_pc;
static FILE *output;
static FILE *lines;
static uint32_t prior_line;
static bool every_access;

// Optional trace for alternate set placements. Only the first touch in
// a run of the same line can miss with write allocation. Keep its type.
// The ordinary counters below continue to see all reads and writes.
static void put_line(uint32_t value) {
    uint8_t bytes[4] = {value, value >> 8, value >> 16, value >> 24};
    if (fwrite(bytes, 1, sizeof bytes, lines) != sizeof bytes) abort();
}
static bool active, suspended;
static uint64_t saved;
static bool detail;

// Optional watched A32 ADD-to-PC instructions. Only the linked sites
// supplied by the entry experiment are watched, never ordinary B<cond>.
static uint32_t direct_words_pc, direct_walk_pc, choice_pc, next_entry;
static uint64_t targets[9];

static int jump_count(void) { return choice_pc ? 9 : 8; }

// Optional A32-only counters. The experiment uses a single vCPU and
// executable guest addresses below the stack at 8 MiB. An entry per
// static instruction avoids branch aliasing in the illustrative model.
static uint32_t history[0x00800000/4], epoch, pending;
static struct {
    uint64_t bcc, taken, flips, misses;
    uint64_t arena_read, arena_miss, work_read, work_miss;
#ifdef TRACE_WORK_WRITES
    uint64_t work_write;
#endif
} d;

// Resolve a direct conditional branch at the next dispatched PC. Only
// A32 B<cond> is classified, excluding BL, BX and predicated data ops.
// A branch to the next PC is indistinguishable, so reject it explicitly.
static void dispatch(unsigned cpu, void *data) {
    (void)cpu;
    if (!active) return;
    uintptr_t key = (uintptr_t)data;
    uint32_t pc = key & ~3u;
    if (direct_words_pc) {
        if (next_entry) {
            // 9 A32 instructions per slot. Reject any jump inside one.
            uint32_t distance = pc - next_entry;
            if (choice_pc && next_entry == choice_pc + 8 && !distance) {
                ++targets[8];
            } else {
                if (choice_pc && next_entry == choice_pc + 8) distance -= 4*79;
                if (distance >= 8*36 || distance % 36) abort();
                ++targets[distance/36];
            }
            next_entry = 0;
        }
        if (pc == direct_words_pc) next_entry = pc + 12;
        if (pc == direct_walk_pc) next_entry = pc + (choice_pc ? 12 : 8);
        if (choice_pc && pc == choice_pc) next_entry = pc + 8;
    }
    if (pending) {
        uint32_t *slot = &history[pending/4];
        bool taken = pc != pending + 4;
        ++d.bcc;
        d.taken += taken;
        bool known = (*slot >> 3) == epoch;
        unsigned counter = known ? (*slot & 3) : 1;
        if (known && ((*slot >> 2) & 1) != taken) ++d.flips;
        if ((counter >= 2) != taken) ++d.misses;
        if (taken && counter < 3) ++counter;
        if (!taken && counter > 0) --counter;
        *slot = (epoch << 3) | ((unsigned)taken << 2) | counter;
        pending = 0;
    }
    if (key & 1) {
        if (!pc || pc >= 0x00800000 || (key & 2)) abort();
        pending = pc;
    }
}

// A cold, fully specified 4-way LRU data-cache model, 32 B lines,
// write back, write allocate. The front of each set is most recent.
// Counts include the guest stack. They exclude fetches and MMU walks.
enum { WAYS = 4, SETS = 128 };
typedef struct {
    uint32_t line; // line number plus one, zero means invalid
    bool dirty;
} entry;
static entry cache[SETS][WAYS];
static struct {
    uint64_t loads, stores, read_bytes, written_bytes;
    uint64_t read_miss, write_miss, writeback;
    uint64_t stack_read, stack_write, dst_read, dst_write;
} t;

static void touch(uint32_t line, bool store) {
    entry *set = cache[line % SETS];
    unsigned i = 0;
    while (i < WAYS && set[i].line != line + 1) ++i;
    if (i == WAYS) {
        if (store) ++t.write_miss;
        else ++t.read_miss;
        i = WAYS - 1;
        if (set[i].dirty) ++t.writeback;
    } else if (i == 0) {
        set[0].dirty |= store;
        return;
    } else {
        store |= set[i].dirty;
    }
    while (i != 0) {
        set[i] = set[i-1];
        --i;
    }
    set[0] = (entry){line + 1, store};
}

static void memory(unsigned cpu, qemu_plugin_meminfo_t info, uint64_t addr, void *data) {
    (void)cpu; (void)data;
    if (!active) return;
    bool store = qemu_plugin_mem_is_store(info);
    unsigned size = 1u << qemu_plugin_mem_size_shift(info);
    if (store) {
        ++t.stores;
        t.written_bytes += size;
    } else {
        ++t.loads;
        t.read_bytes += size;
    }
    if (addr >= 0x00800000 && addr < 0x00f00000) {
        if (store) t.stack_write += size;
        else t.stack_read += size;
    }
    if (addr >= 0x0c000000 && addr < 0x0e000000) {
        if (store) t.dst_write += size;
        else t.dst_read += size;
    }
    uint64_t misses = t.read_miss;
    for (uint32_t line = addr >> 5; line <= (addr + size - 1) >> 5; ++line) {
        // Read-allocate-only replay needs the full sequence, including
        // successive write misses to a line and store-to-load transitions.
        if (lines && (every_access || line != prior_line)) {
            put_line(line | ((uint32_t)store << 31));
            prior_line = line;
        }
        touch(line, store);
    }
#ifdef TRACE_WORK_WRITES
    if (detail && store && addr >= 0x0e000000 && addr < 0x10000000)
        d.work_write += size;
#endif
    if (detail && !store) {
        if (addr >= 0x02000000 && addr < 0x06000000) {
            d.arena_read += size;
            d.arena_miss += t.read_miss - misses;
        }
        if (addr >= 0x0e000000 && addr < 0x10000000) {
            d.work_read += size;
            d.work_miss += t.read_miss - misses;
        }
    }
}

static void marker(unsigned cpu, void *begin) {
    if (suspended) abort();
    if (begin) {
        if (active) abort();
        prior_line = UINT32_MAX;
        if (detail) {
            if (++epoch >= (1u << 29)) abort();
            memset(&d, 0, sizeof d);
            if (direct_words_pc) memset(targets, 0, sizeof targets);
        }
        memset(cache, 0, sizeof cache);
        memset(&t, 0, sizeof t);
        qemu_plugin_u64_set(instructions, cpu, 0);
        active = true;
    } else {
        if (!active || pending || next_entry) abort();
        active = false;
        uint64_t resident_dirty = 0;
        for (size_t s = 0; s < SETS; ++s)
            for (size_t w = 0; w < WAYS; ++w)
                resident_dirty += cache[s][w].dirty;
        uint64_t record[] = {qemu_plugin_u64_get(instructions, cpu),
            t.loads, t.stores, t.read_bytes, t.written_bytes,
            t.stack_read, t.stack_write, t.dst_read, t.dst_write,
            t.read_miss, t.write_miss, t.writeback, resident_dirty};
        for (size_t i = 0; i < sizeof(record)/sizeof(*record); ++i)
            fprintf(output, "%s%" PRIu64, i ? "," : "", record[i]);
        if (detail) {
            uint64_t extra[] = {d.bcc, d.taken, d.flips, d.misses, d.arena_read,
                                d.arena_miss, d.work_read, d.work_miss};
            for (size_t i = 0; i < sizeof(extra)/sizeof(*extra); ++i)
                fprintf(output, ",%" PRIu64, extra[i]);
#ifdef TRACE_WORK_WRITES
            fprintf(output, ",%" PRIu64, d.work_write);
#endif
        }
        if (direct_words_pc)
            for (int i = 0; i < jump_count(); ++i)
                fprintf(output, ",%" PRIu64, targets[i]);
        fputc('\n', output);
        fflush(output);
        if (lines) {
            put_line(UINT32_MAX);
            if (fflush(lines)) abort();
        }
    }
}

// Verification may consume a transient output before the next slice
// overwrites it. Keep the model cache and the memory counters intact.
static void exclude(unsigned cpu, void *pause) {
    if (pause) {
        if (!active || suspended || pending) abort();
        saved = qemu_plugin_u64_get(instructions, cpu);
        active = false;
        suspended = true;
    } else {
        if (active || !suspended) abort();
        qemu_plugin_u64_set(instructions, cpu, saved);
        suspended = false;
        active = true;
    }
}

static void translate(struct qemu_plugin_tb *tb, void *data) {
    (void)data;
    size_t n = qemu_plugin_tb_n_insns(tb);
    for (size_t i = 0; i < n; ++i) {
        struct qemu_plugin_insn *insn = qemu_plugin_tb_get_insn(tb, i);
        uint64_t pc = qemu_plugin_insn_vaddr(insn);
        if (pc == begin_pc || pc == end_pc) {
            qemu_plugin_register_vcpu_insn_exec_cb(insn, marker, QEMU_PLUGIN_CB_NO_REGS,
                                                   pc == begin_pc ? &begin_pc : NULL);
        } else if (pause_pc && (pc == pause_pc || pc == resume_pc)) {
            qemu_plugin_register_vcpu_insn_exec_cb(insn, exclude, QEMU_PLUGIN_CB_NO_REGS,
                                                   pc == pause_pc ? &pause_pc : NULL);
        } else {
            if (detail) {
                uint8_t op[4];
                if ((pc & 3) || qemu_plugin_insn_size(insn) != 4 ||
                    qemu_plugin_insn_data(insn, op, sizeof op) != 4) abort();
                uintptr_t key = pc;
                if ((op[3] & 15) == 10 && op[3] < 0xe0) {
                    key |= 1;
                    if (op[0] == 255 && op[1] == 255 && op[2] == 255) key |= 2;
                }
                qemu_plugin_register_vcpu_insn_exec_cb(insn, dispatch, QEMU_PLUGIN_CB_NO_REGS,
                                                       (void *)key);
            }
            qemu_plugin_register_vcpu_insn_exec_inline_per_vcpu(
                insn, QEMU_PLUGIN_INLINE_ADD_U64, instructions, 1);
            qemu_plugin_register_vcpu_mem_cb(insn, memory, QEMU_PLUGIN_CB_NO_REGS,
                                             QEMU_PLUGIN_MEM_RW, NULL);
        }
    }
}

QEMU_PLUGIN_EXPORT int qemu_plugin_install(qemu_plugin_id_t id,
                                            const qemu_info_t *info,
                                            int argc, char **argv) {
    if (argc && (!strncmp(argv[argc-1], "lines=", 6) || !strncmp(argv[argc-1], "access=", 7))) {
        every_access = !strncmp(argv[argc-1], "access=", 7);
        lines = fopen(argv[argc-1]+(every_access ? 7 : 6), "wbx");
        if (!lines) return -1;
        --argc;
    }
    if (argc && !strncmp(argv[argc-1], "entries=", 8)) {
        const char *arg = argv[argc-1]+8;
        int end = 0;
        if (sscanf(arg, "%" SCNx32 ":%" SCNx32 "%n", &direct_words_pc, &direct_walk_pc, &end) != 2 ||
            !direct_words_pc || !direct_walk_pc || direct_walk_pc == direct_words_pc) return -1;
        if (arg[end]) {
            char tail;
            if (sscanf(arg+end, ":%" SCNx32 "%c", &choice_pc, &tail) != 1 ||
                !choice_pc || choice_pc == direct_words_pc || choice_pc == direct_walk_pc) return -1;
        }
        --argc;
    }
    if (argc && !strcmp(argv[argc-1], "detail=1")) {
        detail = true;
        --argc;
    }
    if (direct_words_pc && !detail) return -1;
    if ((argc != 3 && argc != 5) || !info->system_emulation || info->system.smp_vcpus != 1 ||
        strcmp(info->target_name, "arm") != 0) return -1;
    if (strncmp(argv[0], "start=", 6) || strncmp(argv[1], "end=", 4) ||
        strncmp(argv[2], "out=", 4)) return -1;
    begin_pc = strtoull(argv[0] + 6, NULL, 16);
    end_pc = strtoull(argv[1] + 4, NULL, 16);
    if (!begin_pc || !end_pc || begin_pc == end_pc) return -1;
    if (argc == 5) {
        if (strncmp(argv[3], "pause=", 6) || strncmp(argv[4], "resume=", 7)) return -1;
        pause_pc = strtoull(argv[3] + 6, NULL, 16);
        resume_pc = strtoull(argv[4] + 7, NULL, 16);
        if (!pause_pc || !resume_pc || pause_pc == resume_pc ||
            pause_pc == begin_pc || pause_pc == end_pc ||
            resume_pc == begin_pc || resume_pc == end_pc) return -1;
    }
    output = fopen(argv[2] + 4, "wx");
    if (!output) return -1;
    fputs("insns,loads,stores,read_B,write_B,stack_read_B,stack_write_B,"
          "dst_read_B,dst_write_B,l1_rmiss,l1_wmiss,l1_dirty_evictions,l1_dirty_end", output);
    if (detail)
        fputs(",bcc,taken,flips,model_mispredict,arena_read_B,arena_rmiss,work_read_B,work_rmiss", output);
#ifdef TRACE_WORK_WRITES
    if (detail) fputs(",work_write_B", output);
#endif
    if (direct_words_pc)
        for (int i = 0; i < jump_count(); ++i) fprintf(output, ",jump%d", i);
    fputc('\n', output);
    instructions = qemu_plugin_scoreboard_u64(qemu_plugin_scoreboard_new(sizeof(uint64_t)));
    qemu_plugin_register_vcpu_tb_trans_cb(id, translate, NULL);
    return 0;
}
