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
static bool active, suspended;
static uint64_t saved;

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
    for (uint32_t line = addr >> 5; line <= (addr + size - 1) >> 5; ++line)
        touch(line, store);
}

static void marker(unsigned cpu, void *begin) {
    if (suspended) abort();
    if (begin) {
        if (active) abort();
        memset(cache, 0, sizeof cache);
        memset(&t, 0, sizeof t);
        qemu_plugin_u64_set(instructions, cpu, 0);
        active = true;
    } else {
        if (!active) abort();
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
        fputc('\n', output);
        fflush(output);
    }
}

// Verification may consume a transient output before the next slice
// overwrites it. Keep the model cache and the memory counters intact.
static void exclude(unsigned cpu, void *pause) {
    if (pause) {
        if (!active || suspended) abort();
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
          "dst_read_B,dst_write_B,l1_rmiss,l1_wmiss,l1_dirty_evictions,l1_dirty_end\n", output);
    instructions = qemu_plugin_scoreboard_u64(qemu_plugin_scoreboard_new(sizeof(uint64_t)));
    qemu_plugin_register_vcpu_tb_trans_cb(id, translate, NULL);
    return 0;
}
